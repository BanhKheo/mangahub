package library

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"mangahub/backend/core"
	"mangahub/backend/httpserver/internal/httpx"
)

// Service is the library and history service the handlers call.
// *core.LibraryService implements it in-process and reads the caller from
// ctx (auth.WithClaims), which httpx.RPCContext sets.
type Service interface {
	GetLibrary(ctx context.Context, status string) ([]core.LibraryEntry, error)
	AddToLibrary(ctx context.Context, req core.AddToLibraryRequest) (core.LibraryEntry, error)
	UpdateProgress(ctx context.Context, req core.UpdateProgressRequest) (core.LibraryEntry, error)
	RemoveFromLibrary(ctx context.Context, mangaID string) error
	GetHistory(ctx context.Context, limit int) ([]core.HistoryEntry, error)
	RecordHistory(ctx context.Context, mangaID, chapterID, chapter string) (core.HistoryEntry, error)
	ClearHistory(ctx context.Context) error
}

type handler struct {
	library Service
	log     *slog.Logger
}

// GET /api/library?status= and GET /users/library?status=
func (h *handler) getLibrary(c *gin.Context) {
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	entries, err := h.library.GetLibrary(ctx, c.Query("status"))
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	items := make([]Entry, len(entries))
	for i, e := range entries {
		items[i] = EntryFrom(e)
	}
	c.JSON(http.StatusOK, listResponse{Items: items, Total: len(items)})
}

// POST /api/library and POST /users/library {"manga_id","status","current_chapter","rating"}
func (h *handler) addToLibrary(c *gin.Context) {
	var req addToLibraryRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.MangaID == "" {
		httpx.Fail(c, http.StatusBadRequest, "body must be JSON with at least manga_id")
		return
	}
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	e, err := h.library.AddToLibrary(ctx, core.AddToLibraryRequest{
		MangaID: req.MangaID, Status: req.Status, CurrentChapter: req.CurrentChapter, Rating: req.Rating,
		Source: "http:" + clientName(c), OriginSession: c.GetHeader(SessionHeader),
	})
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	c.JSON(http.StatusCreated, EntryFrom(e))
}

// SessionHeader carries the TCP session id of the client making a change.
// The TCP server does not push the change back to that session: it already
// shows the new value.
const SessionHeader = "X-Mangahub-Session"

// PUT /api/library/:manga_id/progress {"current_chapter","status","rating"}
// and PUT /users/progress {"manga_id",...}; omitted fields keep their value.
// After the database update succeeds the change is pushed over TCP to the
// user's other sessions.
func (h *handler) updateProgress(c *gin.Context) {
	var req updateProgressRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "body must be JSON with current_chapter, status or rating")
		return
	}
	if id := c.Param("manga_id"); id != "" {
		req.MangaID = id
	}
	if req.MangaID == "" {
		httpx.Fail(c, http.StatusBadRequest, "manga_id is required")
		return
	}
	if req.CurrentChapter == nil && req.Status == nil && req.Rating == nil {
		httpx.Fail(c, http.StatusBadRequest, "nothing to update: send current_chapter, status or rating")
		return
	}
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	e, err := h.library.UpdateProgress(ctx, core.UpdateProgressRequest{
		MangaID: req.MangaID, CurrentChapter: req.CurrentChapter, Status: req.Status, Rating: req.Rating,
		Source: "http:" + clientName(c), OriginSession: c.GetHeader(SessionHeader),
	})
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	c.JSON(http.StatusOK, EntryFrom(e))
}

// DELETE /api/library/:manga_id and DELETE /users/library/:manga_id
func (h *handler) removeFromLibrary(c *gin.Context) {
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	if err := h.library.RemoveFromLibrary(ctx, c.Param("manga_id")); err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// clientName is the X-Mangahub-Client header (web, tui, cli), or "api".
func clientName(c *gin.Context) string {
	if v := strings.ToLower(strings.TrimSpace(c.GetHeader("X-Mangahub-Client"))); v != "" {
		return v
	}
	return "api"
}
