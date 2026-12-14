package websocket

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	gws "github.com/gorilla/websocket"

	"mangahub/backend/auth"
	"mangahub/pkg/models"
)

// Notifier pushes per-user notices, such as chapter releases, to the web
// UI's notification sockets (GET /ws/notify). Unlike chat there are no rooms
// and nothing is announced when someone connects; a user may have several
// tabs open, so each user id maps to a set of connections.
type Notifier struct {
	Tokens *auth.TokenManager
	Log    *slog.Logger

	mu    sync.Mutex
	conns map[int64]map[*notifyConn]struct{}
}

type notifyConn struct {
	userID int64
	conn   *gws.Conn
	out    chan []byte
	once   sync.Once
}

func (c *notifyConn) close() { c.once.Do(func() { close(c.out) }) }

func NewNotifier(tokens *auth.TokenManager, log *slog.Logger) *Notifier {
	return &Notifier{Tokens: tokens, Log: log, conns: map[int64]map[*notifyConn]struct{}{}}
}

// ServeHTTP upgrades the connection and waits for
// {"type":"auth","token":"<jwt>"}; then it answers {"type":"ready"} and keeps
// the connection open for notices.
func (n *Notifier) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		n.Log.Warn("notify upgrade failed", "error", err)
		return
	}
	conn.SetReadLimit(maxFrame)
	conn.SetReadDeadline(time.Now().Add(joinTimeout))

	var req models.WebNotifyRequest
	if err := conn.ReadJSON(&req); err != nil || req.Type != models.WebNotifyAuth {
		reject(conn, `first message must be {"type":"auth","token":"..."}`)
		return
	}
	claims, err := n.Tokens.Verify(req.Token)
	if err != nil || claims.UserID <= 0 {
		reject(conn, "authentication failed: invalid or expired token")
		return
	}

	c := &notifyConn{userID: claims.UserID, conn: conn, out: make(chan []byte, sendBuffer)}
	ready, _ := json.Marshal(models.Reply{Type: models.WebNotifyReady})
	c.out <- ready // before add: once added, Run may close out at shutdown
	n.add(c)
	go n.writePump(c)

	// The client sends nothing more; reading only notices the close and
	// handles pongs.
	conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
	}
	n.remove(c)
	conn.Close()
}

// Notify sends v as JSON to every open connection of the given users and
// returns how many connections it reached.
func (n *Notifier) Notify(userIDs []int64, v any) int {
	data, err := json.Marshal(v)
	if err != nil {
		return 0
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	sent := 0
	for _, id := range userIDs {
		for c := range n.conns[id] {
			select {
			case c.out <- data:
				sent++
			default: // a client this far behind is dropped
				n.dropLocked(c)
			}
		}
	}
	return sent
}

// Run closes every connection when ctx is cancelled.
func (n *Notifier) Run(ctx context.Context) {
	<-ctx.Done()
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, set := range n.conns {
		for c := range set {
			n.dropLocked(c)
		}
	}
}

func (n *Notifier) add(c *notifyConn) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.conns[c.userID] == nil {
		n.conns[c.userID] = map[*notifyConn]struct{}{}
	}
	n.conns[c.userID][c] = struct{}{}
}

func (n *Notifier) remove(c *notifyConn) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.dropLocked(c)
}

func (n *Notifier) dropLocked(c *notifyConn) {
	if set := n.conns[c.userID]; set != nil {
		delete(set, c)
		if len(set) == 0 {
			delete(n.conns, c.userID)
		}
	}
	c.close()
}

func (n *Notifier) writePump(c *notifyConn) {
	ticker := time.NewTicker(pingInterval)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()
	for {
		select {
		case data, ok := <-c.out:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(gws.CloseMessage, gws.FormatCloseMessage(gws.CloseNormalClosure, "bye"))
				return
			}
			if err := c.conn.WriteMessage(gws.TextMessage, data); err != nil {
				return
			}
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(gws.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
