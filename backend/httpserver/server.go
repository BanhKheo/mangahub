// Package httpserver is the Gin side of the MangaHub backend: the REST API,
// the WebSocket chat endpoint and the web UI. Accounts and libraries are
// handled in-process by backend/core; manga data comes from the Catalog
// Service over gRPC.
package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"

	"mangahub/backend/auth"
	"mangahub/backend/core"
	"mangahub/backend/httpserver/reader"
	"mangahub/backend/httpserver/websocket"
)

// Pinger reports whether the Catalog Service answers (for /health).
type Pinger interface {
	Ping(ctx context.Context) error
}

// APIServer serves the REST API and the WebSocket chat.
type APIServer struct {
	Router *gin.Engine

	core     *core.Core
	catalog  Pinger
	tokens   *auth.TokenManager
	hub      *websocket.ChatHub
	notifier *websocket.Notifier
	mangadex *reader.Client
	log      *slog.Logger
}

func New(c *core.Core, catalog Pinger, tokens *auth.TokenManager, hub *websocket.ChatHub, log *slog.Logger) *APIServer {
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	s := &APIServer{
		Router: gin.New(), core: c, catalog: catalog, tokens: tokens, hub: hub,
		notifier: websocket.NewNotifier(tokens, log), mangadex: reader.NewClient(log), log: log,
	}
	s.routes()
	return s
}

// Serve starts the chat hub, follows the backend's events and serves HTTP
// on lis until ctx is cancelled, then shuts down gracefully.
func (s *APIServer) Serve(ctx context.Context, lis net.Listener) error {
	go s.hub.Run(ctx)
	go s.notifier.Run(ctx)
	go s.core.Events.Follow(ctx, "http", s.onEvent)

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
