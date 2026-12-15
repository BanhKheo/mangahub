package rpc

import (
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/backend/auth"
)

// CurrentUser returns the claims of a logged-in user. Service tokens have
// no user behind them, so they cannot use per-user methods.
func CurrentUser(ctx context.Context) (*auth.Claims, error) {
	c, ok := auth.ClaimsFrom(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "login required")
	}
	if c.UserID <= 0 {
		return nil, status.Error(codes.PermissionDenied, "this method needs a user token")
	}
	return c, nil
}

func RequireRole(ctx context.Context, roles ...string) (*auth.Claims, error) {
	c, ok := auth.ClaimsFrom(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "login required")
	}
	for _, r := range roles {
		if c.Role == r {
			return c, nil
		}
	}
	return nil, status.Errorf(codes.PermissionDenied, "this action requires the %s role", strings.Join(roles, " or "))
}
