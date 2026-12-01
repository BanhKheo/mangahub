// Package grpcclient connects the HTTP, TCP and UDP servers (and the CLI) to
// the gRPC core.
package grpcclient

import (
	"context"
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"

	pb "mangahub/gen/mangahubpb"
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
