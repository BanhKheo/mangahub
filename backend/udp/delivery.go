package udp

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"slices"
	"time"

	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/models"
)

type delivery struct {
	addr     *net.UDPAddr
	data     []byte
	attempts int
	lastSent time.Time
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
