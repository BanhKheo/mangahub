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

// GET /api/library?status= and GET /users/library?status=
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

// POST /api/library and POST /users/library {"manga_id","status","current_chapter","rating"}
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
		Source: "http:" + clientName(c), OriginSession: c.GetHeader(SessionHeader),
	})
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	c.JSON(http.StatusCreated, EntryFromProto(e))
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
	e, err := h.library.UpdateProgress(ctx, &pb.UpdateProgressRequest{
		MangaId: req.MangaID, CurrentChapter: req.CurrentChapter, Status: req.Status, Rating: req.Rating,
		Source: "http:" + clientName(c), OriginSession: c.GetHeader(SessionHeader),
	})
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	c.JSON(http.StatusOK, EntryFromProto(e))
}

// DELETE /api/library/:manga_id and DELETE /users/library/:manga_id
func (h *handler) removeFromLibrary(c *gin.Context) {
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	if _, err := h.library.RemoveFromLibrary(ctx, &pb.RemoveFromLibraryRequest{MangaId: c.Param("manga_id")}); err != nil {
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
