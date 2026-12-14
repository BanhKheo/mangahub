package library

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	pb "mangahub/gen/mangahubpb"
)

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
