// Package udp implements the chapter release notification server. Clients
// register with a datagram carrying their token; when an admin releases a
// chapter, every registered follower of that manga gets a notification and
// confirms it with an ack. Unconfirmed notifications are sent again.
package udp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"mangahub/backend/auth"
	"mangahub/backend/config"
	"mangahub/backend/eventstream"
	"mangahub/pkg/grpcclient"
)

const maxDatagram = 2048

// NotificationServer keeps the registered clients and delivers notifications.
type NotificationServer struct {
	RetryInterval time.Duration // wait this long for an ack before resending
	MaxAttempts   int           // sends per notification before giving up
	ClientTTL     time.Duration // registrations expire without a ping for this long

	core   *grpcclient.Client
	tokens *auth.TokenManager
	log    *slog.Logger
	conn   *net.UDPConn

	mu      sync.Mutex
	clients map[string]*subscriber // by address
	pending map[string]*delivery   // by notification id
	nextID  atomic.Int64
}

func New(core *grpcclient.Client, tokens *auth.TokenManager, log *slog.Logger) *NotificationServer {
	return &NotificationServer{
		RetryInterval: time.Second,
		MaxAttempts:   3,
		ClientTTL:     90 * time.Second,
		core:          core,
		tokens:        tokens,
		log:           log,
		clients:       map[string]*subscriber{},
		pending:       map[string]*delivery{},
	}
}

// Run connects to the core and serves on cfg.UDPAddr until ctx is cancelled.
func Run(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	core, err := grpcclient.Dial(cfg.CoreAddr)
	if err != nil {
		return err
	}
	defer core.Close()
	addr, err := net.ResolveUDPAddr("udp", cfg.UDPAddr)
	if err != nil {
		return err
	}
	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.UDPAddr, err)
	}
	return New(core, auth.NewTokenManager(cfg.JWTSecret, auth.TokenTTL), log).Serve(ctx, conn)
}

// Serve reads datagrams from conn until ctx is cancelled.
func (s *NotificationServer) Serve(ctx context.Context, conn *net.UDPConn) error {
	s.conn = conn
	s.log.Info("UDP notification server listening", "addr", conn.LocalAddr().String())
	go eventstream.Subscribe(ctx, s.core.Events, "udp-server", s.tokens, s.log, s.onEvent)
	go s.maintain(ctx)
	go func() {
		<-ctx.Done()
		conn.Close()
	}()

	buf := make([]byte, maxDatagram)
	for {
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				s.log.Info("shutting down UDP notification server")
				return nil
			}
			if errors.Is(err, net.ErrClosed) {
				return err
			}
			// Windows reports an ICMP "port unreachable" from an earlier send
			// as a read error; it concerns one client, not the server.
			s.log.Debug("UDP read error", "error", err)
			continue
		}
		s.handle(addr, buf[:n])
	}
}

func (s *NotificationServer) send(addr *net.UDPAddr, data []byte) {
	if _, err := s.conn.WriteToUDP(data, addr); err != nil && !errors.Is(err, net.ErrClosed) {
		s.log.Warn("UDP send failed", "addr", addr.String(), "error", err)
	}
}
