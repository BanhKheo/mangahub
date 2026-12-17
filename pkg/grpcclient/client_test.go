package grpcclient

import (
	"context"
	"testing"

	"google.golang.org/grpc/metadata"
)

// The catalog reads the first authorization value. Setting a token on a
// context that already has one must replace it, or the service token the
// backend sets for UpdateChapters would sit behind a user's token unused.
func TestWithTokenReplaces(t *testing.T) {
	ctx := WithToken(context.Background(), "user-token")
	ctx = WithToken(ctx, "service-token")
	md, _ := metadata.FromOutgoingContext(ctx)
	if got := md.Get("authorization"); len(got) != 1 || got[0] != "Bearer service-token" {
		t.Fatalf("authorization = %q, want only the service token", got)
	}
	// Replacing in a child context leaves the parent's token as it was.
	parent := WithToken(context.Background(), "a")
	_ = WithToken(parent, "b")
	pmd, _ := metadata.FromOutgoingContext(parent)
	if got := pmd.Get("authorization"); len(got) != 1 || got[0] != "Bearer a" {
		t.Fatalf("parent context changed: %q", got)
	}
}
