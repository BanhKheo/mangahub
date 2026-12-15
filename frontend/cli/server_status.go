package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	gws "github.com/gorilla/websocket"
	"github.com/spf13/cobra"

	"mangahub/pkg/grpcclient"
	"mangahub/pkg/models"
)

func serverStatusCmd() *cobra.Command {
	return &cobra.Command{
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
				{"gRPC catalog", cfg.GRPCAddr, func() (string, error) { return checkGRPC(cfg) }},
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
		Catalog   string `json:"catalog"`
		ChatUsers int    `json:"chat_users"`
	}
	json.NewDecoder(resp.Body).Decode(&h)
	return fmt.Sprintf("status %s, catalog %s, %d in chat", h.Status, h.Catalog, h.ChatUsers), nil
}

func checkGRPC(cfg cliConfig) (string, error) {
	client, err := grpcclient.Dial(cfg.GRPCAddr)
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
