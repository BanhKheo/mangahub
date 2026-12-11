package library

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"mangahub/backend/httpserver/internal/httpx"
	pb "mangahub/gen/mangahubpb"
)

// GET /users/history?limit=50: the chapters the caller opened, newest first.
func (h *handler) getHistory(c *gin.Context) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "0"))
	if err != nil {
		httpx.Fail(c, http.StatusBadRequest, "limit must be a number")
		return
	}
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	resp, err := h.library.GetHistory(ctx, &pb.GetHistoryRequest{Limit: int32(limit)})
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	items := make([]HistoryEntry, 0, len(resp.GetItems()))
	for _, e := range resp.GetItems() {
		items = append(items, historyFromProto(e))
	}
	c.JSON(http.StatusOK, historyResponse{Items: items})
}

// POST /users/history {"manga_id","chapter_id","chapter"}: the caller opened
// a chapter. Opening it again moves it to the top; 50 are kept.
func (h *handler) recordHistory(c *gin.Context) {
	var req recordHistoryRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.MangaID == "" || req.ChapterID == "" {
		httpx.Fail(c, http.StatusBadRequest, "body must be JSON with manga_id, chapter_id and chapter")
		return
	}
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	e, err := h.library.RecordHistory(ctx, &pb.RecordHistoryRequest{MangaId: req.MangaID, ChapterId: req.ChapterID, Chapter: req.Chapter})
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	c.JSON(http.StatusCreated, historyFromProto(e))
}

// DELETE /users/history
func (h *handler) clearHistory(c *gin.Context) {
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	if _, err := h.library.ClearHistory(ctx, &pb.ClearHistoryRequest{}); err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	c.Status(http.StatusNoContent)
}
