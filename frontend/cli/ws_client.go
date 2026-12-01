package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	gws "github.com/gorilla/websocket"

	"mangahub/pkg/models"
)

// chatConn is a joined chat connection. Writes are serialized because the
// reader goroutine and the input loop both send.
type chatConn struct {
	conn *gws.Conn
	mu   sync.Mutex
}

func (c *chatConn) send(req models.ChatRequest) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return c.conn.WriteJSON(req)
}

func joinChat(cfg cliConfig, room string) (*chatConn, models.ChatJoinedReply, error) {
	var joined models.ChatJoinedReply
	conn, _, err := gws.DefaultDialer.Dial(wsURL(cfg), nil)
	if err != nil {
		return nil, joined, withHint(fmt.Errorf("cannot reach the chat server at %s", wsURL(cfg)),
			"Is the server running? Start it with: mangahub server start")
	}
	c := &chatConn{conn: conn}
	if err := c.send(models.ChatRequest{Type: models.ChatJoin, Token: cfg.Token, Room: room}); err != nil {
		conn.Close()
		return nil, joined, err
	}
	conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	_, data, err := conn.ReadMessage()
	conn.SetReadDeadline(time.Time{})
	if err != nil {
		conn.Close()
		return nil, joined, err
	}
	var env models.Envelope
	json.Unmarshal(data, &env)
	if env.Type != models.ChatJoined {
		conn.Close()
		var e models.Reply
		json.Unmarshal(data, &e)
		return nil, joined, errors.New(e.Message)
	}
	json.Unmarshal(data, &joined)
	return c, joined, nil
}
