package httpserver

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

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
