// Package udp implements the chapter release notification server, part of
// the Gin backend process. A client subscribes with a datagram carrying its
// token, and the server records the datagram's return address. When an admin
// releases a chapter, every subscribed address gets a new_chapter datagram
// (all of them, or only followers of that manga, as the client asked) and
// confirms it with an ack. Delivery is best-effort: unconfirmed
// notifications are sent again a few times, then dropped.
package udp

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"mangahub/backend/auth"
	"mangahub/backend/core"
)

const maxDatagram = 2048

// NotificationServer keeps the registered clients and delivers notifications.
type NotificationServer struct {
	RetryInterval time.Duration // wait this long for an ack before resending
	MaxAttempts   int           // sends per notification before giving up
	ClientTTL     time.Duration // registrations expire without a ping for this long

	events *core.Broker
	tokens *auth.TokenManager
	log    *slog.Logger
	conn   *net.UDPConn

	mu      sync.Mutex
	clients map[string]*subscriber // by address
	pending map[string]*delivery   // by notification id
	nextID  atomic.Int64
}

func New(events *core.Broker, tokens *auth.TokenManager, log *slog.Logger) *NotificationServer {
	return &NotificationServer{
		RetryInterval: time.Second,
		MaxAttempts:   3,
		ClientTTL:     90 * time.Second,
		events:        events,
		tokens:        tokens,
		log:           log,
		clients:       map[string]*subscriber{},
		pending:       map[string]*delivery{},
	}
}

// Serve reads datagrams from conn until ctx is cancelled.
func (s *NotificationServer) Serve(ctx context.Context, conn *net.UDPConn) error {
	s.conn = conn
	s.log.Info("UDP notification server listening", "addr", conn.LocalAddr().String())
	go s.events.Follow(ctx, "udp", s.onEvent)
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
