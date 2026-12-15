package httpserver

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// GET /api/health reports the backend and whether the Catalog Service
// answers. The backend itself is up whenever this answers; a stopped catalog
// makes the status "degraded" with 503.
func (s *APIServer) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	overall, catalog, code := "ok", "ok", http.StatusOK
	if err := s.catalog.Ping(ctx); err != nil {
		overall, catalog, code = "degraded", "unavailable", http.StatusServiceUnavailable
	}
	c.JSON(code, gin.H{"status": overall, "backend": "ok", "catalog": catalog,
		"chat_users": s.hub.Online(), "time": time.Now().Unix()})
}
