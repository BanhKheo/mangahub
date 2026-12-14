package auth

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	tokenauth "mangahub/backend/auth"
	pb "mangahub/gen/mangahubpb"
)

func Register(routes gin.IRoutes, accounts pb.AuthServiceClient, tokens *tokenauth.TokenManager, require gin.HandlerFunc, log *slog.Logger) {
	h := handler{accounts: accounts, tokens: tokens, log: log}
	routes.POST("/register", h.register)
	routes.POST("/login", h.login)
	routes.GET("/me", require, h.me)
	routes.POST("/refresh", require, h.refresh)
}
