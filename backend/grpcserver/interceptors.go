package grpcserver

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"mangahub/backend/auth"
	pb "mangahub/gen/mangahubpb"
)

// Methods callable without a token.
var publicMethods = map[string]bool{
	pb.AuthService_Register_FullMethodName:     true,
	pb.AuthService_Login_FullMethodName:        true,
	pb.MangaService_SearchManga_FullMethodName: true,
	pb.MangaService_GetManga_FullMethodName:    true,
	// Public, but a valid token still identifies the caller (to leave out
	// their library).
	pb.MangaService_RelatedManga_FullMethodName: true,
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
