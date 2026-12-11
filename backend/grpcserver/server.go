// Package grpcserver implements the MangaHub gRPC services. The core is the only
// component that opens the database: the HTTP, TCP and UDP servers call these
// services and subscribe to the event stream to learn about changes.
package grpcserver

import (
	"context"
	"database/sql"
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
	authservice "mangahub/backend/grpcserver/auth"
	"mangahub/backend/grpcserver/events"
	"mangahub/backend/grpcserver/internal/storage/database"
	"mangahub/backend/grpcserver/internal/storage/manga"
	"mangahub/backend/grpcserver/internal/storage/user"
	"mangahub/backend/grpcserver/library"
	mangaservice "mangahub/backend/grpcserver/manga"
	pb "mangahub/gen/mangahubpb"
)

// Service owns the dependencies used to assemble the gRPC server.
type Service struct {
	db       *sql.DB
	accounts *user.Accounts
	library  *user.Library
	history  *user.History
	manga    *manga.Repository
	tokens   *auth.TokenManager
	broker   *events.Broker
	health   *health.Server
	log      *slog.Logger
}

// Open opens the core's database and wires its repositories to the services.
func Open(path string, tokens *auth.TokenManager, log *slog.Logger) (*Service, error) {
	db, err := database.Open(path)
	if err != nil {
		return nil, err
	}
	return &Service{
		db:       db,
		accounts: user.NewAccounts(db),
		library:  user.NewLibrary(db),
		history:  user.NewHistory(db),
		manga:    manga.NewRepository(db),
		tokens:   tokens,
		broker:   events.NewBroker(log),
		health:   health.NewServer(),
		log:      log,
	}, nil
}

// Close releases the database after the server has stopped.
func (s *Service) Close() error { return s.db.Close() }

// Events returns the broker the services publish to.
func (s *Service) Events() *events.Broker { return s.broker }

// NewGRPCServer returns a gRPC server with every MangaHub service, the
// standard health service and reflection (so grpcurl can list the API).
func (s *Service) NewGRPCServer() *grpc.Server {
	gs := grpc.NewServer(
		grpc.ChainUnaryInterceptor(s.unaryInterceptor),
		grpc.ChainStreamInterceptor(s.streamInterceptor),
	)
	pb.RegisterAuthServiceServer(gs, authservice.New(s.accounts, s.tokens, s.log))
	pb.RegisterMangaServiceServer(gs, mangaservice.New(s.manga, s.broker, s.log))
	pb.RegisterLibraryServiceServer(gs, library.New(s.library, s.history, s.manga, s.broker, s.log))
	pb.RegisterEventServiceServer(gs, events.New(s.broker, s.log))
	healthpb.RegisterHealthServer(gs, s.health)
	reflection.Register(gs)
	return gs
}

// Serve answers gRPC calls on lis until ctx is cancelled, then stops
// gracefully: event streams are closed and running calls get 5 seconds.
func (s *Service) Serve(ctx context.Context, lis net.Listener) error {
	gs := s.NewGRPCServer()
	go func() {
		<-ctx.Done()
		s.log.Info("shutting down gRPC server")
		s.health.Shutdown()
		s.broker.Close()
		done := make(chan struct{})
		go func() { gs.GracefulStop(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			gs.Stop()
		}
	}()
	s.log.Info("gRPC server listening", "addr", lis.Addr().String())
	return gs.Serve(lis)
}

// Run opens the database, bootstraps it and serves on cfg.GRPCListen.
func Run(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	s, err := Open(cfg.DBPath, auth.NewTokenManager(cfg.JWTSecret, auth.TokenTTL), log)
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.Bootstrap(ctx, cfg.DataDir, cfg.AdminUser, cfg.AdminPass); err != nil {
		return err
	}
	lis, err := net.Listen("tcp", cfg.GRPCListen)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.GRPCListen, err)
	}
	return s.Serve(ctx, lis)
}
