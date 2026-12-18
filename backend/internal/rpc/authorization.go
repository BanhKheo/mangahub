package rpc

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/backend/auth"
)

// CurrentUser returns the claims of a logged-in user. Service tokens have
// no user behind them, so they cannot use per-user methods.
func CurrentUser(ctx context.Context) (*auth.Claims, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if c.UserID <= 0 {
		return nil, status.Error(codes.PermissionDenied, "this method needs a user token")
	}
	return c, nil
}

// RequireRole returns the caller's claims when the caller has one of roles.
func RequireRole(ctx context.Context, roles ...string) (*auth.Claims, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range roles {
		if c.Role == r {
			return c, nil
		}
	}
	return nil, status.Errorf(codes.PermissionDenied, "this action requires the %s role", strings.Join(roles, " or "))
}

// caller returns the verified claims the edge (HTTP middleware, TCP auth,
// gRPC interceptor) put into ctx. Claims whose token has expired since are
// refused, so a long-lived TCP session cannot outlive its token.
func caller(ctx context.Context) (*auth.Claims, error) {
	c, ok := auth.ClaimsFrom(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "login required")
	}
	if c.Expired(time.Now()) {
		return nil, status.Error(codes.Unauthenticated, "your session has expired, log in again")
	}
	return c, nil
}
