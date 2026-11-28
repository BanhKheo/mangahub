package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	gws "github.com/gorilla/websocket"
	"github.com/spf13/cobra"
	"golang.org/x/sync/errgroup"

	"mangahub/internal/api"
	"mangahub/internal/config"
	"mangahub/internal/core"
	"mangahub/internal/coreclient"
	"mangahub/internal/tcp"
	"mangahub/internal/udp"
	"mangahub/pkg/models"
	"mangahub/pkg/utils"
)

func serverCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "server", Short: "Run or check the MangaHub servers"}

	var grpcOnly, httpOnly, tcpOnly, udpOnly bool
	start := &cobra.Command{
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
				g.Go(func() error { return named("gRPC core", core.Run(ctx, cfg, utils.NewLogger("grpc"))) })
			}
			if all || httpOnly {
				fmt.Printf("  HTTP API + web UI   http://localhost%s/ui/\n", port(cfg.HTTPAddr))
				fmt.Printf("  WebSocket chat      ws://localhost%s/ws/chat\n", port(cfg.HTTPAddr))
				g.Go(func() error { return named("HTTP API", api.Run(ctx, cfg, utils.NewLogger("http"))) })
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
	start.Flags().BoolVar(&grpcOnly, "grpc-only", false, "start only the gRPC core")
	start.Flags().BoolVar(&httpOnly, "http-only", false, "start only the HTTP API")
	start.Flags().BoolVar(&tcpOnly, "tcp-only", false, "start only the TCP sync server")
	start.Flags().BoolVar(&udpOnly, "udp-only", false, "start only the UDP notification server")

	status := &cobra.Command{
		Use:     "status",
		Aliases: []string{"ping", "health"},
		Short:   "Check that every server answers",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			fmt.Println("Testing MangaHub server connectivity...")
			fmt.Println()
			checks := []struct {
				name, addr string
				check      func() (string, error)
			}{
				{"HTTP API", cfg.HTTPURL, func() (string, error) { return checkHTTP(cfg) }},
				{"gRPC core", cfg.GRPCAddr, func() (string, error) { return checkGRPC(cfg) }},
				{"TCP sync", cfg.TCPAddr, func() (string, error) { return checkTCP(cfg) }},
				{"UDP notify", cfg.UDPAddr, func() (string, error) { return checkUDP(cfg) }},
				{"WebSocket chat", wsURL(cfg), func() (string, error) { return checkWS(cfg) }},
			}
			tw := newTable()
			fmt.Fprintln(tw, "SERVICE\tADDRESS\tSTATUS\tTIME\tDETAIL")
			failed := 0
			for _, c := range checks {
				start := time.Now()
				detail, err := c.check()
				took := time.Since(start).Round(time.Millisecond)
				state := "Online"
				if err != nil {
					state, detail = "Offline", err.Error()
					failed++
				}
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", c.name, c.addr, state, took, detail)
			}
			tw.Flush()
			switch failed {
			case 0:
				fmt.Println("\nOverall: all services reachable.")
			case len(checks):
				return withHint(errors.New("no service reachable"), "Start the servers: mangahub server start")
			default:
				fmt.Printf("\nOverall: degraded, %d of %d services unreachable.\n", failed, len(checks))
			}
			return nil
		},
	}

	cmd.AddCommand(start, status)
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

func checkHTTP(cfg cliConfig) (string, error) {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(cfg.HTTPURL + "/health")
	if err != nil {
		return "", errors.New("connection refused or timed out")
	}
	defer resp.Body.Close()
	var h struct {
		Status    string `json:"status"`
		Core      string `json:"core"`
		ChatUsers int    `json:"chat_users"`
	}
	json.NewDecoder(resp.Body).Decode(&h)
	return fmt.Sprintf("status %s, core %s, %d in chat", h.Status, h.Core, h.ChatUsers), nil
}

func checkGRPC(cfg cliConfig) (string, error) {
	client, err := coreclient.Dial(cfg.GRPCAddr)
	if err != nil {
		return "", err
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.Ping(ctx); err != nil {
		return "", errors.New("health check failed")
	}
	return "health: SERVING", nil
}

func checkTCP(cfg cliConfig) (string, error) {
	conn, err := net.DialTimeout("tcp", cfg.TCPAddr, 3*time.Second)
	if err != nil {
		return "", errors.New("connection refused")
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	conn.Write([]byte(`{"type":"ping"}` + "\n"))
	r := bufio.NewScanner(conn)
	var reply models.Reply
	if !r.Scan() || json.Unmarshal(r.Bytes(), &reply) != nil || reply.Type != models.SyncPong {
		return "", errors.New("no pong")
	}
	return "ping/pong ok", nil
}

func checkUDP(cfg cliConfig) (string, error) {
	c, err := dialUDP(cfg)
	if err != nil {
		return "", err
	}
	defer c.conn.Close()
	for range 2 {
		c.send(models.NotifyRequest{Type: models.NotifyPing})
		if typ, _, err := c.read(1500 * time.Millisecond); err == nil && typ == models.NotifyPong {
			return "ping/pong ok", nil
		}
	}
	return "", errors.New("no pong")
}

func checkWS(cfg cliConfig) (string, error) {
	u, err := url.Parse(wsURL(cfg))
	if err != nil {
		return "", err
	}
	dialer := gws.Dialer{HandshakeTimeout: 3 * time.Second}
	conn, _, err := dialer.Dial(u.String(), nil)
	if err != nil {
		return "", errors.New("upgrade handshake failed")
	}
	conn.Close()
	return "upgrade handshake ok", nil
}
