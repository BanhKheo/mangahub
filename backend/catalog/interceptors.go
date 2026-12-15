package catalog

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

// Methods that change the catalog need a token; reads are open to the backend.
var protectedMethods = map[string]bool{
	pb.MangaService_UpdateChapters_FullMethodName: true,
}

// authenticate puts the caller's claims into ctx when a valid token is sent.
// A missing or bad token is only an error for protected methods.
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
	}
	if protectedMethods[method] {
		return ctx, status.Error(codes.Unauthenticated, "this call needs a valid service token")
	}
	return ctx, nil
}

// unaryInterceptor authenticates and logs every call with its status code
// and duration.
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
