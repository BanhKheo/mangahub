package manga

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"mangahub/backend/httpserver/internal/httpx"
	"mangahub/backend/httpserver/library"
	pb "mangahub/gen/mangahubpb"
)

type handler struct {
	catalog pb.MangaServiceClient
	library pb.LibraryServiceClient
	log     *slog.Logger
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
	resp, err := h.catalog.SearchManga(ctx, &pb.SearchMangaRequest{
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
	resp, err := h.catalog.RelatedManga(ctx, &pb.RelatedMangaRequest{Id: c.Param("id"), Limit: int32(limit), Offset: int32(offset)})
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
	lib, err := h.library.GetLibrary(ctx, &pb.GetLibraryRequest{})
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
	m, err := h.catalog.GetManga(ctx, &pb.GetMangaRequest{Id: c.Param("id")})
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	out := toManga(m)
	if _, ok := httpx.Claims(c); ok {
		if lib, err := h.library.GetLibrary(ctx, &pb.GetLibraryRequest{}); err == nil {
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

// POST /manga/:id/release (admin): publishes the next chapter.
func (h *handler) releaseChapter(c *gin.Context) {
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	m, err := h.catalog.ReleaseChapter(ctx, &pb.ReleaseChapterRequest{MangaId: c.Param("id")})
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
