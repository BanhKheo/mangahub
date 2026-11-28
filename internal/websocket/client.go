package websocket

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	gws "github.com/gorilla/websocket"

	"mangahub/internal/auth"
	"mangahub/pkg/models"
)

const (
	joinTimeout  = 10 * time.Second
	pongWait     = 60 * time.Second
	pingInterval = 25 * time.Second
	writeWait    = 5 * time.Second
	maxFrame     = 4096
	sendBuffer   = 64
)

// Client is one chat connection.
type Client struct {
	UserID   int64
	Username string

	room   string // owned by the hub goroutine
	hub    *ChatHub
	conn   *gws.Conn
	mu     sync.Mutex
	out    chan []byte
	closed bool
}

// send queues data; false means the buffer is full.
func (c *Client) send(data []byte) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return true
	}
	select {
	case c.out <- data:
		return true
	default:
		return false
	}
}

func (c *Client) sendJSON(v any) {
	data, _ := json.Marshal(v)
	c.send(data)
}

// closeSend makes the writer send a close frame and stop.
func (c *Client) closeSend() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.closed = true
		close(c.out)
	}
}

// Handler upgrades HTTP requests to chat connections (GET /ws/chat).
type Handler struct {
	Hub    *ChatHub
	Tokens *auth.TokenManager
	// CheckRoom validates a room name other than "general", e.g. that a
	// manga with that id exists. nil accepts any room.
	CheckRoom func(ctx context.Context, room string) error
	Log       *slog.Logger
}

var upgrader = gws.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// Tokens travel inside the join message, not in cookies, so a page from
	// another origin cannot act as the user: any origin may connect.
	CheckOrigin: func(*http.Request) bool { return true },
}

// ServeHTTP upgrades the connection and waits for the join message:
// {"type":"join","token":"<jwt>","room":"general"}.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.Log.Warn("websocket upgrade failed", "error", err)
		return
	}
	conn.SetReadLimit(maxFrame)
	conn.SetReadDeadline(time.Now().Add(joinTimeout))

	var join models.ChatRequest
	if err := conn.ReadJSON(&join); err != nil || join.Type != models.ChatJoin {
		reject(conn, `first message must be {"type":"join","token":"...","room":"general"}`)
		return
	}
	claims, err := h.Tokens.Verify(join.Token)
	if err != nil || claims.UserID <= 0 {
		reject(conn, "authentication failed: invalid or expired token")
		return
	}
	room, err := h.room(r.Context(), join.Room)
	if err != nil {
		reject(conn, err.Error())
		return
	}

	c := &Client{UserID: claims.UserID, Username: claims.Username, room: room, hub: h.Hub, conn: conn, out: make(chan []byte, sendBuffer)}
	select {
	case h.Hub.Register <- c:
	case <-h.Hub.done:
		reject(conn, "chat server is shutting down")
		return
	}
	go c.writePump(h.Log)
	c.readPump(h)
}

// room normalizes and checks a room name.
func (h *Handler) room(ctx context.Context, name string) (string, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" || name == models.GeneralRoom {
		return models.GeneralRoom, nil
	}
	if h.CheckRoom != nil {
		if err := h.CheckRoom(ctx, name); err != nil {
			return "", err
		}
	}
	return name, nil
}

func reject(conn *gws.Conn, msg string) {
	conn.SetWriteDeadline(time.Now().Add(writeWait))
	conn.WriteJSON(models.Reply{Type: models.ChatError, Message: msg})
	conn.WriteMessage(gws.CloseMessage, gws.FormatCloseMessage(gws.ClosePolicyViolation, msg))
	conn.Close()
}

// readPump turns incoming frames into hub requests until the connection ends.
func (c *Client) readPump(h *Handler) {
	defer func() {
		select {
		case c.hub.Unregister <- c:
		case <-c.hub.done:
		}
		c.conn.Close()
	}()
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	for {
		var req models.ChatRequest
		if err := c.conn.ReadJSON(&req); err != nil {
			if gws.IsUnexpectedCloseError(err, gws.CloseGoingAway, gws.CloseNormalClosure, gws.CloseNoStatusReceived) {
				h.Log.Info("chat connection closed", "user", c.Username, "error", err)
			}
			return
		}
		c.conn.SetReadDeadline(time.Now().Add(pongWait))

		switch req.Type {
		case models.ChatSend, models.ChatPM:
			req.Message = strings.TrimSpace(req.Message)
			if req.Message == "" {
				continue
			}
			if utf8.RuneCountInString(req.Message) > models.MaxChatMessage {
				c.sendJSON(models.Reply{Type: models.ChatError, Message: "message too long (max 500 characters)"})
				continue
			}
			if req.Type == models.ChatPM && req.To == "" {
				c.sendJSON(models.Reply{Type: models.ChatError, Message: "pm needs a recipient"})
				continue
			}
		case models.ChatSwitch:
			room, err := h.room(context.Background(), req.Room)
			if err != nil {
				c.sendJSON(models.Reply{Type: models.ChatError, Message: err.Error()})
				continue
			}
			req.Room = room
		case models.ChatHistory:
			if req.Room != "" {
				room, err := h.room(context.Background(), req.Room)
				if err != nil {
					c.sendJSON(models.Reply{Type: models.ChatError, Message: err.Error()})
					continue
				}
				req.Room = room
			}
		case models.ChatUsers:
		default:
			c.sendJSON(models.Reply{Type: models.ChatError, Message: "unknown message type " + req.Type})
			continue
		}
		select {
		case c.hub.requests <- request{from: c, req: req}:
		case <-c.hub.done:
			return
		}
	}
}

// writePump writes queued messages and pings the client to detect dead connections.
func (c *Client) writePump(log *slog.Logger) {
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
				log.Debug("chat write failed", "user", c.Username, "error", err)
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
