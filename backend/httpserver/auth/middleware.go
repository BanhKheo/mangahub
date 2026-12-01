package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	tokenauth "mangahub/backend/auth"
	"mangahub/backend/httpserver/internal/httpx"
)

type Middleware struct{ Tokens *tokenauth.TokenManager }

// Require rejects requests without a valid "Authorization: Bearer <jwt>".
func (m Middleware) Require(c *gin.Context) {
	token := bearer(c)
	if token == "" {
		httpx.Abort(c, http.StatusUnauthorized, "missing token: send \"Authorization: Bearer <token>\"")
		return
	}
	claims, err := m.Tokens.Verify(token)
	if err != nil || claims.UserID <= 0 {
		httpx.Abort(c, http.StatusUnauthorized, "invalid or expired token, please log in again")
		return
	}
	httpx.SetIdentity(c, claims, token)
}

// Optional records the user when a valid token is sent and ignores it otherwise.
func (m Middleware) Optional(c *gin.Context) {
	if token := bearer(c); token != "" {
		if claims, err := m.Tokens.Verify(token); err == nil && claims.UserID > 0 {
			httpx.SetIdentity(c, claims, token)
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
