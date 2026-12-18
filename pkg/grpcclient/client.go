// Package grpcclient connects the Gin backend (and the CLI's grpc commands)
// to the Catalog Service.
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

// Client holds the generated clients of the Catalog Service.
type Client struct {
	conn   *grpc.ClientConn
	Manga  pb.MangaServiceClient
	Health healthpb.HealthClient
}

// Dial prepares a connection to the catalog at addr. It does not wait for
// the catalog to be up: calls made while it is down fail with
// codes.Unavailable (or DeadlineExceeded when the caller's deadline passes
// first), and the connection recovers on its own when the catalog is back.
func Dial(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("dial catalog %s: %w", addr, err)
	}
	return &Client{
		conn:   conn,
		Manga:  pb.NewMangaServiceClient(conn),
		Health: healthpb.NewHealthClient(conn),
	}, nil
}

func (c *Client) Close() error { return c.conn.Close() }

// WithToken sets the JWT of the outgoing call. It replaces any authorization
// already in ctx instead of adding a second one: the server reads the first
// value, so an appended token would be ignored.
func WithToken(ctx context.Context, token string) context.Context {
	md, _ := metadata.FromOutgoingContext(ctx) // a copy, safe to change
	if md == nil {
		md = metadata.MD{}
	}
	md.Set("authorization", "Bearer "+token)
	return metadata.NewOutgoingContext(ctx, md)
}

// Ping asks the catalog's health service whether it is serving.
func (c *Client) Ping(ctx context.Context) error {
	resp, err := c.Health.Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil {
		return err
	}
	if resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return fmt.Errorf("catalog is %s", resp.GetStatus())
	}
	return nil
}
