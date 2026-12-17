package manga

import (
	"context"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"mangahub/backend/core"
	pb "mangahub/gen/mangahubpb"
)

// Releaser raises a manga's chapter count and tells the followers (the
// backend core does it with the UpdateChapters RPC and a UDP broadcast).
type Releaser interface {
	ReleaseChapter(ctx context.Context, mangaID, by string) (*pb.Manga, error)
}

// Library gives the caller's library rows; *core.LibraryService implements
// it in-process and reads the caller from ctx.
type Library interface {
	Entries(ctx context.Context) ([]core.LibraryEntry, error)
}

// Deps are what the manga handlers call.
type Deps struct {
	Catalog  pb.MangaServiceClient // the Catalog Service, over gRPC
	Library  Library               // the caller's library, in-process
	Releaser Releaser
	Timeout  time.Duration // deadline of each catalog call
}

// Register adds GET /manga, GET /manga/:id, GET /manga/:id/related and the
// older POST /manga/:id/release.
func Register(routes gin.IRoutes, d Deps, require, optional gin.HandlerFunc, log *slog.Logger) {
	h := handler{Deps: d, log: log}
	routes.GET("", optional, h.searchManga)
	routes.GET("/:id", optional, h.getManga)
	routes.GET("/:id/related", optional, h.relatedManga)
	routes.POST("/:id/release", require, h.releaseChapter)
}

// RegisterAdmin adds POST /admin/manga/:id/release; routes must already
// require a token.
func RegisterAdmin(routes gin.IRoutes, d Deps, log *slog.Logger) {
	h := handler{Deps: d, log: log}
	routes.POST("/manga/:id/release", h.releaseChapter)
}
