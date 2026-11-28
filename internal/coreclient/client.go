// Package coreclient connects the HTTP, TCP and UDP servers (and the CLI) to
// the gRPC core.
package coreclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"

	pb "mangahub/gen/mangahubpb"
	"mangahub/internal/auth"
)

// Client bundles the generated clients of every core service.
type Client struct {
	conn    *grpc.ClientConn
	Auth    pb.AuthServiceClient
	Manga   pb.MangaServiceClient
	Library pb.LibraryServiceClient
	Events  pb.EventServiceClient
	Health  healthpb.HealthClient
}

// Dial prepares a connection to the core at addr. It does not wait for the
// core to be up: calls made while it is down fail with codes.Unavailable,
// and the connection recovers on its own when the core comes back.
func Dial(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("dial core %s: %w", addr, err)
	}
	return &Client{
		conn:    conn,
		Auth:    pb.NewAuthServiceClient(conn),
		Manga:   pb.NewMangaServiceClient(conn),
		Library: pb.NewLibraryServiceClient(conn),
		Events:  pb.NewEventServiceClient(conn),
		Health:  healthpb.NewHealthClient(conn),
	}, nil
}

func (c *Client) Close() error { return c.conn.Close() }

// WithToken attaches a user's JWT to the outgoing call.
func WithToken(ctx context.Context, token string) context.Context {
	return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
}

// Ping asks the core's health service whether it is serving.
func (c *Client) Ping(ctx context.Context) error {
	resp, err := c.Health.Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil {
		return err
	}
	if resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return fmt.Errorf("core is %s", resp.GetStatus())
	}
	return nil
}

// Subscribe keeps an event stream open until ctx is cancelled and calls
// handle for every event. When the stream breaks it reconnects with growing
// pauses and asks for the events it missed. name identifies the subscriber
// in the core's logs; tokens signs the service token the stream needs.
func (c *Client) Subscribe(ctx context.Context, name string, tokens *auth.TokenManager, log *slog.Logger, handle func(*pb.Event)) {
	var lastSeq int64
	backoff := time.Second
	for ctx.Err() == nil {
		start := time.Now()
		err := c.stream(ctx, name, tokens, lastSeq, func(e *pb.Event) {
			lastSeq = e.GetSeq()
			handle(e)
		})
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > 30*time.Second {
			backoff = time.Second
		}
		log.Warn("event stream lost, retrying", "error", err, "retry_in", backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 10*time.Second)
	}
}

// stream runs one subscription until it breaks.
func (c *Client) stream(ctx context.Context, name string, tokens *auth.TokenManager, after int64, handle func(*pb.Event)) error {
	token, err := tokens.Issue(0, name, auth.RoleService)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := c.Events.Subscribe(WithToken(ctx, token), &pb.SubscribeRequest{Subscriber: name, AfterSeq: after},
		grpc.WaitForReady(true))
	if err != nil {
		return err
	}
	for {
		e, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return errors.New("core closed the stream")
		}
		if err != nil {
			return err
		}
		handle(e)
	}
}
