package httpx

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/backend/auth"
)

// callTimeout bounds a whole request's work. Each call to the Catalog
// Service has its own, shorter deadline (MANGAHUB_CATALOG_TIMEOUT).
const callTimeout = 5 * time.Second

// RPCContext is the context for a call into the backend's services. It
// carries the claims the middleware verified (auth.WithClaims), not the raw
// token: the account and library services run in this process and read the
// caller from ctx. Nothing here goes into gRPC metadata, so a user's token
// is never forwarded to the Catalog Service.
func RPCContext(c *gin.Context) (context.Context, context.CancelFunc) {
	ctx := c.Request.Context()
	if claims, ok := Claims(c); ok {
		ctx = auth.WithClaims(ctx, claims)
	}
	return context.WithTimeout(ctx, callTimeout)
}

// FailRPC answers with the HTTP status that matches a gRPC error.
func FailRPC(c *gin.Context, log *slog.Logger, err error) {
	st := status.Convert(err)
	code := http.StatusInternalServerError
	switch st.Code() {
	case codes.InvalidArgument, codes.OutOfRange:
		code = http.StatusBadRequest
	case codes.Unauthenticated:
		code = http.StatusUnauthorized
	case codes.PermissionDenied:
		code = http.StatusForbidden
	case codes.NotFound:
		code = http.StatusNotFound
	case codes.AlreadyExists:
		code = http.StatusConflict
	case codes.FailedPrecondition:
		code = http.StatusUnprocessableEntity
	case codes.Unavailable, codes.DeadlineExceeded:
		code = http.StatusServiceUnavailable
		log.Warn("catalog unavailable", "path", c.Request.URL.Path, "code", st.Code().String(), "error", st.Message())
		Fail(c, code, "the catalog service is unavailable, try again shortly")
		return
	}
	Fail(c, code, st.Message())
}
