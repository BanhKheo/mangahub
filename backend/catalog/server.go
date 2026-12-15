// Package catalog is the MangaHub Catalog Service: a separate process that
// owns the manga table in its own SQLite file and answers the Gin backend's
// gRPC calls (SearchManga, GetManga, RelatedManga, UpdateChapters).
package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"mangahub/backend/auth"
	"mangahub/backend/config"
	pb "mangahub/gen/mangahubpb"
)

// Service holds what the gRPC server needs.
type Service struct {
	store  *Store
	tokens *auth.TokenManager
	health *health.Server
	log    *slog.Logger
}

// Open opens the catalog database at path.
func Open(path string, tokens *auth.TokenManager, log *slog.Logger) (*Service, error) {
	store, err := OpenStore(path)
	if err != nil {
		return nil, err
	}
	return &Service{store: store, tokens: tokens, health: health.NewServer(), log: log}, nil
}

// Close releases the database after the server has stopped.
func (s *Service) Close() error { return s.store.Close() }

// Store gives tests direct access to the catalog data.
func (s *Service) Store() *Store { return s.store }

// NewGRPCServer returns a gRPC server with the MangaService, the standard
// health service and reflection (so grpcurl can list the API).
func (s *Service) NewGRPCServer() *grpc.Server {
	gs := grpc.NewServer(grpc.ChainUnaryInterceptor(s.unaryInterceptor))
	pb.RegisterMangaServiceServer(gs, &mangaService{manga: s.store, log: s.log})
	healthpb.RegisterHealthServer(gs, s.health)
	reflection.Register(gs)
	return gs
}

// Serve answers gRPC calls on lis until ctx is cancelled, then stops
// gracefully, giving running calls 5 seconds.
func (s *Service) Serve(ctx context.Context, lis net.Listener) error {
	gs := s.NewGRPCServer()
	go func() {
		<-ctx.Done()
		s.log.Info("shutting down the catalog service")
		s.health.Shutdown()
		done := make(chan struct{})
		go func() { gs.GracefulStop(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			gs.Stop()
		}
	}()
	s.log.Info("catalog gRPC service listening", "addr", lis.Addr().String())
	return gs.Serve(lis)
}

// Run opens the catalog database, seeds it if it is empty and serves on
// cfg.CatalogListen.
func Run(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	s, err := Open(cfg.CatalogDBPath, auth.NewTokenManager(cfg.JWTSecret, auth.TokenTTL), log)
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.Bootstrap(ctx, cfg.DataDir); err != nil {
		return err
	}
	lis, err := net.Listen("tcp", cfg.CatalogListen)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.CatalogListen, err)
	}
	return s.Serve(ctx, lis)
}
