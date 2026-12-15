package library

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	pb "mangahub/gen/mangahubpb"
)

// RegisterAPI adds the specification's library routes under /api/library;
// routes must already require a token.
func RegisterAPI(routes gin.IRoutes, library pb.LibraryServiceClient, log *slog.Logger) {
	h := handler{library: library, log: log}
	routes.GET("", h.getLibrary)
	routes.POST("", h.addToLibrary)
	routes.PUT("/:manga_id/progress", h.updateProgress)
	routes.DELETE("/:manga_id", h.removeFromLibrary)
}

// Register adds the older /users/... routes the web UI and the CLI call.
func Register(routes gin.IRoutes, library pb.LibraryServiceClient, log *slog.Logger) {
	h := handler{library: library, log: log}
	routes.GET("/library", h.getLibrary)
	routes.POST("/library", h.addToLibrary)
	routes.DELETE("/library/:manga_id", h.removeFromLibrary)
	routes.PUT("/progress", h.updateProgress)
	routes.GET("/history", h.getHistory)
	routes.POST("/history", h.recordHistory)
	routes.DELETE("/history", h.clearHistory)
}
