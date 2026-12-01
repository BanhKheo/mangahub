package library

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"mangahub/backend/httpserver/internal/httpx"
	pb "mangahub/gen/mangahubpb"
)

type handler struct {
	library pb.LibraryServiceClient
	log     *slog.Logger
}

// GET /users/library?status=
func (h *handler) getLibrary(c *gin.Context) {
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	resp, err := h.library.GetLibrary(ctx, &pb.GetLibraryRequest{Status: c.Query("status")})
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	items := make([]Entry, 0, len(resp.GetItems()))
	for _, e := range resp.GetItems() {
		items = append(items, EntryFromProto(e))
	}
	c.JSON(http.StatusOK, listResponse{Items: items, Total: len(items)})
}

// POST /users/library {"manga_id","status","current_chapter","rating"}
func (h *handler) addToLibrary(c *gin.Context) {
	var req addToLibraryRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.MangaID == "" {
		httpx.Fail(c, http.StatusBadRequest, "body must be JSON with at least manga_id")
		return
	}
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	e, err := h.library.AddToLibrary(ctx, &pb.AddToLibraryRequest{
		MangaId: req.MangaID, Status: req.Status, CurrentChapter: req.CurrentChapter, Rating: req.Rating,
	})
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	c.JSON(http.StatusCreated, EntryFromProto(e))
}

// PUT /users/progress {"manga_id","current_chapter","status","rating"};
// omitted fields keep their value. The change is broadcast to the user's
// TCP-connected devices.
func (h *handler) updateProgress(c *gin.Context) {
	var req updateProgressRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.MangaID == "" {
		httpx.Fail(c, http.StatusBadRequest, "body must be JSON with manga_id and current_chapter, status or rating")
		return
	}
	if req.CurrentChapter == nil && req.Status == nil && req.Rating == nil {
		httpx.Fail(c, http.StatusBadRequest, "nothing to update: send current_chapter, status or rating")
		return
	}
	client := strings.ToLower(c.GetHeader("X-Mangahub-Client"))
	if client == "" {
		client = "api"
	}
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	e, err := h.library.UpdateProgress(ctx, &pb.UpdateProgressRequest{
		MangaId: req.MangaID, CurrentChapter: req.CurrentChapter, Status: req.Status, Rating: req.Rating,
		Source: "http:" + client,
	})
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	c.JSON(http.StatusOK, EntryFromProto(e))
}

// DELETE /users/library/:manga_id
func (h *handler) removeFromLibrary(c *gin.Context) {
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	if _, err := h.library.RemoveFromLibrary(ctx, &pb.RemoveFromLibraryRequest{MangaId: c.Param("manga_id")}); err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	c.Status(http.StatusNoContent)
}
