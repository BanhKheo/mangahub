package e2e

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"mangahub/backend/auth"
	"mangahub/pkg/models"
)

func (s *system) rawUDP(t *testing.T) *udpClient {
	t.Helper()
	addr, _ := net.ResolveUDPAddr("udp", s.udpAddr)
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return &udpClient{conn: conn}
}

type udpClient struct {
	conn *net.UDPConn
}

func (s *system) dialUDP(t *testing.T, token string, all bool) *udpClient {
	t.Helper()
	addr, _ := net.ResolveUDPAddr("udp", s.udpAddr)
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	c := &udpClient{conn: conn}
	c.send(t, models.NotifyRequest{Type: models.NotifySubscribe, Token: token, All: all})
	var r models.Reply
	c.read(t, &r, 3*time.Second)
	if r.Type != models.NotifyRegistered {
		t.Fatalf("register: %+v", r)
	}
	return c
}

func (c *udpClient) send(t *testing.T, v any) {
	t.Helper()
	data, _ := json.Marshal(v)
	if _, err := c.conn.Write(data); err != nil {
		t.Fatal(err)
	}
}

func (c *udpClient) read(t *testing.T, v any, wait time.Duration) bool {
	t.Helper()
	buf := make([]byte, 2048)
	c.conn.SetReadDeadline(time.Now().Add(wait))
	n, err := c.conn.Read(buf)
	if err != nil {
		return false
	}
	if err := json.Unmarshal(buf[:n], v); err != nil {
		t.Fatalf("UDP decode: %v", err)
	}
	return true
}

func TestChapterReleaseNotifications(t *testing.T) {
	s := start(t)
	admin := s.adminToken(t)
	alice := s.register(t, "alice")
	bob := s.register(t, "bob")
	carol := s.register(t, "carol")
	s.call(t, "POST", "/users/library", alice, map[string]any{"manga_id": "one-piece", "status": "reading"}, nil)

	follower := s.dialUDP(t, alice, false)
	stranger := s.dialUDP(t, bob, false) // one-piece is not in bob's library
	everything := s.dialUDP(t, carol, true)

	var m map[string]any
	if code := s.call(t, "POST", "/manga/one-piece/release", admin, nil, &m); code != http.StatusOK || m["total_chapters"] != float64(1101) {
		t.Fatalf("release: %d %v", code, m)
	}

	var n models.Notification
	if !follower.read(t, &n, 3*time.Second) || n.Type != models.NotifyChapterRelease || n.Chapter != 1101 || n.MangaID != "one-piece" || n.ID == "" {
		t.Fatalf("follower notification: %+v", n)
	}
	follower.send(t, models.NotifyRequest{Type: models.NotifyAck, ID: n.ID})

	// carol did not ack: the same notification arrives again.
	var first, again models.Notification
	if !everything.read(t, &first, 3*time.Second) || !everything.read(t, &again, 3*time.Second) || first.ID != again.ID {
		t.Fatalf("expected a resend: %+v then %+v", first, again)
	}
	everything.send(t, models.NotifyRequest{Type: models.NotifyAck, ID: again.ID})

	if stranger.read(t, &n, 500*time.Millisecond) {
		t.Fatalf("bob got a notification for a manga he does not follow: %+v", n)
	}
	if follower.read(t, &n, 500*time.Millisecond) {
		t.Fatalf("acked notification was resent: %+v", n)
	}

	// The test command answers only the asking client.
	follower.send(t, models.NotifyRequest{Type: models.NotifyTest})
	if !follower.read(t, &n, 3*time.Second) || n.Type != models.NotifyTestMessage {
		t.Fatalf("test notification: %+v", n)
	}

	// A completed series gets no new chapters.
	if code := s.call(t, "POST", "/manga/death-note/release", admin, nil, &m); code != http.StatusUnprocessableEntity {
		t.Fatalf("release completed manga: %d", code)
	}
}

func TestAcceptanceUDP(t *testing.T) {
	s := startWith(t, catalog)
	admin := s.adminToken(t)
	alice := s.register(t, "alice")
	s.call(t, "POST", "/users/library", alice, map[string]any{"manga_id": "one-piece", "status": "reading"}, nil)

	release := func(t *testing.T, id string) int32 {
		t.Helper()
		var m mangaResp
		if code := s.call(t, "POST", "/manga/"+id+"/release", admin, nil, &m); code != http.StatusOK {
			t.Fatalf("release %s: %d %s", id, code, m.Error)
		}
		return m.TotalChapters
	}
	reply := func(t *testing.T, c *udpClient, req any) models.Reply {
		t.Helper()
		c.send(t, req)
		var r models.Reply
		if !c.read(t, &r, 3*time.Second) {
			t.Fatalf("no answer to %+v", req)
		}
		return r
	}

	t.Run("TC-UDP-01 ping is answered without registration", func(t *testing.T) {
		if r := reply(t, s.rawUDP(t), models.NotifyRequest{Type: models.NotifyPing}); r.Type != models.NotifyPong {
			t.Fatalf("got %+v", r)
		}
	})
	t.Run("TC-UDP-02 a subscription with a bad token is refused", func(t *testing.T) {
		service, _ := s.tokens.Issue(0, "svc", auth.RoleService)
		for _, tok := range []string{"", "garbage", service} {
			r := reply(t, s.rawUDP(t), models.NotifyRequest{Type: models.NotifySubscribe, Token: tok})
			if r.Type != models.NotifyError || !strings.Contains(r.Message, "subscription failed") {
				t.Errorf("token %q: %+v", tok, r)
			}
		}
	})
	t.Run("TC-UDP-03 invalid JSON and unknown types get an error", func(t *testing.T) {
		c := s.rawUDP(t)
		c.conn.Write([]byte("not json"))
		var r models.Reply
		if !c.read(t, &r, 3*time.Second) || r.Type != models.NotifyError || !strings.Contains(r.Message, "invalid JSON") {
			t.Errorf("invalid JSON: %+v", r)
		}
		if r := reply(t, c, models.NotifyRequest{Type: "dance"}); r.Type != models.NotifyError {
			t.Errorf("unknown type: %+v", r)
		}
	})
	t.Run("TC-UDP-04 test before subscribing asks to subscribe", func(t *testing.T) {
		if r := reply(t, s.rawUDP(t), models.NotifyRequest{Type: models.NotifyTest}); r.Type != models.NotifyError || !strings.Contains(r.Message, "subscribe") {
			t.Fatalf("got %+v", r)
		}
	})
	t.Run("TC-UDP-05 a subscription (old name: register) confirms the user and the scope", func(t *testing.T) {
		r := reply(t, s.rawUDP(t), models.NotifyRequest{Type: models.NotifyRegister, Token: alice})
		if r.Type != models.NotifyRegistered || !strings.Contains(r.Message, "alice") || !strings.Contains(r.Message, "library") {
			t.Errorf("library scope: %+v", r)
		}
		r = reply(t, s.rawUDP(t), models.NotifyRequest{Type: models.NotifyRegister, Token: alice, All: true})
		if r.Type != models.NotifyRegistered || !strings.Contains(r.Message, "all manga") {
			t.Errorf("all scope: %+v", r)
		}
	})
	t.Run("TC-UDP-06 test notification round trip", func(t *testing.T) {
		c := s.dialUDP(t, alice, false)
		c.send(t, models.NotifyRequest{Type: models.NotifyTest})
		var n models.Notification
		if !c.read(t, &n, 3*time.Second) || n.Type != models.NotifyTestMessage || n.ID == "" || n.Message == "" {
			t.Fatalf("test: %+v", n)
		}
		c.send(t, models.NotifyRequest{Type: models.NotifyAck, ID: n.ID})
	})
	t.Run("TC-UDP-07 release notification has every field", func(t *testing.T) {
		c := s.dialUDP(t, alice, false)
		ch := release(t, "one-piece")
		var n models.Notification
		if !c.read(t, &n, 3*time.Second) {
			t.Fatal("no notification")
		}
		if n.Type != models.NotifyChapterRelease || n.ID == "" || n.MangaID != "one-piece" || n.MangaTitle != "One Piece" ||
			n.Chapter != ch || !strings.Contains(n.Message, fmt.Sprint(ch)) || n.Timestamp == 0 {
			t.Fatalf("notification %+v", n)
		}
		c.send(t, models.NotifyRequest{Type: models.NotifyAck, ID: n.ID})
		if c.read(t, &n, 600*time.Millisecond) {
			t.Fatalf("acked notification was resent: %+v", n)
		}
	})
	t.Run("TC-UDP-08 every follower receives the release", func(t *testing.T) {
		var followers []*udpClient
		for i := range 3 {
			tok := s.register(t, fmt.Sprintf("fan%d", i))
			s.call(t, "POST", "/users/library", tok, map[string]any{"manga_id": "berserk"}, nil)
			followers = append(followers, s.dialUDP(t, tok, false))
		}
		ch := release(t, "berserk")
		for i, c := range followers {
			var n models.Notification
			if !c.read(t, &n, 3*time.Second) || n.MangaID != "berserk" || n.Chapter != ch {
				t.Fatalf("follower %d: %+v", i, n)
			}
			c.send(t, models.NotifyRequest{Type: models.NotifyAck, ID: n.ID})
		}
	})
	t.Run("TC-UDP-09 non-followers get nothing, all=true gets everything", func(t *testing.T) {
		bob := s.register(t, "bob")
		stranger := s.dialUDP(t, bob, false)
		everything := s.dialUDP(t, bob, true)
		release(t, "one-piece")
		var n models.Notification
		if !everything.read(t, &n, 3*time.Second) || n.MangaID != "one-piece" {
			t.Fatalf("all=true: %+v", n)
		}
		everything.send(t, models.NotifyRequest{Type: models.NotifyAck, ID: n.ID})
		if stranger.read(t, &n, 600*time.Millisecond) {
			t.Fatalf("non-follower got %+v", n)
		}
	})
	t.Run("TC-UDP-10 an unacknowledged notification is sent 3 times with the same id", func(t *testing.T) {
		carol := s.register(t, "carol")
		c := s.dialUDP(t, carol, true)
		release(t, "one-piece")
		var got []string
		for {
			var n models.Notification
			if !c.read(t, &n, time.Second) {
				break
			}
			got = append(got, n.ID)
		}
		if len(got) != 3 || got[0] != got[1] || got[1] != got[2] {
			t.Fatalf("deliveries: %v, want the same id 3 times", got)
		}
	})
	t.Run("TC-UDP-11 a client that never acks is dropped after 3 notifications", func(t *testing.T) {
		dan := s.register(t, "dan")
		c := s.dialUDP(t, dan, true)
		for range 3 {
			release(t, "one-piece")
		}
		for { // drain every attempt until the server gives up
			var n models.Notification
			if !c.read(t, &n, 1500*time.Millisecond) {
				break
			}
		}
		if r := reply(t, c, models.NotifyRequest{Type: models.NotifyTest}); r.Type != models.NotifyError {
			t.Fatalf("client still registered: %+v", r)
		}
	})
	t.Run("TC-UDP-12 unregister stops notifications", func(t *testing.T) {
		c := s.dialUDP(t, alice, false)
		if r := reply(t, c, models.NotifyRequest{Type: models.NotifyUnregister}); r.Type != models.NotifyUnregistered {
			t.Fatalf("unregister: %+v", r)
		}
		release(t, "one-piece")
		var n models.Notification
		if c.read(t, &n, 600*time.Millisecond) {
			t.Fatalf("got %+v after unregistering", n)
		}
	})
	t.Run("TC-UDP-13 removing the manga from the library stops its notifications", func(t *testing.T) {
		erin := s.register(t, "erin")
		s.call(t, "POST", "/users/library", erin, map[string]any{"manga_id": "one-piece"}, nil)
		s.call(t, "DELETE", "/users/library/one-piece", erin, nil, nil)
		c := s.dialUDP(t, erin, false)
		release(t, "one-piece")
		var n models.Notification
		if c.read(t, &n, 600*time.Millisecond) {
			t.Fatalf("got %+v for a removed manga", n)
		}
	})
	t.Run("TC-UDP-14 an ack for an unknown id is ignored", func(t *testing.T) {
		c := s.dialUDP(t, alice, false)
		c.send(t, models.NotifyRequest{Type: models.NotifyAck, ID: "n999999"})
		if r := reply(t, c, models.NotifyRequest{Type: models.NotifyPing}); r.Type != models.NotifyPong {
			t.Fatalf("after bogus ack: %+v", r)
		}
	})
}
