package manga

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	pb "mangahub/gen/mangahubpb"
)

func Register(routes gin.IRoutes, catalog pb.MangaServiceClient, library pb.LibraryServiceClient, require, optional gin.HandlerFunc, log *slog.Logger) {
	h := handler{catalog: catalog, library: library, log: log}
	routes.GET("", optional, h.searchManga)
	routes.GET("/:id", optional, h.getManga)
	routes.GET("/:id/related", optional, h.relatedManga)
	routes.POST("/:id/release", require, h.releaseChapter)
}
