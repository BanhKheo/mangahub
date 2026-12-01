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

	"mangahub/backend/config"
	"mangahub/backend/grpcserver"
	"mangahub/backend/httpserver"
	"mangahub/backend/tcp"
	"mangahub/backend/udp"
	"mangahub/pkg/utils"
)

func serverStartCmd() *cobra.Command {
	var grpcOnly, httpOnly, tcpOnly, udpOnly bool
	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start every server in this process (Ctrl+C stops them gracefully)",
		Long: `Starts the gRPC core, the HTTP API (with WebSocket chat and web UI), the TCP
sync server and the UDP notification server. Each still listens on its own
port and they talk to each other over the network, exactly as when they run
as separate programs (cmd/grpc-server, cmd/api-server, ...).

Settings come from environment variables, see README.md: MANGAHUB_DB_PATH,
MANGAHUB_DATA_DIR, MANGAHUB_HTTP_ADDR, MANGAHUB_JWT_SECRET, ...`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := config.Load()
			all := !grpcOnly && !httpOnly && !tcpOnly && !udpOnly
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			g, ctx := errgroup.WithContext(ctx)

			fmt.Println("Starting MangaHub server components...")
			if all || grpcOnly {
				fmt.Printf("  gRPC core service   grpc://localhost%s  (database %s)\n", port(cfg.GRPCListen), cfg.DBPath)
				g.Go(func() error { return named("gRPC core", grpcserver.Run(ctx, cfg, utils.NewLogger("grpc"))) })
			}
			if all || httpOnly {
				fmt.Printf("  HTTP API + web UI   http://localhost%s/ui/\n", port(cfg.HTTPAddr))
				fmt.Printf("  WebSocket chat      ws://localhost%s/ws/chat\n", port(cfg.HTTPAddr))
				g.Go(func() error { return named("HTTP API", httpserver.Run(ctx, cfg, utils.NewLogger("http"))) })
			}
			if all || tcpOnly {
				fmt.Printf("  TCP sync server     tcp://localhost%s\n", port(cfg.TCPAddr))
				g.Go(func() error { return named("TCP sync", tcp.Run(ctx, cfg, utils.NewLogger("tcp"))) })
			}
			if all || udpOnly {
				fmt.Printf("  UDP notifications   udp://localhost%s\n", port(cfg.UDPAddr))
				g.Go(func() error { return named("UDP notify", udp.Run(ctx, cfg, utils.NewLogger("udp"))) })
			}
			fmt.Printf("Admin account: %s (password from MANGAHUB_ADMIN_PASSWORD)\nPress Ctrl+C to stop.\n\n", cfg.AdminUser)
			err := g.Wait()
			if err == nil {
				fmt.Println("All servers stopped.")
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&grpcOnly, "grpc-only", false, "start only the gRPC core")
	cmd.Flags().BoolVar(&httpOnly, "http-only", false, "start only the HTTP API")
	cmd.Flags().BoolVar(&tcpOnly, "tcp-only", false, "start only the TCP sync server")
	cmd.Flags().BoolVar(&udpOnly, "udp-only", false, "start only the UDP notification server")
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
