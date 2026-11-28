package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"time"

	"github.com/spf13/cobra"

	"mangahub/pkg/models"
)

// udpClient talks to the notification server.
type udpClient struct {
	conn *net.UDPConn
}

func dialUDP(cfg cliConfig) (*udpClient, error) {
	addr, err := net.ResolveUDPAddr("udp", cfg.UDPAddr)
	if err != nil {
		return nil, err
	}
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		return nil, err
	}
	return &udpClient{conn: conn}, nil
}

func (c *udpClient) send(v any) error {
	data, _ := json.Marshal(v)
	_, err := c.conn.Write(data)
	return err
}

// read waits up to wait (0 = forever) for one datagram.
func (c *udpClient) read(wait time.Duration) (string, []byte, error) {
	if wait > 0 {
		c.conn.SetReadDeadline(time.Now().Add(wait))
	} else {
		c.conn.SetReadDeadline(time.Time{})
	}
	buf := make([]byte, 2048)
	n, err := c.conn.Read(buf)
	if err != nil {
		return "", nil, err
	}
	var env models.Envelope
	if err := json.Unmarshal(buf[:n], &env); err != nil {
		return "", nil, err
	}
	return env.Type, buf[:n], nil
}

// register sends the registration, retrying because datagrams can get lost.
func (c *udpClient) register(token string, all bool) (string, error) {
	for attempt := 1; attempt <= 3; attempt++ {
		if err := c.send(models.NotifyRequest{Type: models.NotifyRegister, Token: token, All: all}); err != nil {
			return "", err
		}
		typ, data, err := c.read(2 * time.Second)
		if err != nil {
			continue // lost, or the server is not there yet
		}
		var r models.Reply
		json.Unmarshal(data, &r)
		switch typ {
		case models.NotifyRegistered:
			return r.Message, nil
		case models.NotifyError:
			return "", errors.New(r.Message)
		}
	}
	return "", withHint(errors.New("no answer from the UDP notification server"), "Is the server running? Start it with: mangahub server start")
}

func notifyCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "notify", Short: "Chapter release notifications (UDP)"}

	var all bool
	subscribe := &cobra.Command{
		Use:   "subscribe",
		Short: "Listen for new chapters of the manga in your library (Ctrl+C to stop)",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			c, err := dialUDP(cfg)
			if err != nil {
				return err
			}
			defer c.conn.Close()
			fmt.Printf("Registering with the UDP notification server at %s...\n", cfg.UDPAddr)
			msg, err := c.register(cfg.Token, all)
			if err != nil {
				return err
			}
			fmt.Println(msg)
			fmt.Println("Waiting for chapter releases... (Press Ctrl+C to stop)")

			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
			defer stop()
			// Pings keep the registration alive; a ping that finds the server
			// restarted (no registration) triggers a new one.
			go func() {
				t := time.NewTicker(30 * time.Second)
				defer t.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-t.C:
						c.send(models.NotifyRequest{Type: models.NotifyRegister, Token: cfg.Token, All: all})
					}
				}
			}()
			context.AfterFunc(ctx, func() { c.conn.SetReadDeadline(time.Now()) })

			for {
				typ, data, err := c.read(0)
				if ctx.Err() != nil {
					c.send(models.NotifyRequest{Type: models.NotifyUnregister})
					fmt.Println("\nUnsubscribed from notifications.")
					return nil
				}
				if err != nil {
					continue // e.g. ICMP "port unreachable" while the server restarts
				}
				switch typ {
				case models.NotifyChapterRelease, models.NotifyTestMessage:
					var n models.Notification
					json.Unmarshal(data, &n)
					c.send(models.NotifyRequest{Type: models.NotifyAck, ID: n.ID})
					fmt.Printf("[%s] NEW: %s\n", clock(n.Timestamp), n.Message)
					if n.Type == models.NotifyChapterRelease {
						fmt.Printf("           Read it, then: mangahub progress update --manga-id %s --chapter %d\n", n.MangaID, n.Chapter)
					}
				case models.NotifyError:
					var r models.Reply
					json.Unmarshal(data, &r)
					fmt.Println("Server error:", r.Message)
				}
			}
		},
	}
	subscribe.Flags().BoolVar(&all, "all", false, "every release, not only the manga in your library")

	test := &cobra.Command{
		Use:   "test",
		Short: "Ask the server for a test notification",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := requireLogin()
			if err != nil {
				return err
			}
			c, err := dialUDP(cfg)
			if err != nil {
				return err
			}
			defer c.conn.Close()
			start := time.Now()
			if _, err := c.register(cfg.Token, false); err != nil {
				return err
			}
			defer c.send(models.NotifyRequest{Type: models.NotifyUnregister})
			c.send(models.NotifyRequest{Type: models.NotifyTest})
			for {
				typ, data, err := c.read(3 * time.Second)
				if err != nil {
					return errors.New("no test notification received")
				}
				if typ == models.NotifyTestMessage {
					var n models.Notification
					json.Unmarshal(data, &n)
					c.send(models.NotifyRequest{Type: models.NotifyAck, ID: n.ID})
					fmt.Printf("Received: %s (round trip %s)\n", n.Message, time.Since(start).Round(time.Millisecond))
					return nil
				}
			}
		},
	}

	cmd.AddCommand(subscribe, test)
	return cmd
}
