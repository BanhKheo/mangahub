package e2e

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"

	"mangahub/pkg/models"
)

func (s *system) rawWS(t *testing.T) *gws.Conn {
	t.Helper()
	conn, _, err := gws.DefaultDialer.Dial(s.wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// expectNoChat fails if a chat message of type typ arrives within d.
func expectNoChat(t *testing.T, conn *gws.Conn, typ string, d time.Duration) {
	t.Helper()
	deadline := time.Now().Add(d)
	for {
		conn.SetReadDeadline(deadline)
		var msg models.ChatMessage
		if err := conn.ReadJSON(&msg); err != nil {
			return
		}
		if msg.Type == typ {
			t.Fatalf("unexpected chat %s: %+v", typ, msg)
		}
	}
}

func (s *system) joinChat(t *testing.T, token, room string) (*gws.Conn, models.ChatJoinedReply) {
	t.Helper()
	conn, _, err := gws.DefaultDialer.Dial(s.wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.WriteJSON(models.ChatRequest{Type: models.ChatJoin, Token: token, Room: room})
	var joined models.ChatJoinedReply
	readWS(t, conn, &joined)
	if joined.Type != models.ChatJoined {
		t.Fatalf("join %s: %+v", room, joined)
	}
	return conn, joined
}

func readWS(t *testing.T, conn *gws.Conn, v any) {
	t.Helper()
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if err := conn.ReadJSON(v); err != nil {
		t.Fatalf("websocket read: %v", err)
	}
}

// readUntil skips messages until one of type typ arrives.
func readUntil(t *testing.T, conn *gws.Conn, typ string) models.ChatMessage {
	t.Helper()
	for {
		var msg models.ChatMessage
		readWS(t, conn, &msg)
		if msg.Type == typ {
			return msg
		}
	}
}

func TestChat(t *testing.T) {
	s := start(t)
	alice := s.register(t, "alice")
	bob := s.register(t, "bob")

	a, _ := s.joinChat(t, alice, "general")
	b, joined := s.joinChat(t, bob, "")
	if joined.Room != "general" || len(joined.Users) != 2 {
		t.Fatalf("bob joined: %+v", joined)
	}
	for sys := readUntil(t, a, models.ChatSystem); !strings.Contains(sys.Message, "bob joined"); {
		sys = readUntil(t, a, models.ChatSystem) // alice's own join notice comes first
	}

	a.WriteJSON(models.ChatRequest{Type: models.ChatSend, Message: "Just finished the latest chapter!"})
	for _, conn := range []*gws.Conn{a, b} {
		msg := readUntil(t, conn, models.ChatSend)
		if msg.Username != "alice" || msg.Message != "Just finished the latest chapter!" || msg.Room != "general" {
			t.Fatalf("broadcast: %+v", msg)
		}
	}

	// Too long a message is refused.
	a.WriteJSON(models.ChatRequest{Type: models.ChatSend, Message: strings.Repeat("x", 501)})
	if e := readUntil(t, a, models.ChatError); !strings.Contains(e.Message, "too long") {
		t.Fatalf("long message: %+v", e)
	}

	// A late joiner gets the history.
	carolTok := s.register(t, "carol")
	_, carolJoined := s.joinChat(t, carolTok, "general")
	if len(carolJoined.History) == 0 {
		t.Fatal("no history for late joiner")
	}

	// Rooms are separate: alice moves to the one-piece room.
	a.WriteJSON(models.ChatRequest{Type: models.ChatSwitch, Room: "one-piece"})
	var moved models.ChatJoinedReply
	for moved.Type != models.ChatJoined {
		readWS(t, a, &moved)
	}
	if moved.Room != "one-piece" {
		t.Fatalf("switch: %+v", moved)
	}
	a.WriteJSON(models.ChatRequest{Type: models.ChatSwitch, Room: "no-such-manga"})
	if e := readUntil(t, a, models.ChatError); !strings.Contains(e.Message, "no manga") {
		t.Fatalf("bad room: %+v", e)
	}

	// A chapter release is announced in the manga's room and in general.
	admin := s.adminToken(t)
	s.call(t, "POST", "/manga/one-piece/release", admin, nil, nil)
	for _, conn := range []*gws.Conn{a, b} {
		for {
			msg := readUntil(t, conn, models.ChatSystem)
			if strings.Contains(msg.Message, "One Piece chapter 1101") {
				break
			}
		}
	}

	// Private messages reach only the recipient.
	b.WriteJSON(models.ChatRequest{Type: models.ChatPM, To: "alice", Message: "psst"})
	if pm := readUntil(t, a, models.ChatPM); pm.Username != "bob" || pm.Message != "psst" {
		t.Fatalf("pm: %+v", pm)
	}

	// A bad token is refused.
	conn, _, err := gws.DefaultDialer.Dial(s.wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.WriteJSON(models.ChatRequest{Type: models.ChatJoin, Token: "forged"})
	var e models.Reply
	readWS(t, conn, &e)
	if e.Type != models.ChatError {
		t.Fatalf("forged token: %+v", e)
	}
}

func TestAcceptanceChat(t *testing.T) {
	s := startWith(t, catalog)
	alice := s.register(t, "alice")
	bob := s.register(t, "bob")

	t.Run("TC-WS-01 a plain GET is not upgraded (400)", func(t *testing.T) {
		code, _, _ := s.raw(t, "GET", "/ws/chat", nil, "")
		if code != http.StatusBadRequest {
			t.Fatalf("got %d", code)
		}
	})
	t.Run("TC-WS-02 a first frame that is not join is refused", func(t *testing.T) {
		conn := s.rawWS(t)
		conn.WriteJSON(models.ChatRequest{Type: models.ChatSend, Message: "hi"})
		var r models.Reply
		readWS(t, conn, &r)
		if r.Type != models.ChatError || !strings.Contains(r.Message, "join") {
			t.Fatalf("got %+v", r)
		}
		if err := conn.ReadJSON(&r); err == nil {
			t.Fatal("connection should be closed")
		}
	})
	t.Run("TC-WS-03 join with a bad token is refused", func(t *testing.T) {
		conn := s.rawWS(t)
		conn.WriteJSON(models.ChatRequest{Type: models.ChatJoin, Token: "garbage"})
		var r models.Reply
		readWS(t, conn, &r)
		if r.Type != models.ChatError || !strings.Contains(r.Message, "authentication failed") {
			t.Fatalf("got %+v", r)
		}
	})
	t.Run("TC-WS-04 join an unknown room is refused", func(t *testing.T) {
		conn := s.rawWS(t)
		conn.WriteJSON(models.ChatRequest{Type: models.ChatJoin, Token: alice, Room: "no-such-manga"})
		var r models.Reply
		readWS(t, conn, &r)
		if r.Type != models.ChatError || !strings.Contains(r.Message, "no manga") {
			t.Fatalf("got %+v", r)
		}
	})
	t.Run("TC-WS-05 default room is general; manga rooms are case-insensitive", func(t *testing.T) {
		_, j := s.joinChat(t, alice, "")
		if j.Room != "general" || len(j.Users) != 1 || j.Users[0].Username != "alice" {
			t.Errorf("default: %+v", j)
		}
		_, j = s.joinChat(t, alice, "  One-Piece ")
		if j.Room != "one-piece" {
			t.Errorf("manga room: %+v", j)
		}
	})
	t.Run("TC-WS-06 everyone in the room receives a message, sender included", func(t *testing.T) {
		a, _ := s.joinChat(t, alice, "berserk")
		b, _ := s.joinChat(t, bob, "berserk")
		a.WriteJSON(models.ChatRequest{Type: models.ChatSend, Message: "  Guts!  "})
		for _, conn := range []*gws.Conn{a, b} {
			msg := readUntil(t, conn, models.ChatSend)
			if msg.Message != "Guts!" || msg.Username != "alice" || msg.Room != "berserk" || msg.Timestamp == 0 || msg.UserID == 0 {
				t.Fatalf("broadcast %+v", msg)
			}
		}
	})
	t.Run("TC-WS-07 rooms are isolated", func(t *testing.T) {
		a, _ := s.joinChat(t, alice, "nana")
		g, _ := s.joinChat(t, bob, "general")
		a.WriteJSON(models.ChatRequest{Type: models.ChatSend, Message: "only in nana"})
		readUntil(t, a, models.ChatSend)
		expectNoChat(t, g, models.ChatSend, 400*time.Millisecond)
	})
	t.Run("TC-WS-08 joins and leaves are announced", func(t *testing.T) {
		a, _ := s.joinChat(t, alice, "frieren")
		b, _ := s.joinChat(t, bob, "frieren")
		for msg := readUntil(t, a, models.ChatSystem); !strings.Contains(msg.Message, "bob joined"); {
			msg = readUntil(t, a, models.ChatSystem)
		}
		b.Close()
		for msg := readUntil(t, a, models.ChatSystem); !strings.Contains(msg.Message, "bob left"); {
			msg = readUntil(t, a, models.ChatSystem)
		}
	})
	t.Run("TC-WS-09 switch moves to another room", func(t *testing.T) {
		a, _ := s.joinChat(t, alice, "general")
		a.WriteJSON(models.ChatRequest{Type: models.ChatSwitch, Room: "death-note"})
		var j models.ChatJoinedReply
		for j.Type != models.ChatJoined {
			readWS(t, a, &j)
		}
		if j.Room != "death-note" {
			t.Fatalf("switch: %+v", j)
		}
		a.WriteJSON(models.ChatRequest{Type: models.ChatSwitch, Room: "nope"})
		if e := readUntil(t, a, models.ChatError); !strings.Contains(e.Message, "no manga") {
			t.Fatalf("bad switch: %+v", e)
		}
	})
	t.Run("TC-WS-10 users lists everyone online in every room", func(t *testing.T) {
		carol := s.register(t, "carol")
		c, _ := s.joinChat(t, carol, "dead-tube")
		s.joinChat(t, bob, "general")
		c.WriteJSON(models.ChatRequest{Type: models.ChatUsers})
		var u models.ChatUsersReply
		for u.Type != models.ChatUsers {
			readWS(t, c, &u)
		}
		if !slices.Contains(u.Users, models.ChatUser{Username: "carol", Room: "dead-tube"}) ||
			!slices.Contains(u.Users, models.ChatUser{Username: "bob", Room: "general"}) {
			t.Fatalf("users %+v", u.Users)
		}
	})
	t.Run("TC-WS-11 private messages reach only the recipient and the sender", func(t *testing.T) {
		a, _ := s.joinChat(t, alice, "general")
		b, _ := s.joinChat(t, bob, "one-piece")
		carol, _ := s.joinChat(t, s.register(t, "pmwatch"), "general")
		a.WriteJSON(models.ChatRequest{Type: models.ChatPM, To: "BOB", Message: "secret"})
		if pm := readUntil(t, b, models.ChatPM); pm.Username != "alice" || pm.Message != "secret" {
			t.Fatalf("recipient: %+v", pm)
		}
		if pm := readUntil(t, a, models.ChatPM); pm.To != "BOB" {
			t.Fatalf("sender copy: %+v", pm)
		}
		expectNoChat(t, carol, models.ChatPM, 400*time.Millisecond)
	})
	t.Run("TC-WS-12 pm errors: offline user, missing recipient", func(t *testing.T) {
		a, _ := s.joinChat(t, alice, "general")
		a.WriteJSON(models.ChatRequest{Type: models.ChatPM, To: "ghost", Message: "hello?"})
		if e := readUntil(t, a, models.ChatError); !strings.Contains(e.Message, "not online") {
			t.Errorf("offline: %+v", e)
		}
		a.WriteJSON(models.ChatRequest{Type: models.ChatPM, Message: "hello?"})
		if e := readUntil(t, a, models.ChatError); !strings.Contains(e.Message, "recipient") {
			t.Errorf("no recipient: %+v", e)
		}
	})
	t.Run("TC-WS-13 message length: 500 characters ok, 501 refused, empty ignored", func(t *testing.T) {
		a, _ := s.joinChat(t, alice, "general")
		a.WriteJSON(models.ChatRequest{Type: models.ChatSend, Message: "   "})
		long := strings.Repeat("é", 500) // 500 characters, 1000 bytes
		a.WriteJSON(models.ChatRequest{Type: models.ChatSend, Message: long})
		if msg := readUntil(t, a, models.ChatSend); msg.Message != long {
			t.Errorf("500 characters: got %d characters (the empty message must be ignored)", len([]rune(msg.Message)))
		}
		a.WriteJSON(models.ChatRequest{Type: models.ChatSend, Message: strings.Repeat("x", 501)})
		if e := readUntil(t, a, models.ChatError); !strings.Contains(e.Message, "too long") {
			t.Errorf("501 characters: %+v", e)
		}
	})
	t.Run("TC-WS-14 unknown message types get an error", func(t *testing.T) {
		a, _ := s.joinChat(t, alice, "general")
		a.WriteJSON(models.ChatRequest{Type: "dance"})
		if e := readUntil(t, a, models.ChatError); !strings.Contains(e.Message, "unknown") {
			t.Fatalf("got %+v", e)
		}
	})
	t.Run("TC-WS-15 HTML is relayed as text, not interpreted by the server", func(t *testing.T) {
		a, _ := s.joinChat(t, alice, "general")
		xss := `<script>alert("x")</script>`
		a.WriteJSON(models.ChatRequest{Type: models.ChatSend, Message: xss})
		if msg := readUntil(t, a, models.ChatSend); msg.Message != xss {
			t.Fatalf("got %q", msg.Message)
		}
	})
	t.Run("TC-WS-16 history keeps the last 50 messages of a room", func(t *testing.T) {
		a, _ := s.joinChat(t, alice, "fruits-basket")
		for i := range 60 {
			text := fmt.Sprintf("msg %d", i)
			a.WriteJSON(models.ChatRequest{Type: models.ChatSend, Message: text})
			for readUntil(t, a, models.ChatSend).Message != text {
			}
		}
		a.WriteJSON(models.ChatRequest{Type: models.ChatHistory})
		var h models.ChatHistoryReply
		for h.Type != models.ChatHistory {
			readWS(t, a, &h)
		}
		if h.Room != "fruits-basket" || len(h.Messages) != 50 || h.Messages[49].Message != "msg 59" {
			t.Fatalf("history: room %s, %d messages", h.Room, len(h.Messages))
		}
		_, j := s.joinChat(t, bob, "fruits-basket")
		if len(j.History) != 50 {
			t.Errorf("late joiner got %d messages", len(j.History))
		}
	})
	t.Run("TC-WS-17 GET /chat/history over HTTP", func(t *testing.T) {
		var h struct {
			Room     string               `json:"room"`
			Messages []models.ChatMessage `json:"messages"`
			Error    string               `json:"error"`
		}
		if code := s.call(t, "GET", "/chat/history?room=Fruits-Basket", alice, nil, &h); code != http.StatusOK || h.Room != "fruits-basket" || len(h.Messages) != 50 {
			t.Fatalf("history: %d room %s %d messages", code, h.Room, len(h.Messages))
		}
		code := s.call(t, "GET", "/chat/history", "", nil, &h)
		expectStatus(t, "no token", code, http.StatusUnauthorized, h.Error)
	})
	t.Run("TC-WS-18 a chapter release is announced in the manga room and in general", func(t *testing.T) {
		op, _ := s.joinChat(t, alice, "one-piece")
		gen, _ := s.joinChat(t, bob, "general")
		s.call(t, "POST", "/manga/one-piece/release", s.adminToken(t), nil, nil)
		for _, conn := range []*gws.Conn{op, gen} {
			for msg := readUntil(t, conn, models.ChatSystem); !strings.Contains(msg.Message, "One Piece chapter 1101"); {
				msg = readUntil(t, conn, models.ChatSystem)
			}
		}
	})
}
