package auth

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"mangahub/backend/core"
	"mangahub/backend/httpserver/internal/httpx"
)

// Accounts is the account service the handlers call. *core.AuthService
// implements it in-process; Refresh reads the caller from ctx
// (auth.WithClaims), which httpx.RPCContext sets.
type Accounts interface {
	Register(ctx context.Context, username, email, password string) (core.Session, error)
	Login(ctx context.Context, login, password string) (core.Session, error)
	Refresh(ctx context.Context) (core.Session, error)
}

type handler struct {
	accounts Accounts
	log      *slog.Logger
}

// POST /auth/register {"username","email","password"}
func (h *handler) register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "invalid JSON body")
		return
	}
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	resp, err := h.accounts.Register(ctx, req.Username, req.Email, req.Password)
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	c.JSON(http.StatusCreated, toAuth(resp))
}

// POST /auth/login {"username","password"}; username may be an email.
func (h *handler) login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.Username == "" {
		req.Username = req.Email
	}
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	resp, err := h.accounts.Login(ctx, req.Username, req.Password)
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	c.JSON(http.StatusOK, toAuth(resp))
}

// POST /auth/refresh with a still-valid token returns a new token and its
// expires_at (F-3). An expired token gets 401: log in again.
func (h *handler) refresh(c *gin.Context) {
	ctx, cancel := httpx.RPCContext(c)
	defer cancel()
	resp, err := h.accounts.Refresh(ctx)
	if err != nil {
		httpx.FailRPC(c, h.log, err)
		return
	}
	c.JSON(http.StatusOK, toAuth(resp))
}

// GET /auth/me returns the token's user.
func (h *handler) me(c *gin.Context) {
	claims, _ := httpx.Claims(c)
	var exp int64
	if claims.ExpiresAt != nil {
		exp = claims.ExpiresAt.Unix()
	}
	c.JSON(http.StatusOK, meResponse{User: userJSON{ID: claims.UserID, Username: claims.Username, Role: claims.Role}, ExpiresAt: exp})
}
