package httpserver

import (
	"io/fs"
	"net/http"

	"github.com/gin-gonic/gin"

	"mangahub/backend/httpserver/auth"
	"mangahub/backend/httpserver/internal/httpx"
	"mangahub/backend/httpserver/library"
	"mangahub/backend/httpserver/manga"
	"mangahub/backend/httpserver/reader"
	"mangahub/frontend/web"
)

// routes registers the API twice: under /api, the contract of the project
// specification that the TUI uses, and at the root, the older paths the web
// UI and the CLI still call. Both run the same handlers.
func (s *APIServer) routes() {
	r := s.Router
	r.Use(s.recovery(), s.requestLog(), securityHeaders(), cors(), limitBody(64<<10))

	access := auth.Middleware{Tokens: s.tokens}
	timeout := s.core.CatalogTimeout()
	mangaDeps := manga.Deps{Catalog: s.core.Catalog(), Library: s.core.Library, Releaser: s.core, Timeout: timeout}

	// Specification contract.
	api := r.Group("/api")
	api.GET("/health", s.health)
	auth.Register(api.Group("/auth"), s.core.Auth, s.tokens, access.Require, s.log)
	manga.Register(api.Group("/manga"), mangaDeps, access.Require, access.Optional, s.log)
	library.RegisterAPI(api.Group("/library", access.Require), s.core.Library, s.log)
	manga.RegisterAdmin(api.Group("/admin", access.Require), mangaDeps, s.log)
	r.GET("/ws", gin.WrapH(s.chatHandler()))

	// Paths used by the web UI and the CLI.
	r.GET("/health", s.health)
	auth.Register(r.Group("/auth"), s.core.Auth, s.tokens, access.Require, s.log)
	manga.Register(r.Group("/manga"), mangaDeps, access.Require, access.Optional, s.log)
	library.Register(r.Group("/users", access.Require), s.core.Library, s.log)
	reader.Register(r.Group("/reader"), s.core.Catalog(), s.mangadex, access.Require, s.log)
	r.GET("/ws/chat", gin.WrapH(s.chatHandler()))
	r.GET("/ws/notify", gin.WrapH(s.notifier))
	r.GET("/chat/history", access.Require, s.chatHistory)

	static, _ := fs.Sub(web.Files, "static")
	ui := staticUI(static)
	r.GET("/ui/*filepath", ui)
	r.HEAD("/ui/*filepath", ui)
	r.GET("/", func(c *gin.Context) { c.Redirect(http.StatusFound, "/ui/") })
	r.NoRoute(func(c *gin.Context) {
		httpx.Fail(c, http.StatusNotFound, "no route for "+c.Request.Method+" "+c.Request.URL.Path)
	})
}
