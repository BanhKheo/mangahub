package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	pb "mangahub/gen/mangahubpb"
	"mangahub/internal/coreclient"
	"mangahub/pkg/models"
)

const callTimeout = 5 * time.Second

// rpcContext is the context for a call to the core, carrying the user's
// token when the request had one.
func rpcContext(c *gin.Context) (context.Context, context.CancelFunc) {
	ctx := c.Request.Context()
	if token := c.GetString(tokenKey); token != "" {
		ctx = coreclient.WithToken(ctx, token)
	}
	return context.WithTimeout(ctx, callTimeout)
}

// ---------- JSON shapes ----------

type userJSON struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	Email     string `json:"email,omitempty"`
	Role      string `json:"role"`
	CreatedAt int64  `json:"created_at,omitempty"`
}

type authJSON struct {
	Token     string   `json:"token"`
	ExpiresAt int64    `json:"expires_at"`
	User      userJSON `json:"user"`
}

type mangaJSON struct {
	ID            string     `json:"id"`
	Title         string     `json:"title"`
	Author        string     `json:"author"`
	Genres        []string   `json:"genres"`
	Status        string     `json:"status"`
	TotalChapters int32      `json:"total_chapters"`
	Description   string     `json:"description"`
	CoverURL      string     `json:"cover_url,omitempty"`
	MyEntry       *entryJSON `json:"my_entry,omitempty"` // the caller's library entry, when logged in
}

type entryJSON struct {
	MangaID        string `json:"manga_id"`
	MangaTitle     string `json:"manga_title"`
	Status         string `json:"status"`
	CurrentChapter int32  `json:"current_chapter"`
	TotalChapters  int32  `json:"total_chapters"`
	Rating         int32  `json:"rating"`
	UpdatedAt      int64  `json:"updated_at"`
}

func toManga(m *pb.Manga) mangaJSON {
	genres := m.GetGenres()
	if genres == nil {
		genres = []string{}
	}
	return mangaJSON{
		ID: m.GetId(), Title: m.GetTitle(), Author: m.GetAuthor(), Genres: genres, Status: m.GetStatus(),
		TotalChapters: m.GetTotalChapters(), Description: m.GetDescription(), CoverURL: m.GetCoverUrl(),
	}
}

func toEntry(e *pb.LibraryEntry) entryJSON {
	return entryJSON{
		MangaID: e.GetMangaId(), MangaTitle: e.GetMangaTitle(), Status: e.GetStatus(), CurrentChapter: e.GetCurrentChapter(),
		TotalChapters: e.GetTotalChapters(), Rating: e.GetRating(), UpdatedAt: e.GetUpdatedAtUnix(),
	}
}

func (s *APIServer) toAuth(r *pb.AuthResponse) authJSON {
	out := authJSON{Token: r.GetToken(), User: userJSON{
		ID: r.GetUser().GetId(), Username: r.GetUser().GetUsername(), Email: r.GetUser().GetEmail(),
		Role: r.GetUser().GetRole(), CreatedAt: r.GetUser().GetCreatedAtUnix(),
	}}
	if claims, err := s.tokens.Verify(r.GetToken()); err == nil && claims.ExpiresAt != nil {
		out.ExpiresAt = claims.ExpiresAt.Unix()
	}
	return out
}

// ---------- handlers ----------

// GET /health reports this server and whether the core answers.
func (s *APIServer) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	overall, coreStatus, code := "ok", "ok", http.StatusOK
	if err := s.core.Ping(ctx); err != nil {
		overall, coreStatus, code = "degraded", "unavailable", http.StatusServiceUnavailable
	}
	c.JSON(code, gin.H{"status": overall, "http": "ok", "core": coreStatus,
		"chat_users": s.hub.Online(), "time": time.Now().Unix()})
}

// POST /auth/register {"username","email","password"}
func (s *APIServer) register(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid JSON body")
		return
	}
	ctx, cancel := rpcContext(c)
	defer cancel()
	resp, err := s.core.Auth.Register(ctx, &pb.RegisterRequest{Username: req.Username, Email: req.Email, Password: req.Password})
	if err != nil {
		s.failRPC(c, err)
		return
	}
	c.JSON(http.StatusCreated, s.toAuth(resp))
}

// POST /auth/login {"username","password"}; username may be an email.
func (s *APIServer) login(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.Username == "" {
		req.Username = req.Email
	}
	ctx, cancel := rpcContext(c)
	defer cancel()
	resp, err := s.core.Auth.Login(ctx, &pb.LoginRequest{Username: req.Username, Password: req.Password})
	if err != nil {
		s.failRPC(c, err)
		return
	}
	c.JSON(http.StatusOK, s.toAuth(resp))
}

// GET /auth/me returns the token's user.
func (s *APIServer) me(c *gin.Context) {
	claims, _ := claimsOf(c)
	var exp int64
	if claims.ExpiresAt != nil {
		exp = claims.ExpiresAt.Unix()
	}
	c.JSON(http.StatusOK, gin.H{"user": userJSON{ID: claims.UserID, Username: claims.Username, Role: claims.Role}, "expires_at": exp})
}

// GET /manga?q=&genre=&status=&limit=&offset=
func (s *APIServer) searchManga(c *gin.Context) {
	limit, err1 := intQuery(c, "limit", 20)
	offset, err2 := intQuery(c, "offset", 0)
	if err1 != nil || err2 != nil {
		fail(c, http.StatusBadRequest, "limit and offset must be numbers")
		return
	}
	ctx, cancel := rpcContext(c)
	defer cancel()
	resp, err := s.core.Manga.SearchManga(ctx, &pb.SearchMangaRequest{
		Query: c.Query("q"), Genre: c.Query("genre"), Status: c.Query("status"),
		Limit: int32(limit), Offset: int32(offset),
	})
	if err != nil {
		s.failRPC(c, err)
		return
	}
	items := make([]mangaJSON, 0, len(resp.GetItems()))
	for _, m := range resp.GetItems() {
		items = append(items, toManga(m))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": resp.GetTotal(), "limit": limit, "offset": offset})
}

// GET /manga/:id, with the caller's progress when logged in (UC-004).
func (s *APIServer) getManga(c *gin.Context) {
	ctx, cancel := rpcContext(c)
	defer cancel()
	m, err := s.core.Manga.GetManga(ctx, &pb.GetMangaRequest{Id: c.Param("id")})
	if err != nil {
		s.failRPC(c, err)
		return
	}
	out := toManga(m)
	if _, ok := claimsOf(c); ok {
		if lib, err := s.core.Library.GetLibrary(ctx, &pb.GetLibraryRequest{}); err == nil {
			for _, e := range lib.GetItems() {
				if e.GetMangaId() == m.GetId() {
					entry := toEntry(e)
					out.MyEntry = &entry
				}
			}
		}
	}
	c.JSON(http.StatusOK, out)
}

// POST /manga/:id/release (admin): publishes the next chapter.
func (s *APIServer) releaseChapter(c *gin.Context) {
	ctx, cancel := rpcContext(c)
	defer cancel()
	m, err := s.core.Manga.ReleaseChapter(ctx, &pb.ReleaseChapterRequest{MangaId: c.Param("id")})
	if err != nil {
		s.failRPC(c, err)
		return
	}
	c.JSON(http.StatusOK, toManga(m))
}

// GET /users/library?status=
func (s *APIServer) getLibrary(c *gin.Context) {
	ctx, cancel := rpcContext(c)
	defer cancel()
	resp, err := s.core.Library.GetLibrary(ctx, &pb.GetLibraryRequest{Status: c.Query("status")})
	if err != nil {
		s.failRPC(c, err)
		return
	}
	items := make([]entryJSON, 0, len(resp.GetItems()))
	for _, e := range resp.GetItems() {
		items = append(items, toEntry(e))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

// POST /users/library {"manga_id","status","current_chapter","rating"}
func (s *APIServer) addToLibrary(c *gin.Context) {
	var req struct {
		MangaID        string `json:"manga_id"`
		Status         string `json:"status"`
		CurrentChapter int32  `json:"current_chapter"`
		Rating         int32  `json:"rating"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.MangaID == "" {
		fail(c, http.StatusBadRequest, "body must be JSON with at least manga_id")
		return
	}
	ctx, cancel := rpcContext(c)
	defer cancel()
	e, err := s.core.Library.AddToLibrary(ctx, &pb.AddToLibraryRequest{
		MangaId: req.MangaID, Status: req.Status, CurrentChapter: req.CurrentChapter, Rating: req.Rating,
	})
	if err != nil {
		s.failRPC(c, err)
		return
	}
	c.JSON(http.StatusCreated, toEntry(e))
}

// PUT /users/progress {"manga_id","current_chapter","status","rating"};
// omitted fields keep their value. The change is broadcast to the user's
// TCP-connected devices.
func (s *APIServer) updateProgress(c *gin.Context) {
	var req struct {
		MangaID        string  `json:"manga_id"`
		CurrentChapter *int32  `json:"current_chapter"`
		Status         *string `json:"status"`
		Rating         *int32  `json:"rating"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.MangaID == "" {
		fail(c, http.StatusBadRequest, "body must be JSON with manga_id and current_chapter, status or rating")
		return
	}
	if req.CurrentChapter == nil && req.Status == nil && req.Rating == nil {
		fail(c, http.StatusBadRequest, "nothing to update: send current_chapter, status or rating")
		return
	}
	client := strings.ToLower(c.GetHeader("X-Mangahub-Client"))
	if client == "" {
		client = "api"
	}
	ctx, cancel := rpcContext(c)
	defer cancel()
	e, err := s.core.Library.UpdateProgress(ctx, &pb.UpdateProgressRequest{
		MangaId: req.MangaID, CurrentChapter: req.CurrentChapter, Status: req.Status, Rating: req.Rating,
		Source: "http:" + client,
	})
	if err != nil {
		s.failRPC(c, err)
		return
	}
	c.JSON(http.StatusOK, toEntry(e))
}

// DELETE /users/library/:manga_id
func (s *APIServer) removeFromLibrary(c *gin.Context) {
	ctx, cancel := rpcContext(c)
	defer cancel()
	if _, err := s.core.Library.RemoveFromLibrary(ctx, &pb.RemoveFromLibraryRequest{MangaId: c.Param("manga_id")}); err != nil {
		s.failRPC(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// GET /chat/history?room=general
func (s *APIServer) chatHistory(c *gin.Context) {
	room := strings.ToLower(c.DefaultQuery("room", models.GeneralRoom))
	c.JSON(http.StatusOK, gin.H{"room": room, "messages": s.hub.History(room)})
}

func intQuery(c *gin.Context, key string, def int) (int, error) {
	v := c.Query(key)
	if v == "" {
		return def, nil
	}
	return strconv.Atoi(v)
}
