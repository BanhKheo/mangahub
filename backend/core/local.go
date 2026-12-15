package core

import (
	"context"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"mangahub/backend/auth"
	pb "mangahub/gen/mangahubpb"
)

// localAuth and localLibrary let the HTTP, TCP and WebSocket code use the
// account and library services through the generated client interfaces,
// although the services run in this process: these are plain function
// calls, not network calls. The caller's JWT travels in the context the same
// way as for a gRPC call ("authorization" metadata) and is verified here.

type localAuth struct {
	svc    *AuthService
	tokens *auth.TokenManager
}

func (l localAuth) Register(ctx context.Context, in *pb.RegisterRequest, _ ...grpc.CallOption) (*pb.AuthResponse, error) {
	return l.svc.Register(withCaller(ctx, l.tokens), in)
}

func (l localAuth) Login(ctx context.Context, in *pb.LoginRequest, _ ...grpc.CallOption) (*pb.AuthResponse, error) {
	return l.svc.Login(withCaller(ctx, l.tokens), in)
}

func (l localAuth) Refresh(ctx context.Context, in *pb.RefreshRequest, _ ...grpc.CallOption) (*pb.AuthResponse, error) {
	return l.svc.Refresh(withCaller(ctx, l.tokens), in)
}

type localLibrary struct {
	svc    *LibraryService
	tokens *auth.TokenManager
}

func (l localLibrary) GetLibrary(ctx context.Context, in *pb.GetLibraryRequest, _ ...grpc.CallOption) (*pb.GetLibraryResponse, error) {
	return l.svc.GetLibrary(withCaller(ctx, l.tokens), in)
}

func (l localLibrary) AddToLibrary(ctx context.Context, in *pb.AddToLibraryRequest, _ ...grpc.CallOption) (*pb.LibraryEntry, error) {
	return l.svc.AddToLibrary(withCaller(ctx, l.tokens), in)
}

func (l localLibrary) UpdateProgress(ctx context.Context, in *pb.UpdateProgressRequest, _ ...grpc.CallOption) (*pb.LibraryEntry, error) {
	return l.svc.UpdateProgress(withCaller(ctx, l.tokens), in)
}

func (l localLibrary) RemoveFromLibrary(ctx context.Context, in *pb.RemoveFromLibraryRequest, _ ...grpc.CallOption) (*pb.RemoveFromLibraryResponse, error) {
	return l.svc.RemoveFromLibrary(withCaller(ctx, l.tokens), in)
}

func (l localLibrary) GetHistory(ctx context.Context, in *pb.GetHistoryRequest, _ ...grpc.CallOption) (*pb.GetHistoryResponse, error) {
	return l.svc.GetHistory(withCaller(ctx, l.tokens), in)
}

func (l localLibrary) RecordHistory(ctx context.Context, in *pb.RecordHistoryRequest, _ ...grpc.CallOption) (*pb.HistoryEntry, error) {
	return l.svc.RecordHistory(withCaller(ctx, l.tokens), in)
}

func (l localLibrary) ClearHistory(ctx context.Context, in *pb.ClearHistoryRequest, _ ...grpc.CallOption) (*pb.ClearHistoryResponse, error) {
	return l.svc.ClearHistory(withCaller(ctx, l.tokens), in)
}

// withCaller verifies the token attached to ctx and puts its claims where
// rpc.CurrentUser finds them. A bad or missing token leaves ctx without
// claims, so per-user calls answer Unauthenticated.
func withCaller(ctx context.Context, tokens *auth.TokenManager) context.Context {
	md, _ := metadata.FromOutgoingContext(ctx)
	v := md.Get("authorization")
	if len(v) == 0 {
		return ctx
	}
	token := strings.TrimSpace(strings.TrimPrefix(v[0], "Bearer "))
	if claims, err := tokens.Verify(token); err == nil {
		return auth.WithClaims(ctx, claims)
	}
	return ctx
}
