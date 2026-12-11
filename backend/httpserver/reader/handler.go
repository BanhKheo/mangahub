package reader

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"mangahub/backend/httpserver/internal/httpx"
	pb "mangahub/gen/mangahubpb"
)

// Languages a reader can pick; MangaDex codes.
var languages = map[string]bool{"en": true, "vi": true}

type handler struct {
	catalog  pb.MangaServiceClient
	mangadex *Client
	log      *slog.Logger
}

// Register adds the reader routes. Guests may see a manga's chapter list
// (titles, numbers, groups), as on any catalogue site, but reading needs an
// account, so a chapter's page list requires a login. The two image routes
// stay public because <img> tags cannot send a bearer token.
func Register(routes gin.IRoutes, catalog pb.MangaServiceClient, mangadex *Client, require gin.HandlerFunc, log *slog.Logger) {
	h := handler{catalog: catalog, mangadex: mangadex, log: log}
	routes.GET("/manga/:id/cover", h.cover)
	routes.GET("/manga/:id/chapters", h.chapters)
	routes.GET("/chapters/:chapter", require, h.chapter)
	routes.GET("/chapters/:chapter/pages/:n", h.page)
}

// title finds the MangaDex entry for a MangaHub manga id.
func (h *handler) title(c *gin.Context) (titleEntry, bool) {
	ctx, cancel := httpx.RPCContext(c)
	m, err := h.catalog.GetManga(ctx, &pb.GetMangaRequest{Id: c.Param("id")})
	cancel()
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return titleEntry{}, false
	}
	e, err := h.mangadex.Title(c.Request.Context(), m.GetId(), m.GetTitle(), m.GetCoverUrl())
	if err != nil {
		h.fail(c, err, m.GetTitle()+" is not on MangaDex")
		return titleEntry{}, false
	}
	return e, true
}

// GET /reader/manga/:id/cover
func (h *handler) cover(c *gin.Context) {
	e, ok := h.title(c)
	if !ok {
		return
	}
	data, ctype, err := h.mangadex.Cover(c.Request.Context(), e)
	if err != nil {
		h.fail(c, err, "this title has no cover on MangaDex")
		return
	}
	c.Header("Cache-Control", "public, max-age=86400")
	c.Data(http.StatusOK, ctype, data)
}

// GET /reader/manga/:id/chapters?lang=en&offset=0, with the title's
// original_language.
func (h *handler) chapters(c *gin.Context) {
	lang := c.DefaultQuery("lang", "en")
	if !languages[lang] {
		httpx.Fail(c, http.StatusBadRequest, "lang must be en or vi")
		return
	}
	offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil || offset < 0 || offset > 10000 {
		httpx.Fail(c, http.StatusBadRequest, "offset must be a number from 0 to 10000")
		return
	}
	e, ok := h.title(c)
	if !ok {
		return
	}
	page, err := h.mangadex.Chapters(c.Request.Context(), e.MangaDexID, lang, offset)
	if err != nil {
		h.fail(c, err, "no chapters found on MangaDex")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"mangadex_id": e.MangaDexID,
		// R-1: the reader's default direction ("ja" reads right to left)
		"original_language": h.mangadex.OriginalLanguage(c.Request.Context(), c.Param("id"), e),
		"chapters":          page,
	})
}

// GET /reader/chapters/:chapter: the page image URLs of one chapter.
func (h *handler) chapter(c *gin.Context) {
	id := c.Param("chapter")
	if !ValidChapterID(id) {
		httpx.Fail(c, http.StatusBadRequest, "not a MangaDex chapter id")
		return
	}
	n, err := h.mangadex.PageCount(c.Request.Context(), id)
	if err != nil {
		h.fail(c, err, "this chapter has no pages on MangaDex")
		return
	}
	pages := make([]string, n)
	for i := range pages {
		pages[i] = fmt.Sprintf("/reader/chapters/%s/pages/%d", id, i)
	}
	c.JSON(http.StatusOK, gin.H{"id": id, "pages": pages, "mangadex_url": "https://mangadex.org/chapter/" + id})
}

// GET /reader/chapters/:chapter/pages/:n
func (h *handler) page(c *gin.Context) {
	id := c.Param("chapter")
	n, err := strconv.Atoi(c.Param("n"))
	if !ValidChapterID(id) || err != nil || n < 0 {
		httpx.Fail(c, http.StatusBadRequest, "not a MangaDex chapter page")
		return
	}
	data, ctype, err := h.mangadex.Page(c.Request.Context(), id, n)
	if err != nil {
		h.fail(c, err, "page not found")
		return
	}
	c.Header("Cache-Control", "public, max-age=3600")
	c.Data(http.StatusOK, ctype, data)
}

func (h *handler) fail(c *gin.Context, err error, notFound string) {
	if errors.Is(err, ErrNotFound) {
		httpx.Fail(c, http.StatusNotFound, notFound)
		return
	}
	if c.Request.Context().Err() != nil {
		return // the browser gave up on this request
	}
	h.log.Warn("MangaDex unavailable", "path", c.Request.URL.Path, "error", err)
	httpx.Fail(c, http.StatusBadGateway, "MangaDex did not answer, try again shortly")
}
