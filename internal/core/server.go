// Package core implements the MangaHub gRPC services. The core is the only
// component that opens the database: the HTTP, TCP and UDP servers call these
// services and subscribe to the event stream to learn about changes.
package core

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	pb "mangahub/gen/mangahubpb"
	"mangahub/internal/auth"
	"mangahub/internal/config"
	"mangahub/internal/manga"
	"mangahub/internal/user"
	"mangahub/pkg/database"
)

// Service holds what every gRPC service needs.
type Service struct {
	users  *user.Repository
	manga  *manga.Repository
	tokens *auth.TokenManager
	broker *Broker
	health *health.Server
	log    *slog.Logger
}

func New(db *sql.DB, tokens *auth.TokenManager, log *slog.Logger) *Service {
	return &Service{
		users:  user.NewRepository(db),
		manga:  manga.NewRepository(db),
		tokens: tokens,
		broker: NewBroker(log),
		health: health.NewServer(),
		log:    log,
	}
}

// Events returns the broker the services publish to.
func (s *Service) Events() *Broker { return s.broker }

// Bootstrap loads the manga seed files from dataDir and creates the admin
// account if it does not exist.
func (s *Service) Bootstrap(ctx context.Context, dataDir, adminUser, adminPass string) error {
	list, warnings, err := manga.LoadDir(dataDir)
	if err != nil {
		return fmt.Errorf("load manga data: %w", err)
	}
	for _, w := range warnings {
		s.log.Warn("skipped manga entry", "detail", w)
	}
	added, err := s.manga.InsertMissing(ctx, list)
	if err != nil {
		return err
	}
	total, _ := s.manga.Count(ctx)
	s.log.Info("manga catalog ready", "dir", dataDir, "loaded", len(list), "added", added, "total", total)

	hash, err := auth.HashPassword(adminPass)
	if err != nil {
		return err
	}
	created, err := s.users.EnsureAdmin(ctx, adminUser, hash)
	if err != nil {
		return fmt.Errorf("create admin: %w", err)
	}
	if created {
		s.log.Info("admin account created", "username", adminUser)
	}
	return nil
}

// NewGRPCServer returns a gRPC server with every MangaHub service, the
// standard health service and reflection (so grpcurl can list the API).
func (s *Service) NewGRPCServer() *grpc.Server {
	gs := grpc.NewServer(
		grpc.ChainUnaryInterceptor(s.unaryInterceptor),
		grpc.ChainStreamInterceptor(s.streamInterceptor),
	)
	pb.RegisterAuthServiceServer(gs, &authServer{Service: s})
	pb.RegisterMangaServiceServer(gs, &mangaServer{Service: s})
	pb.RegisterLibraryServiceServer(gs, &libraryServer{Service: s})
	pb.RegisterEventServiceServer(gs, &eventServer{Service: s})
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
	db, err := database.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer db.Close()
	s := New(db, auth.NewTokenManager(cfg.JWTSecret, auth.TokenTTL), log)
	if err := s.Bootstrap(ctx, cfg.DataDir, cfg.AdminUser, cfg.AdminPass); err != nil {
		return err
	}
	lis, err := net.Listen("tcp", cfg.GRPCListen)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.GRPCListen, err)
	}
	return s.Serve(ctx, lis)
}

// ---------- authentication and logging interceptors ----------

// Methods callable without a token.
var publicMethods = map[string]bool{
	pb.AuthService_Register_FullMethodName:     true,
	pb.AuthService_Login_FullMethodName:        true,
	pb.MangaService_SearchManga_FullMethodName: true,
	pb.MangaService_GetManga_FullMethodName:    true,
}

func isPublic(method string) bool {
	return publicMethods[method] ||
		strings.HasPrefix(method, "/grpc.health.v1.Health/") ||
		strings.HasPrefix(method, "/grpc.reflection.")
}

// authenticate puts the caller's claims into ctx. A missing or bad token is
// only an error for methods that are not public.
func (s *Service) authenticate(ctx context.Context, method string) (context.Context, error) {
	var token string
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if v := md.Get("authorization"); len(v) > 0 {
			token = strings.TrimSpace(strings.TrimPrefix(v[0], "Bearer "))
		}
	}
	if token != "" {
		if claims, err := s.tokens.Verify(token); err == nil {
			return auth.WithClaims(ctx, claims), nil
		}
		if !isPublic(method) {
			return ctx, status.Error(codes.Unauthenticated, "invalid or expired token, please log in again")
		}
	}
	if !isPublic(method) {
		return ctx, status.Error(codes.Unauthenticated, "missing token: send \"authorization: Bearer <token>\"")
	}
	return ctx, nil
}

func (s *Service) unaryInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	start := time.Now()
	ctx, err := s.authenticate(ctx, info.FullMethod)
	var resp any
	if err == nil {
		resp, err = handler(ctx, req)
	}
	level := slog.LevelInfo
	if strings.HasPrefix(info.FullMethod, "/grpc.health.v1.Health/") {
		level = slog.LevelDebug
	}
	s.log.Log(ctx, level, "rpc", "method", info.FullMethod, "code", status.Code(err).String(),
		"duration", time.Since(start).Round(time.Microsecond))
	return resp, err
}

func (s *Service) streamInterceptor(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	ctx, err := s.authenticate(ss.Context(), info.FullMethod)
	if err != nil {
		s.log.Warn("stream rejected", "method", info.FullMethod, "error", err)
		return err
	}
	return handler(srv, &authedStream{ServerStream: ss, ctx: ctx})
}

// authedStream swaps in the context that carries the caller's claims.
type authedStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *authedStream) Context() context.Context { return s.ctx }
