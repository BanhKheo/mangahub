// Package udp implements the chapter release notification server. Clients
// register with a datagram carrying their token; when an admin releases a
// chapter, every registered follower of that manga gets a notification and
// confirms it with an ack. Unconfirmed notifications are sent again.
package udp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	pb "mangahub/gen/mangahubpb"
	"mangahub/internal/auth"
	"mangahub/internal/config"
	"mangahub/internal/coreclient"
	"mangahub/pkg/models"
)

const maxDatagram = 2048

// NotificationServer keeps the registered clients and delivers notifications.
type NotificationServer struct {
	RetryInterval time.Duration // wait this long for an ack before resending
	MaxAttempts   int           // sends per notification before giving up
	ClientTTL     time.Duration // registrations expire without a ping for this long

	core   *coreclient.Client
	tokens *auth.TokenManager
	log    *slog.Logger
	conn   *net.UDPConn

	mu      sync.Mutex
	clients map[string]*subscriber // by address
	pending map[string]*delivery   // by notification id
	nextID  atomic.Int64
}

type subscriber struct {
	addr     *net.UDPAddr
	userID   int64
	username string
	all      bool // every release, not only the manga in the user's library
	lastSeen time.Time
	failures int // notifications that were never acked in a row
}

type delivery struct {
	addr     *net.UDPAddr
	data     []byte
	attempts int
	lastSent time.Time
}

func New(core *coreclient.Client, tokens *auth.TokenManager, log *slog.Logger) *NotificationServer {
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
	core, err := coreclient.Dial(cfg.CoreAddr)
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
	go s.core.Subscribe(ctx, "udp-server", s.tokens, s.log, s.onEvent)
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

func (s *NotificationServer) handle(addr *net.UDPAddr, data []byte) {
	var req models.NotifyRequest
	if err := json.Unmarshal(data, &req); err != nil {
		s.reply(addr, models.Reply{Type: models.NotifyError, Message: "invalid JSON"})
		return
	}
	key := addr.String()
	switch req.Type {
	case models.NotifyRegister:
		claims, err := s.tokens.Verify(req.Token)
		if err != nil || claims.UserID <= 0 {
			s.reply(addr, models.Reply{Type: models.NotifyError, Message: "registration failed: invalid or expired token"})
			return
		}
		s.mu.Lock()
		_, renewed := s.clients[key]
		s.clients[key] = &subscriber{addr: addr, userID: claims.UserID, username: claims.Username, all: req.All, lastSeen: time.Now()}
		count := len(s.clients)
		s.mu.Unlock()
		scope := "manga in your library"
		if req.All {
			scope = "all manga"
		}
		if renewed {
			s.log.Debug("UDP registration renewed", "addr", key, "user", claims.Username)
		} else {
			s.log.Info("UDP client registered", "addr", key, "user", claims.Username, "all", req.All, "clients", count)
		}
		s.reply(addr, models.Reply{Type: models.NotifyRegistered, Message: fmt.Sprintf("%s registered for chapter releases of %s", claims.Username, scope)})

	case models.NotifyUnregister:
		s.mu.Lock()
		_, ok := s.clients[key]
		delete(s.clients, key)
		s.mu.Unlock()
		if ok {
			s.log.Info("UDP client unregistered", "addr", key)
		}
		s.reply(addr, models.Reply{Type: models.NotifyUnregistered})

	case models.NotifyPing:
		s.mu.Lock()
		if c, ok := s.clients[key]; ok {
			c.lastSeen = time.Now()
		}
		s.mu.Unlock()
		s.reply(addr, models.Reply{Type: models.NotifyPong})

	case models.NotifyAck:
		s.mu.Lock()
		if d, ok := s.pending[req.ID]; ok && d.addr.String() == key {
			delete(s.pending, req.ID)
			if c, ok := s.clients[key]; ok {
				c.lastSeen = time.Now()
				c.failures = 0
			}
			s.log.Debug("notification acknowledged", "id", req.ID, "addr", key, "attempts", d.attempts)
		}
		s.mu.Unlock()

	case models.NotifyTest:
		s.mu.Lock()
		c, ok := s.clients[key]
		if ok {
			s.notifyLocked(c, models.Notification{
				Type: models.NotifyTestMessage, MangaID: "test",
				Message: "Test notification: the UDP notification system works!", Timestamp: time.Now().Unix(),
			})
		}
		s.mu.Unlock()
		if !ok {
			s.reply(addr, models.Reply{Type: models.NotifyError, Message: "register first"})
		}

	default:
		s.reply(addr, models.Reply{Type: models.NotifyError, Message: fmt.Sprintf("unknown message type %q", req.Type)})
	}
}

// onEvent notifies the followers of a released chapter, plus everyone who
// registered for all releases.
func (s *NotificationServer) onEvent(e *pb.Event) {
	ch := e.GetChapter()
	if e.GetType() != pb.EventType_EVENT_TYPE_CHAPTER_RELEASED || ch == nil {
		return
	}
	n := models.Notification{
		Type:       models.NotifyChapterRelease,
		MangaID:    ch.GetMangaId(),
		MangaTitle: ch.GetMangaTitle(),
		Chapter:    ch.GetChapter(),
		Message:    fmt.Sprintf("%s chapter %d is out!", ch.GetMangaTitle(), ch.GetChapter()),
		Timestamp:  e.GetAtUnix(),
	}
	s.mu.Lock()
	sent := 0
	for _, c := range s.clients {
		if c.all || slices.Contains(ch.GetUserIds(), c.userID) {
			s.notifyLocked(c, n)
			sent++
		}
	}
	total := len(s.clients)
	s.mu.Unlock()
	s.log.Info("chapter release broadcast", "manga_id", n.MangaID, "chapter", n.Chapter, "sent", sent, "registered", total)
}

// notifyLocked sends n to c and tracks it until acked. s.mu must be held.
func (s *NotificationServer) notifyLocked(c *subscriber, n models.Notification) {
	n.ID = fmt.Sprintf("n%d", s.nextID.Add(1))
	data, _ := json.Marshal(n)
	s.pending[n.ID] = &delivery{addr: c.addr, data: data, attempts: 1, lastSent: time.Now()}
	s.send(c.addr, data)
}

// maintain resends unacknowledged notifications and drops clients that went
// quiet or stopped acking.
func (s *NotificationServer) maintain(ctx context.Context) {
	ticker := time.NewTicker(max(s.RetryInterval/2, 10*time.Millisecond))
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.mu.Lock()
			for id, d := range s.pending {
				if now.Sub(d.lastSent) < s.RetryInterval {
					continue
				}
				key := d.addr.String()
				if d.attempts >= s.MaxAttempts {
					delete(s.pending, id)
					s.log.Warn("notification not acknowledged, giving up", "id", id, "addr", key, "attempts", d.attempts)
					if c, ok := s.clients[key]; ok {
						if c.failures++; c.failures >= 3 {
							delete(s.clients, key)
							s.log.Warn("UDP client unreachable, removed", "addr", key, "user", c.username)
						}
					}
					continue
				}
				d.attempts++
				d.lastSent = now
				s.log.Info("resending notification", "id", id, "addr", key, "attempt", d.attempts)
				s.send(d.addr, d.data)
			}
			for key, c := range s.clients {
				if now.Sub(c.lastSeen) > s.ClientTTL {
					delete(s.clients, key)
					s.log.Info("UDP registration expired", "addr", key, "user", c.username)
				}
			}
			s.mu.Unlock()
		}
	}
}

// Clients returns how many clients are registered.
func (s *NotificationServer) Clients() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.clients)
}

func (s *NotificationServer) reply(addr *net.UDPAddr, v any) {
	data, _ := json.Marshal(v)
	s.send(addr, data)
}

func (s *NotificationServer) send(addr *net.UDPAddr, data []byte) {
	if _, err := s.conn.WriteToUDP(data, addr); err != nil && !errors.Is(err, net.ErrClosed) {
		s.log.Warn("UDP send failed", "addr", addr.String(), "error", err)
	}
}
