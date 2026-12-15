package manga

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	tokenauth "mangahub/backend/auth"
	"mangahub/backend/httpserver/internal/httpx"
	"mangahub/backend/httpserver/library"
	pb "mangahub/gen/mangahubpb"
)

type handler struct {
	Deps
	log *slog.Logger
}

// catalogContext bounds one call to the Catalog Service. When the catalog is
// stopped the call fails with Unavailable or DeadlineExceeded within the
// deadline, and the client gets a 503 instead of waiting.
func (h *handler) catalogContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, h.Timeout)
}

// GET /manga?q=&genre=&status=&starts_with=&sort=&limit=&offset=
// genre may repeat or hold a comma list; every genre must match. With a
// token, each item carries the caller's my_entry (C-10).
func (h *handler) searchManga(c *gin.Context) {
	limit, err1 := intQuery(c, "limit", 20)
	offset, err2 := intQuery(c, "offset", 0)
	if err1 != nil || err2 != nil {
		httpx.Fail(c, http.StatusBadRequest, "limit and offset must be numbers")
		return
	}
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	cctx, ccancel := h.catalogContext(ctx)
	defer ccancel()
	resp, err := h.Catalog.SearchManga(cctx, &pb.SearchMangaRequest{
		Query: c.Query("q"), Genres: genres(c), Status: c.Query("status"),
		StartsWith: c.Query("starts_with"), Sort: c.Query("sort"),
		Limit: int32(limit), Offset: int32(offset),
	})
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	c.JSON(http.StatusOK, searchResponse{Items: h.withEntries(ctx, c, resp.GetItems()), Total: resp.GetTotal(), Limit: limit, Offset: offset})
}

// GET /manga/:id/related?limit=6&offset=0: titles sharing genres, without
// the caller's library when logged in (C-37).
func (h *handler) relatedManga(c *gin.Context) {
	limit, err1 := intQuery(c, "limit", 6)
	offset, err2 := intQuery(c, "offset", 0)
	if err1 != nil || err2 != nil {
		httpx.Fail(c, http.StatusBadRequest, "limit and offset must be numbers")
		return
	}
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	var exclude []string
	if _, ok := httpx.Claims(c); ok {
		if lib, err := h.Library.GetLibrary(ctx, &pb.GetLibraryRequest{}); err == nil {
			for _, e := range lib.GetItems() {
				exclude = append(exclude, e.GetMangaId())
			}
		}
	}
	cctx, ccancel := h.catalogContext(ctx)
	defer ccancel()
	resp, err := h.Catalog.RelatedManga(cctx, &pb.RelatedMangaRequest{Id: c.Param("id"), Limit: int32(limit), Offset: int32(offset), ExcludeIds: exclude})
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	c.JSON(http.StatusOK, searchResponse{Items: h.withEntries(ctx, c, resp.GetItems()), Total: resp.GetTotal(), Limit: limit, Offset: offset})
}

// withEntries converts a page of manga and, for a logged-in caller, attaches
// their library entry to each title in it. It costs one library call per
// page; when that call fails the page is still returned, without entries.
func (h *handler) withEntries(ctx context.Context, c *gin.Context, list []*pb.Manga) []mangaJSON {
	items := make([]mangaJSON, 0, len(list))
	for _, m := range list {
		items = append(items, toManga(m))
	}
	if _, ok := httpx.Claims(c); !ok || len(items) == 0 {
		return items
	}
	lib, err := h.Library.GetLibrary(ctx, &pb.GetLibraryRequest{})
	if err != nil {
		return items
	}
	byID := map[string]*library.Entry{}
	for _, e := range lib.GetItems() {
		entry := library.EntryFromProto(e)
		byID[e.GetMangaId()] = &entry
	}
	for i := range items {
		items[i].MyEntry = byID[items[i].ID]
	}
	return items
}

// genres reads ?genre=a&genre=b and ?genre=a,b alike.
func genres(c *gin.Context) []string {
	var out []string
	for _, v := range c.QueryArray("genre") {
		for _, g := range strings.Split(v, ",") {
			if g = strings.TrimSpace(g); g != "" {
				out = append(out, g)
			}
		}
	}
	return out
}

// GET /manga/:id, with the caller's progress when logged in (UC-004).
func (h *handler) getManga(c *gin.Context) {
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	cctx, ccancel := h.catalogContext(ctx)
	defer ccancel()
	m, err := h.Catalog.GetManga(cctx, &pb.GetMangaRequest{Id: c.Param("id")})
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	out := toManga(m)
	if _, ok := httpx.Claims(c); ok {
		if lib, err := h.Library.GetLibrary(ctx, &pb.GetLibraryRequest{}); err == nil {
			for _, e := range lib.GetItems() {
				if e.GetMangaId() == m.GetId() {
					entry := library.EntryFromProto(e)
					out.MyEntry = &entry
				}
			}
		}
	}
	c.JSON(http.StatusOK, out)
}

// POST /api/admin/manga/:id/release (admin only): the demo chapter release.
// The backend raises the chapter count with the UpdateChapters RPC, then the
// subscribed TUI clients get a UDP new_chapter datagram.
func (h *handler) releaseChapter(c *gin.Context) {
	claims, _ := httpx.Claims(c)
	if claims == nil || claims.Role != tokenauth.RoleAdmin {
		httpx.Fail(c, http.StatusForbidden, "only an admin can release chapters")
		return
	}
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	m, err := h.Releaser.ReleaseChapter(ctx, c.Param("id"), claims.Username)
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	c.JSON(http.StatusOK, toManga(m))
}

func intQuery(c *gin.Context, key string, def int) (int, error) {
	v := c.Query(key)
	if v == "" {
		return def, nil
	}
	return strconv.Atoi(v)
}
