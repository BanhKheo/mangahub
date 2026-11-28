package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/internal/auth"
)

const (
	claimsKey = "claims"
	tokenKey  = "token"
)

// requireAuth rejects requests without a valid "Authorization: Bearer <jwt>".
func (s *APIServer) requireAuth(c *gin.Context) {
	token := bearer(c)
	if token == "" {
		abort(c, http.StatusUnauthorized, "missing token: send \"Authorization: Bearer <token>\"")
		return
	}
	claims, err := s.tokens.Verify(token)
	if err != nil || claims.UserID <= 0 {
		abort(c, http.StatusUnauthorized, "invalid or expired token, please log in again")
		return
	}
	c.Set(claimsKey, claims)
	c.Set(tokenKey, token)
}

// optionalAuth records the user when a valid token is sent and ignores it otherwise.
func (s *APIServer) optionalAuth(c *gin.Context) {
	if token := bearer(c); token != "" {
		if claims, err := s.tokens.Verify(token); err == nil && claims.UserID > 0 {
			c.Set(claimsKey, claims)
			c.Set(tokenKey, token)
		}
	}
}

func bearer(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

func claimsOf(c *gin.Context) (*auth.Claims, bool) {
	v, ok := c.Get(claimsKey)
	if !ok {
		return nil, false
	}
	claims, ok := v.(*auth.Claims)
	return claims, ok
}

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

func limitBody(n int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, n)
	}
}

func (s *APIServer) requestLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		if c.Request.URL.Path == "/health" || strings.HasPrefix(c.Request.URL.Path, "/ui/") {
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
				abort(c, http.StatusInternalServerError, "internal error")
			}
		}()
		c.Next()
	}
}

type errorBody struct {
	Error string `json:"error"`
}

func fail(c *gin.Context, code int, msg string) {
	c.JSON(code, errorBody{Error: msg})
}

func abort(c *gin.Context, code int, msg string) {
	c.AbortWithStatusJSON(code, errorBody{Error: msg})
}

// failRPC answers with the HTTP status that matches a gRPC error.
func (s *APIServer) failRPC(c *gin.Context, err error) {
	st := status.Convert(err)
	code := http.StatusInternalServerError
	switch st.Code() {
	case codes.InvalidArgument, codes.OutOfRange:
		code = http.StatusBadRequest
	case codes.Unauthenticated:
		code = http.StatusUnauthorized
	case codes.PermissionDenied:
		code = http.StatusForbidden
	case codes.NotFound:
		code = http.StatusNotFound
	case codes.AlreadyExists:
		code = http.StatusConflict
	case codes.FailedPrecondition:
		code = http.StatusUnprocessableEntity
	case codes.Unavailable, codes.DeadlineExceeded:
		code = http.StatusServiceUnavailable
		s.log.Warn("core unavailable", "path", c.Request.URL.Path, "error", st.Message())
		fail(c, code, "the MangaHub core service is unavailable, try again shortly")
		return
	}
	fail(c, code, st.Message())
}
