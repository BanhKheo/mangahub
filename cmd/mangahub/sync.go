package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"mangahub/pkg/models"
)

// syncConn is a TCP connection to the sync server.
type syncConn struct {
	conn net.Conn
	r    *bufio.Scanner
}

// dialSync connects and authenticates; it returns the server's welcome.
func dialSync(cfg cliConfig) (*syncConn, models.SyncWelcomeReply, error) {
	var w models.SyncWelcomeReply
	conn, err := net.DialTimeout("tcp", cfg.TCPAddr, 5*time.Second)
	if err != nil {
		return nil, w, withHint(fmt.Errorf("cannot reach the TCP sync server at %s", cfg.TCPAddr),
			"Is the server running? Start it with: mangahub server start")
	}
	c := &syncConn{conn: conn, r: bufio.NewScanner(conn)}
	if err := c.send(models.SyncRequest{Type: models.SyncAuth, Token: cfg.Token, Device: cfg.Device}); err != nil {
		conn.Close()
		return nil, w, err
	}
	typ, line, err := c.next(10 * time.Second)
	if err != nil {
		conn.Close()
		return nil, w, err
	}
	if typ != models.SyncWelcome {
		conn.Close()
		var e models.Reply
		json.Unmarshal(line, &e)
		return nil, w, withHint(errors.New(e.Message), "Log in again: mangahub auth login --username <name>")
	}
	json.Unmarshal(line, &w)
	return c, w, nil
}

func (c *syncConn) send(v any) error {
	data, _ := json.Marshal(v)
	c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := c.conn.Write(append(data, '\n'))
	return err
}

// next reads one line and returns its type; wait 0 means no deadline.
func (c *syncConn) next(wait time.Duration) (string, []byte, error) {
	if wait > 0 {
		c.conn.SetReadDeadline(time.Now().Add(wait))
	} else {
		c.conn.SetReadDeadline(time.Time{})
	}
	if !c.r.Scan() {
		if err := c.r.Err(); err != nil {
			return "", nil, err
		}
		return "", nil, errors.New("connection closed by server")
	}
	var env models.Envelope
	if err := json.Unmarshal(c.r.Bytes(), &env); err != nil {
		return "", nil, fmt.Errorf("bad message from server: %w", err)
	}
	return env.Type, c.r.Bytes(), nil
}

func describeSource(src string) string {
	kind, name, _ := strings.Cut(src, ":")
	switch kind {
	case "tcp":
		return fmt.Sprintf("device '%s'", name)
	case "http":
		return name + " (HTTP)"
	case "grpc":
		return name + " (gRPC)"
	}
	return src
}

func syncCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "sync", Short: "Real-time progress sync between your devices (TCP)"}

	connect := &cobra.Command{
		Use:     "connect",
		Aliases: []string{"monitor"},
		Short:   "Stay connected and show progress updates as they happen (Ctrl+C to stop)",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
			defer stop()
			fmt.Printf("Connecting to TCP sync server at %s...\n", cfg.TCPAddr)
			first := true
			for {
				c, w, err := dialSync(cfg)
				if err != nil {
					if first {
						return err
					}
					fmt.Printf("[%s] Reconnect failed (%v), retrying in 3s...\n", clock(time.Now().Unix()), err)
				} else {
					if first {
						fmt.Printf("Connected!\n  Server:     %s\n  User:       %s (id %d)\n  Device:     %s\n  Session ID: %s\n  Devices online: %d\n\n",
							cfg.TCPAddr, w.Username, w.UserID, w.Device, w.SessionID, w.Devices)
						fmt.Println("Monitoring real-time sync updates... (Press Ctrl+C to exit)")
					} else {
						fmt.Printf("[%s] Reconnected (session %s).\n", clock(time.Now().Unix()), w.SessionID)
					}
					first = false
					err = monitor(ctx, c)
					c.conn.Close()
					if ctx.Err() != nil {
						fmt.Println("\nDisconnected from sync server.")
						return nil
					}
					fmt.Printf("[%s] Connection lost: %v\n[%s] Reconnecting in 3s...\n", clock(time.Now().Unix()), err, clock(time.Now().Unix()))
				}
				select {
				case <-ctx.Done():
					return nil
				case <-time.After(3 * time.Second):
				}
			}
		},
	}

	var mangaID string
	var chapter int32
	push := &cobra.Command{
		Use:     "push",
		Short:   "Send a progress update over TCP and wait for the broadcast",
		Example: "  mangahub sync push --manga-id one-piece --chapter 1096",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			c, w, err := dialSync(cfg)
			if err != nil {
				return err
			}
			defer c.conn.Close()
			if err := c.send(models.SyncRequest{Type: models.SyncProgress, MangaID: mangaID, Chapter: &chapter}); err != nil {
				return err
			}
			for {
				typ, line, err := c.next(5 * time.Second)
				if err != nil {
					return err
				}
				switch typ {
				case models.SyncError:
					var e models.Reply
					json.Unmarshal(line, &e)
					return errors.New(e.Message)
				case models.SyncProgress:
					var u models.ProgressUpdate
					json.Unmarshal(line, &u)
					if u.MangaID == mangaID && u.Source == "tcp:"+w.Device {
						fmt.Printf("Progress synced over TCP: %s chapter %s (%s), broadcast to your %d connected device(s).\n",
							u.MangaTitle, chapters(u.Chapter, u.TotalChapters), statusLabel(u.Status), w.Devices)
						return nil
					}
				}
			}
		},
	}
	push.Flags().StringVar(&mangaID, "manga-id", "", "manga id")
	push.Flags().Int32Var(&chapter, "chapter", 0, "chapter number")
	push.MarkFlagRequired("manga-id")
	push.MarkFlagRequired("chapter")

	status := &cobra.Command{
		Use:   "status",
		Short: "Connect briefly and show the sync session details",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			start := time.Now()
			c, w, err := dialSync(cfg)
			if err != nil {
				return err
			}
			defer c.conn.Close()
			rtt := time.Since(start)
			c.send(models.SyncRequest{Type: models.SyncStatus})
			for {
				typ, line, err := c.next(5 * time.Second)
				if err != nil {
					return err
				}
				if typ == models.SyncStatus {
					var st models.SyncStatusReply
					json.Unmarshal(line, &st)
					fmt.Printf("TCP Sync Status:\n  Connection: active\n  Server:     %s\n  User:       %s\n  Session:    %s\n  Device:     %s\n  Devices online (incl. this check): %d\n  Handshake:  %s\n",
						cfg.TCPAddr, w.Username, st.SessionID, st.Device, st.Devices, rtt.Round(time.Millisecond))
					return nil
				}
			}
		},
	}

	cmd.AddCommand(connect, push, status)
	return cmd
}

// monitor prints updates until the connection ends or ctx is cancelled.
func monitor(ctx context.Context, c *syncConn) error {
	stop := context.AfterFunc(ctx, func() { c.conn.Close() })
	defer stop()
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if c.send(models.SyncRequest{Type: models.SyncPing}) != nil {
					return
				}
			}
		}
	}()
	for {
		typ, line, err := c.next(0)
		if err != nil {
			return err
		}
		switch typ {
		case models.SyncProgress:
			var u models.ProgressUpdate
			json.Unmarshal(line, &u)
			fmt.Printf("[%s] %s updated: %s -> chapter %s (%s)\n", clock(u.Timestamp), describeSource(u.Source),
				u.MangaTitle, chapters(u.Chapter, u.TotalChapters), statusLabel(u.Status))
		case models.SyncError:
			var e models.Reply
			json.Unmarshal(line, &e)
			fmt.Println("Server error:", e.Message)
		case models.SyncBye:
			return errors.New("server is shutting down")
		}
	}
}
