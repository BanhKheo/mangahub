package client

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	gws "github.com/gorilla/websocket"

	"mangahub/pkg/models"
)

// Chat is the WebSocket discussion connection. Every message is a JSON
// object with a room; the server keeps the room membership and only
// delivers a message to the clients in its room.
type Chat struct {
	conn    *gws.Conn
	writeMu sync.Mutex
	once    sync.Once
}

// WSURL turns the backend's http(s) URL into its /ws URL.
func WSURL(httpBase string) string {
	u := strings.TrimRight(httpBase, "/")
	u = strings.Replace(u, "https://", "wss://", 1)
	u = strings.Replace(u, "http://", "ws://", 1)
	return u + "/ws"
}

// DialChat upgrades to WebSocket and joins room with the user's token.
func DialChat(wsURL, token, room string) (*Chat, error) {
	d := gws.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, _, err := d.Dial(wsURL, nil)
	if err != nil {
		return nil, fmt.Errorf("WebSocket %s: %w", wsURL, err)
	}
	c := &Chat{conn: conn}
	if err := c.write(models.ChatRequest{Type: models.ChatJoin, Token: token, Room: room}); err != nil {
		conn.Close()
		return nil, err
	}
	return c, nil
}

func (c *Chat) write(v any) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return c.conn.WriteJSON(v)
}

func (c *Chat) Send(text string) error {
	return c.write(models.ChatRequest{Type: models.ChatSend, Message: text})
}

// Switch moves to another room on the same connection.
func (c *Chat) Switch(room string) error {
	return c.write(models.ChatRequest{Type: models.ChatSwitch, Room: room})
}

// ChatEvents are Run's callbacks; each may be nil.
type ChatEvents struct {
	Joined  func(models.ChatJoinedReply)
	Message func(models.ChatMessage)
	Error   func(string)
	Closed  func(error)
}

// Run reads until the connection ends.
func (c *Chat) Run(ev ChatEvents) {
	var err error
	for {
		var raw json.RawMessage
		if err = c.conn.ReadJSON(&raw); err != nil {
			break
		}
		var env models.Envelope
		json.Unmarshal(raw, &env)
		switch env.Type {
		case models.ChatJoined:
			var j models.ChatJoinedReply
			if json.Unmarshal(raw, &j) == nil && ev.Joined != nil {
				ev.Joined(j)
			}
		case models.ChatSend, models.ChatSystem, models.ChatPM:
			var m models.ChatMessage
			if json.Unmarshal(raw, &m) == nil && ev.Message != nil {
				ev.Message(m)
			}
		case models.ChatError:
			var r models.Reply
			if json.Unmarshal(raw, &r) == nil && ev.Error != nil {
				ev.Error(r.Message)
			}
		}
	}
	c.Close()
	if ev.Closed != nil {
		ev.Closed(err)
	}
}

func (c *Chat) Close() {
	c.once.Do(func() {
		c.writeMu.Lock()
		c.conn.WriteControl(gws.CloseMessage, gws.FormatCloseMessage(gws.CloseNormalClosure, "bye"), time.Now().Add(time.Second))
		c.writeMu.Unlock()
		c.conn.Close()
	})
}
