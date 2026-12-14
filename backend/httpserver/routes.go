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

func (s *APIServer) routes() {
	r := s.Router
	r.Use(s.recovery(), s.requestLog(), securityHeaders(), cors(), limitBody(64<<10))

	r.GET("/health", s.health)

	access := auth.Middleware{Tokens: s.tokens}
	auth.Register(r.Group("/auth"), s.core.Auth, s.tokens, access.Require, s.log)
	manga.Register(r.Group("/manga"), s.core.Manga, s.core.Library, access.Require, access.Optional, s.log)
	library.Register(r.Group("/users", access.Require), s.core.Library, s.log)
	reader.Register(r.Group("/reader"), s.core.Manga, s.mangadex, access.Require, s.log)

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
