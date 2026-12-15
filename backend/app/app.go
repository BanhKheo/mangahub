// Package app runs the Gin backend: one process that serves HTTP and the
// WebSocket chat, the TCP progress sync and the UDP notifications, all on
// the same backend core and event bus, and calls the Catalog Service over
// gRPC.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"net"

	"golang.org/x/sync/errgroup"

	"mangahub/backend/auth"
	"mangahub/backend/config"
	"mangahub/backend/core"
	"mangahub/backend/httpserver"
	"mangahub/backend/httpserver/websocket"
	"mangahub/backend/tcp"
	"mangahub/backend/udp"
	"mangahub/pkg/grpcclient"
)

// Listeners are the sockets the backend serves on. Tests pass their own,
// on random ports.
type Listeners struct {
	HTTP net.Listener
	TCP  net.Listener
	UDP  *net.UDPConn
}

// Listen opens the HTTP, TCP and UDP sockets from cfg.
func Listen(cfg config.Config) (Listeners, error) {
	var l Listeners
	var err error
	if l.HTTP, err = net.Listen("tcp", cfg.HTTPAddr); err != nil {
		return l, fmt.Errorf("listen HTTP %s: %w", cfg.HTTPAddr, err)
	}
	if l.TCP, err = net.Listen("tcp", cfg.TCPAddr); err != nil {
		l.HTTP.Close()
		return l, fmt.Errorf("listen TCP %s: %w", cfg.TCPAddr, err)
	}
	addr, err := net.ResolveUDPAddr("udp", cfg.UDPAddr)
	if err == nil {
		l.UDP, err = net.ListenUDP("udp", addr)
	}
	if err != nil {
		l.HTTP.Close()
		l.TCP.Close()
		return l, fmt.Errorf("listen UDP %s: %w", cfg.UDPAddr, err)
	}
	return l, nil
}

// Backend is the assembled backend process.
type Backend struct {
	Core    *core.Core
	Catalog *grpcclient.Client
	HTTP    *httpserver.APIServer
	TCP     *tcp.ProgressSyncServer
	UDP     *udp.NotificationServer
}

// New opens the backend database and connects (lazily) to the catalog.
func New(ctx context.Context, cfg config.Config, log *slog.Logger) (*Backend, error) {
	catalog, err := grpcclient.Dial(cfg.CatalogAddr)
	if err != nil {
		return nil, err
	}
	tokens := auth.NewTokenManager(cfg.JWTSecret, auth.TokenTTL)
	c, err := core.Open(cfg.DBPath, catalog.Manga, cfg.CatalogTimeout, tokens, log.With("part", "core"))
	if err != nil {
		catalog.Close()
		return nil, err
	}
	if err := c.Bootstrap(ctx, cfg.AdminUser, cfg.AdminPass); err != nil {
		c.Close()
		catalog.Close()
		return nil, err
	}
	return &Backend{
		Core:    c,
		Catalog: catalog,
		HTTP:    httpserver.New(c, catalog, tokens, websocket.NewHub(log), log.With("part", "http")),
		TCP:     tcp.New(c.Library, c.Events, tokens, log.With("part", "tcp")),
		UDP:     udp.New(c.Events, tokens, log.With("part", "udp")),
	}, nil
}

// Serve runs the HTTP, TCP and UDP servers until ctx is cancelled or one of
// them fails, then closes the database and the catalog connection.
func (b *Backend) Serve(ctx context.Context, l Listeners) error {
	defer b.Catalog.Close()
	defer b.Core.Close()
	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error { return named("HTTP", b.HTTP.Serve(ctx, l.HTTP)) })
	g.Go(func() error { return named("TCP", b.TCP.Serve(ctx, l.TCP)) })
	g.Go(func() error { return named("UDP", b.UDP.Serve(ctx, l.UDP)) })
	return g.Wait()
}

// Run opens the sockets from cfg and serves until ctx is cancelled.
func Run(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	b, err := New(ctx, cfg, log)
	if err != nil {
		return err
	}
	l, err := Listen(cfg)
	if err != nil {
		b.Core.Close()
		b.Catalog.Close()
		return err
	}
	log.Info("backend started", "http", cfg.HTTPAddr, "tcp", cfg.TCPAddr, "udp", cfg.UDPAddr,
		"catalog", cfg.CatalogAddr, "catalog_timeout", cfg.CatalogTimeout, "db", cfg.DBPath)
	return b.Serve(ctx, l)
}

func named(part string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", part, err)
	}
	return nil
}
