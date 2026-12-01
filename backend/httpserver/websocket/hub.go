// Package websocket implements the real-time chat. One hub goroutine owns
// the rooms; each connection has a reader and a writer goroutine that talk to
// the hub through channels.
package websocket

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"mangahub/pkg/models"
)

const historySize = 50 // messages kept per room

// ChatHub is the chat server state. Only Run touches the maps.
type ChatHub struct {
	Register   chan *Client            // a client finished joining
	Unregister chan *Client            // a client's connection closed
	Broadcast  chan models.ChatMessage // delivered to everyone in msg.Room

	requests chan request // switch, users, history and pm from clients
	queries  chan func()  // read-only questions from other goroutines
	done     chan struct{}

	rooms   map[string]map[*Client]struct{}
	history map[string][]models.ChatMessage
	log     *slog.Logger
}

type request struct {
	from *Client
	req  models.ChatRequest
}

func NewHub(log *slog.Logger) *ChatHub {
	return &ChatHub{
		Register:   make(chan *Client),
		Unregister: make(chan *Client),
		Broadcast:  make(chan models.ChatMessage, 64),
		requests:   make(chan request, 64),
		queries:    make(chan func()),
		done:       make(chan struct{}),
		rooms:      map[string]map[*Client]struct{}{},
		history:    map[string][]models.ChatMessage{},
		log:        log,
	}
}

// Run processes hub events until ctx is cancelled, then closes every connection.
func (h *ChatHub) Run(ctx context.Context) {
	defer close(h.done)
	for {
		select {
		case <-ctx.Done():
			for _, room := range h.rooms {
				for c := range room {
					c.closeSend()
				}
			}
			return
		case c := <-h.Register:
			h.join(c, c.room)
			h.log.Info("chat user joined", "user", c.Username, "room", c.room, "online", h.online())
		case c := <-h.Unregister:
			if _, ok := h.rooms[c.room][c]; ok {
				h.leave(c)
				c.closeSend()
				h.log.Info("chat user left", "user", c.Username, "room", c.room, "online", h.online())
			}
		case msg := <-h.Broadcast:
			h.deliver(msg)
		case r := <-h.requests:
			h.handle(r.from, r.req)
		case q := <-h.queries:
			q()
		}
	}
}

// handle runs a client request inside the hub goroutine.
func (h *ChatHub) handle(c *Client, req models.ChatRequest) {
	if _, ok := h.rooms[c.room][c]; !ok {
		return // already gone
	}
	switch req.Type {
	case models.ChatSend:
		h.deliver(models.ChatMessage{
			Type: models.ChatSend, Room: c.room, UserID: c.UserID, Username: c.Username,
			Message: req.Message, Timestamp: time.Now().Unix(),
		})
	case models.ChatSwitch:
		h.leave(c)
		h.join(c, req.Room)
	case models.ChatUsers:
		c.sendJSON(models.ChatUsersReply{Type: models.ChatUsers, Users: h.users("")})
	case models.ChatHistory:
		room := req.Room
		if room == "" {
			room = c.room
		}
		c.sendJSON(models.ChatHistoryReply{Type: models.ChatHistory, Room: room, Messages: h.recent(room)})
	case models.ChatPM:
		h.privateMessage(c, req)
	}
}

func (h *ChatHub) join(c *Client, room string) {
	c.room = room
	if h.rooms[room] == nil {
		h.rooms[room] = map[*Client]struct{}{}
	}
	h.rooms[room][c] = struct{}{}
	c.sendJSON(models.ChatJoinedReply{Type: models.ChatJoined, Room: room, Users: h.users(room), History: h.recent(room)})
	h.system(room, c.Username+" joined the chat")
}

func (h *ChatHub) leave(c *Client) {
	delete(h.rooms[c.room], c)
	if len(h.rooms[c.room]) == 0 {
		delete(h.rooms, c.room)
	}
	h.system(c.room, c.Username+" left the chat")
}

func (h *ChatHub) system(room, text string) {
	h.deliver(models.ChatMessage{Type: models.ChatSystem, Room: room, Message: text, Timestamp: time.Now().Unix()})
}

// deliver stores msg in the room history and sends it to the room.
func (h *ChatHub) deliver(msg models.ChatMessage) {
	if msg.Timestamp == 0 {
		msg.Timestamp = time.Now().Unix()
	}
	hist := append(h.history[msg.Room], msg)
	if len(hist) > historySize {
		hist = hist[len(hist)-historySize:]
	}
	h.history[msg.Room] = hist

	data, _ := json.Marshal(msg)
	for c := range h.rooms[msg.Room] {
		if !c.send(data) {
			h.drop(c)
		}
	}
}

func (h *ChatHub) privateMessage(from *Client, req models.ChatRequest) {
	msg := models.ChatMessage{
		Type: models.ChatPM, UserID: from.UserID, Username: from.Username, To: req.To,
		Message: req.Message, Timestamp: time.Now().Unix(),
	}
	data, _ := json.Marshal(msg)
	found := false
	for _, room := range h.rooms {
		for c := range room {
			if strings.EqualFold(c.Username, req.To) {
				found = true
				if !c.send(data) {
					h.drop(c)
				}
			}
		}
	}
	if !found {
		from.sendJSON(models.Reply{Type: models.ChatError, Message: fmt.Sprintf("%s is not online", req.To)})
		return
	}
	if !strings.EqualFold(from.Username, req.To) {
		from.send(data)
	}
}

// drop disconnects a client whose send buffer is full.
func (h *ChatHub) drop(c *Client) {
	h.log.Warn("chat client too slow, disconnecting", "user", c.Username)
	delete(h.rooms[c.room], c)
	c.closeSend()
}

// users lists who is online, in one room or everywhere when room is "".
func (h *ChatHub) users(room string) []models.ChatUser {
	list := []models.ChatUser{}
	for name, members := range h.rooms {
		if room != "" && name != room {
			continue
		}
		for c := range members {
			list = append(list, models.ChatUser{Username: c.Username, Room: name})
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Room != list[j].Room {
			return list[i].Room < list[j].Room
		}
		return list[i].Username < list[j].Username
	})
	return list
}

func (h *ChatHub) recent(room string) []models.ChatMessage {
	return append([]models.ChatMessage{}, h.history[room]...)
}

func (h *ChatHub) online() int {
	n := 0
	for _, members := range h.rooms {
		n += len(members)
	}
	return n
}

// ask runs q in the hub goroutine; it returns false if the hub has stopped.
func (h *ChatHub) ask(q func()) bool {
	done := make(chan struct{})
	select {
	case h.queries <- func() { q(); close(done) }:
		<-done
		return true
	case <-h.done:
		return false
	}
}

// History returns the recent messages of a room.
func (h *ChatHub) History(room string) []models.ChatMessage {
	var msgs []models.ChatMessage
	if !h.ask(func() { msgs = h.recent(room) }) {
		return []models.ChatMessage{}
	}
	return msgs
}

// Online returns how many users are connected.
func (h *ChatHub) Online() int {
	var n int
	h.ask(func() { n = h.online() })
	return n
}

// Announce posts a system message to a room, e.g. a chapter release.
func (h *ChatHub) Announce(room, text string) {
	msg := models.ChatMessage{Type: models.ChatSystem, Room: room, Message: text, Timestamp: time.Now().Unix()}
	select {
	case h.Broadcast <- msg:
	case <-h.done:
	}
}
