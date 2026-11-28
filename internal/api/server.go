// Package api is the HTTP side of MangaHub: the REST API, the WebSocket
// chat endpoint and the web UI. Data requests are forwarded to the gRPC core.
package api

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "mangahub/gen/mangahubpb"
	"mangahub/internal/auth"
	"mangahub/internal/config"
	"mangahub/internal/coreclient"
	"mangahub/internal/websocket"
	"mangahub/pkg/models"
	"mangahub/web"
)

// APIServer serves the REST API. It has no database of its own: the gRPC
// core owns the data, and JWTs are checked with the secret every server shares.
type APIServer struct {
	Router *gin.Engine

	core   *coreclient.Client
	tokens *auth.TokenManager
	hub    *websocket.ChatHub
	log    *slog.Logger
}

func New(core *coreclient.Client, tokens *auth.TokenManager, hub *websocket.ChatHub, log *slog.Logger) *APIServer {
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	s := &APIServer{Router: gin.New(), core: core, tokens: tokens, hub: hub, log: log}
	s.routes()
	return s
}

func (s *APIServer) routes() {
	r := s.Router
	r.Use(s.recovery(), s.requestLog(), cors(), limitBody(64<<10))

	r.GET("/health", s.health)

	r.POST("/auth/register", s.register)
	r.POST("/auth/login", s.login)
	r.GET("/auth/me", s.requireAuth, s.me)

	r.GET("/manga", s.searchManga)
	r.GET("/manga/:id", s.optionalAuth, s.getManga)
	r.POST("/manga/:id/release", s.requireAuth, s.releaseChapter)

	r.GET("/users/library", s.requireAuth, s.getLibrary)
	r.POST("/users/library", s.requireAuth, s.addToLibrary)
	r.DELETE("/users/library/:manga_id", s.requireAuth, s.removeFromLibrary)
	r.PUT("/users/progress", s.requireAuth, s.updateProgress)

	chat := &websocket.Handler{Hub: s.hub, Tokens: s.tokens, CheckRoom: s.checkRoom, Log: s.log}
	r.GET("/ws/chat", gin.WrapH(chat))
	r.GET("/chat/history", s.requireAuth, s.chatHistory)

	static, _ := fs.Sub(web.Files, "static")
	r.StaticFS("/ui", http.FS(static))
	r.GET("/", func(c *gin.Context) { c.Redirect(http.StatusFound, "/ui/") })
	r.NoRoute(func(c *gin.Context) {
		fail(c, http.StatusNotFound, "no route for "+c.Request.Method+" "+c.Request.URL.Path)
	})
}

// Run starts the chat hub, follows the core's events and serves HTTP on
// cfg.HTTPAddr until ctx is cancelled.
func Run(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	core, err := coreclient.Dial(cfg.CoreAddr)
	if err != nil {
		return err
	}
	defer core.Close()
	lis, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.HTTPAddr, err)
	}
	tokens := auth.NewTokenManager(cfg.JWTSecret, auth.TokenTTL)
	return New(core, tokens, websocket.NewHub(log), log).Serve(ctx, lis)
}

// Serve serves on lis until ctx is cancelled, then shuts down gracefully.
func (s *APIServer) Serve(ctx context.Context, lis net.Listener) error {
	go s.hub.Run(ctx)
	go s.core.Subscribe(ctx, "api-server", s.tokens, s.log, s.onEvent)

	srv := &http.Server{Handler: s.Router, ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(lis) }()
	s.log.Info("HTTP API listening", "addr", lis.Addr().String(), "ui", "http://"+lis.Addr().String()+"/ui/")

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	s.log.Info("shutting down HTTP API")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// onEvent announces chapter releases in the chat: in the manga's room and
// in the general room.
func (s *APIServer) onEvent(e *pb.Event) {
	ch := e.GetChapter()
	if e.GetType() != pb.EventType_EVENT_TYPE_CHAPTER_RELEASED || ch == nil {
		return
	}
	text := fmt.Sprintf("New chapter: %s chapter %d is out!", ch.GetMangaTitle(), ch.GetChapter())
	s.hub.Announce(ch.GetMangaId(), text)
	s.hub.Announce(models.GeneralRoom, text)
}

// checkRoom allows a chat room per manga id.
func (s *APIServer) checkRoom(ctx context.Context, room string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, err := s.core.Manga.GetManga(ctx, &pb.GetMangaRequest{Id: room})
	if status.Code(err) == codes.NotFound {
		return fmt.Errorf("no manga %q: rooms are \"general\" or a manga id", room)
	}
	if err != nil {
		return errors.New("cannot check the room right now, try again")
	}
	return nil
}
