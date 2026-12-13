package httpserver

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"mangahub/backend/httpserver/internal/httpx"
)

// cors lets web pages on other origins call the API.
func cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Mangahub-Client")
		h.Set("Access-Control-Max-Age", "600")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
		}
	}
}

// securityHeaders sets the headers every response should carry: no MIME
// sniffing, no full URLs (with chapter ids) in the Referer sent to other
// sites, and no framing by other sites. The web UI adds a CSP on top, in
// staticUI.
func securityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
	}
}

func limitBody(n int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, n)
	}
}

func (s *APIServer) requestLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		p := c.Request.URL.Path
		isImage := strings.HasPrefix(p, "/reader/") && (strings.HasSuffix(p, "/cover") || strings.Contains(p, "/pages/"))
		if p == "/health" || strings.HasPrefix(p, "/ui/") || (isImage && c.Writer.Status() < 400) {
			return
		}
		s.log.Info("http", "method", c.Request.Method, "path", c.Request.URL.Path, "status", c.Writer.Status(),
			"duration", time.Since(start).Round(time.Microsecond), "client", c.ClientIP())
	}
}

func (s *APIServer) recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				s.log.Error("panic in handler", "path", c.Request.URL.Path, "panic", r)
				httpx.Abort(c, http.StatusInternalServerError, "internal error")
			}
		}()
		c.Next()
	}
}
