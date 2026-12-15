package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"golang.org/x/sync/errgroup"

	"mangahub/backend/app"
	"mangahub/backend/catalog"
	"mangahub/backend/config"
	"mangahub/pkg/utils"
)

func serverStartCmd() *cobra.Command {
	var catalogOnly, backendOnly bool
	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start the catalog and the backend in this process (Ctrl+C stops them)",
		Long: `A shortcut for development. For the demo, run the two programs separately
so the gRPC call between them crosses a process boundary:

  go run ./cmd/catalog     # Catalog Service, gRPC :9092, catalog.db
  go run ./cmd/backend     # Gin backend: HTTP+WS :8080, TCP :9090, UDP :9091, mangahub.db

Even in one process they talk over the network, exactly as when separate.
Settings come from environment variables, see README.md.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := config.Load()
			both := !catalogOnly && !backendOnly
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			g, ctx := errgroup.WithContext(ctx)

			fmt.Println("Starting MangaHub...")
			if both || catalogOnly {
				fmt.Printf("  Catalog Service     grpc://localhost%s  (database %s)\n", port(cfg.CatalogListen), cfg.CatalogDBPath)
				g.Go(func() error { return named("catalog", catalog.Run(ctx, cfg, utils.NewLogger("catalog"))) })
			}
			if both || backendOnly {
				fmt.Printf("  Backend HTTP + UI   http://localhost%s/ui/  (database %s)\n", port(cfg.HTTPAddr), cfg.DBPath)
				fmt.Printf("  WebSocket chat      ws://localhost%s/ws\n", port(cfg.HTTPAddr))
				fmt.Printf("  TCP progress sync   tcp://localhost%s\n", port(cfg.TCPAddr))
				fmt.Printf("  UDP notifications   udp://localhost%s\n", port(cfg.UDPAddr))
				g.Go(func() error { return named("backend", app.Run(ctx, cfg, utils.NewLogger("backend"))) })
			}
			fmt.Printf("Admin account: %s (password from MANGAHUB_ADMIN_PASSWORD)\nPress Ctrl+C to stop.\n\n", cfg.AdminUser)
			err := g.Wait()
			if err == nil {
				fmt.Println("All servers stopped.")
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&catalogOnly, "catalog-only", false, "start only the Catalog Service")
	cmd.Flags().BoolVar(&backendOnly, "backend-only", false, "start only the backend")
	return cmd
}

func named(name string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// port returns ":8080" for ":8080" and "0.0.0.0:8080".
func port(addr string) string {
	if _, p, err := net.SplitHostPort(addr); err == nil {
		return ":" + p
	}
	return addr
}
