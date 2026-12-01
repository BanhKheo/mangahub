package rpc

import (
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Internal logs the real error and hides it from the caller.
func Internal(log *slog.Logger, op string, err error) error {
	log.Error(op+" failed", "error", err)
	return status.Error(codes.Internal, "internal error, please try again")
}

func Invalid(format string, args ...any) error {
	return status.Errorf(codes.InvalidArgument, format, args...)
}
