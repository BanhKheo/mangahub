package websocket

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	gws "github.com/gorilla/websocket"

	"mangahub/backend/auth"
	"mangahub/pkg/models"
)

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
