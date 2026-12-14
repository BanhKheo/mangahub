// Package httpserver is the HTTP side of MangaHub: the REST API, the WebSocket
// chat endpoint and the web UI. Data requests are forwarded to the gRPC core.
package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"

	"mangahub/backend/auth"
	"mangahub/backend/config"
	"mangahub/backend/eventstream"
	"mangahub/backend/httpserver/reader"
	"mangahub/backend/httpserver/websocket"
	"mangahub/pkg/grpcclient"
)

// APIServer serves the REST API. It has no database of its own: the gRPC
// core owns the data, and JWTs are checked with the secret every server shares.
type APIServer struct {
	Router *gin.Engine

	core     *grpcclient.Client
	tokens   *auth.TokenManager
	hub      *websocket.ChatHub
	notifier *websocket.Notifier
	mangadex *reader.Client
	log      *slog.Logger
}

func New(core *grpcclient.Client, tokens *auth.TokenManager, hub *websocket.ChatHub, log *slog.Logger) *APIServer {
	if os.Getenv("GIN_MODE") == "" {
		gin.SetMode(gin.ReleaseMode)
	}
	s := &APIServer{
		Router: gin.New(), core: core, tokens: tokens, hub: hub,
		notifier: websocket.NewNotifier(tokens, log), mangadex: reader.NewClient(log), log: log,
	}
	s.routes()
	return s
}

// Run starts the chat hub, follows the core's events and serves HTTP on
// cfg.HTTPAddr until ctx is cancelled.
func Run(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	core, err := grpcclient.Dial(cfg.CoreAddr)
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
	go s.notifier.Run(ctx)
	go eventstream.Subscribe(ctx, s.core.Events, "api-server", s.tokens, s.log, s.onEvent)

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
