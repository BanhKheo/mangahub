package udp

import (
	"encoding/json"
	"fmt"
	"net"
	"time"

	"mangahub/pkg/models"
)

type subscriber struct {
	addr     *net.UDPAddr
	userID   int64
	username string
	all      bool // every release, not only the manga in the user's library
	lastSeen time.Time
	failures int // notifications that were never acked in a row
}

func (s *NotificationServer) handle(addr *net.UDPAddr, data []byte) {
	var req models.NotifyRequest
	if err := json.Unmarshal(data, &req); err != nil {
		s.reply(addr, models.Reply{Type: models.NotifyError, Message: "invalid JSON"})
		return
	}
	key := addr.String()
	switch req.Type {
	case models.NotifySubscribe, models.NotifyRegister:
		claims, err := s.tokens.Verify(req.Token)
		if err != nil || claims.UserID <= 0 {
			s.reply(addr, models.Reply{Type: models.NotifyError, Message: "subscription failed: invalid or expired token"})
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
		s.reply(addr, models.Reply{Type: models.NotifyRegistered, Message: fmt.Sprintf("%s subscribed to chapter releases of %s", claims.Username, scope)})

	case models.NotifyUnsubscribe, models.NotifyUnregister:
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
			s.reply(addr, models.Reply{Type: models.NotifyError, Message: "subscribe first"})
		}

	default:
		s.reply(addr, models.Reply{Type: models.NotifyError, Message: fmt.Sprintf("unknown message type %q", req.Type)})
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
