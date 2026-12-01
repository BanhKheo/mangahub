package manga

import (
	"log/slog"
	"net/http"
	"strconv"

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

// GET /manga?q=&genre=&status=&limit=&offset=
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
		Query: c.Query("q"), Genre: c.Query("genre"), Status: c.Query("status"),
		Limit: int32(limit), Offset: int32(offset),
	})
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	items := make([]mangaJSON, 0, len(resp.GetItems()))
	for _, m := range resp.GetItems() {
		items = append(items, toManga(m))
	}
	c.JSON(http.StatusOK, searchResponse{Items: items, Total: resp.GetTotal(), Limit: limit, Offset: offset})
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
