package client

import (
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"

	"mangahub/pkg/models"
)

// Notifier is the UDP client for chapter releases. It uses one socket; the
// server records that socket's address when it gets the subscribe datagram
// and sends new_chapter datagrams back to it. UDP is best-effort: the
// client acknowledges each notification so the server can resend a lost one
// a few times, and it repeats the subscription every 30 seconds so a server
// restart (which forgets the addresses) is healed.
type Notifier struct {
	conn *net.UDPConn

	mu         sync.Mutex
	token      string
	subscribed bool
	once       sync.Once
	done       chan struct{}
}

func DialNotify(addr string) (*Notifier, error) {
	raddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, err
	}
	conn, err := net.DialUDP("udp", nil, raddr)
	if err != nil {
		return nil, fmt.Errorf("UDP %s: %w", addr, err)
	}
	return &Notifier{conn: conn, done: make(chan struct{})}, nil
}

func (n *Notifier) send(v any) {
	data, _ := json.Marshal(v)
	n.conn.Write(data) // best-effort: a lost datagram is repeated by the keepalive
}

// Subscribe asks for every chapter release.
func (n *Notifier) Subscribe(token string) {
	n.mu.Lock()
	n.token, n.subscribed = token, true
	n.mu.Unlock()
	n.send(models.NotifyRequest{Type: models.NotifySubscribe, Token: token, All: true})
}

func (n *Notifier) Unsubscribe() {
	n.mu.Lock()
	n.subscribed = false
	n.mu.Unlock()
	n.send(models.NotifyRequest{Type: models.NotifyUnsubscribe})
}

// Subscribed reports whether the user asked to be subscribed.
func (n *Notifier) Subscribed() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.subscribed
}

// Run reads datagrams until Close. onNotify gets each new_chapter (already
// acknowledged); onReply gets the server's subscribed / unsubscribed / error
// answers.
func (n *Notifier) Run(onNotify func(models.Notification), onReply func(models.Reply)) {
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-n.done:
				return
			case <-t.C:
				n.mu.Lock()
				sub, tok := n.subscribed, n.token
				n.mu.Unlock()
				if sub {
					n.send(models.NotifyRequest{Type: models.NotifySubscribe, Token: tok, All: true})
				}
			}
		}
	}()
	seen := map[string]bool{} // a resent notification is acknowledged but shown once
	buf := make([]byte, 4096)
	for {
		k, err := n.conn.Read(buf)
		if err != nil {
			select {
			case <-n.done:
				return
			default:
			}
			// On Windows a datagram sent while the server was down comes
			// back as a read error ("port unreachable"); it is not fatal.
			time.Sleep(200 * time.Millisecond)
			continue
		}
		var env models.Envelope
		if json.Unmarshal(buf[:k], &env) != nil {
			continue
		}
		switch env.Type {
		case models.NotifyChapterRelease, models.NotifyTestMessage:
			var msg models.Notification
			if json.Unmarshal(buf[:k], &msg) != nil {
				continue
			}
			n.send(models.NotifyRequest{Type: models.NotifyAck, ID: msg.ID})
			key := fmt.Sprintf("%s/%d/%d", msg.MangaID, msg.Chapter, msg.Timestamp)
			if seen[key] {
				continue
			}
			seen[key] = true
			onNotify(msg)
		default:
			var r models.Reply
			if json.Unmarshal(buf[:k], &r) == nil && r.Type != models.NotifyPong {
				onReply(r)
			}
		}
	}
}

// Close unsubscribes and closes the socket.
func (n *Notifier) Close() {
	n.once.Do(func() {
		if n.Subscribed() {
			n.Unsubscribe()
		}
		close(n.done)
		n.conn.Close()
	})
}
