package auth

import (
	"log/slog"

	"github.com/gin-gonic/gin"
)

func Register(routes gin.IRoutes, accounts Accounts, require gin.HandlerFunc, log *slog.Logger) {
	h := handler{accounts: accounts, log: log}
	routes.POST("/register", h.register)
	routes.POST("/login", h.login)
	routes.GET("/me", require, h.me)
	routes.POST("/refresh", require, h.refresh)
}
