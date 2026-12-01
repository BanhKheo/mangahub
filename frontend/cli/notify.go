package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/spf13/cobra"

	"mangahub/pkg/models"
)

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
