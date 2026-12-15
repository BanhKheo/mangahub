package e2e

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"mangahub/backend/auth"
	"mangahub/pkg/models"
)

func (s *system) rawTCP(t *testing.T) *tcpClient {
	t.Helper()
	conn, err := net.Dial("tcp", s.tcpAddr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return &tcpClient{conn: conn, r: bufio.NewScanner(conn)}
}

// next reads lines until one of type typ arrives and decodes it into v.
func (c *tcpClient) next(t *testing.T, typ string, v any) {
	t.Helper()
	for {
		c.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		if !c.r.Scan() {
			t.Fatalf("TCP: waiting for %q: %v", typ, c.r.Err())
		}
		var env models.Envelope
		json.Unmarshal(c.r.Bytes(), &env)
		if env.Type == typ {
			if err := json.Unmarshal(c.r.Bytes(), v); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
}

// expectClosed reads until the server closes the connection.
func (c *tcpClient) expectClosed(t *testing.T) {
	t.Helper()
	c.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for c.r.Scan() {
	}
	var ne net.Error
	if err := c.r.Err(); errors.As(err, &ne) && ne.Timeout() {
		t.Fatal("TCP connection was not closed by the server")
	}
}

type tcpClient struct {
	conn net.Conn
	r    *bufio.Scanner
}

func (s *system) dialTCP(t *testing.T, token, device string) (*tcpClient, models.SyncWelcomeReply) {
	t.Helper()
	conn, err := net.Dial("tcp", s.tcpAddr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	c := &tcpClient{conn: conn, r: bufio.NewScanner(conn)}
	c.send(t, models.SyncRequest{Type: models.SyncAuth, Token: token, Device: device})
	var w models.SyncWelcomeReply
	c.read(t, &w)
	if w.Type != models.SyncWelcome {
		t.Fatalf("expected welcome, got %+v", w)
	}
	return c, w
}

func (c *tcpClient) send(t *testing.T, v any) {
	t.Helper()
	data, _ := json.Marshal(v)
	if _, err := c.conn.Write(append(data, '\n')); err != nil {
		t.Fatal(err)
	}
}

func (c *tcpClient) read(t *testing.T, v any) {
	t.Helper()
	c.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if !c.r.Scan() {
		t.Fatalf("TCP read: %v", c.r.Err())
	}
	if err := json.Unmarshal(c.r.Bytes(), v); err != nil {
		t.Fatalf("TCP decode %q: %v", c.r.Text(), err)
	}
}

func (c *tcpClient) expectSilence(t *testing.T) {
	t.Helper()
	c.conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if c.r.Scan() {
		t.Fatalf("unexpected TCP message %s", c.r.Text())
	}
	// A Scanner stops for good after an error, here the read timeout; the
	// connection itself is fine, so read on with a new one.
	c.r = bufio.NewScanner(c.conn)
}

func TestProgressSyncAcrossHTTPAndTCP(t *testing.T) {
	s := start(t)
	alice := s.register(t, "alice")
	bob := s.register(t, "bob")

	var entry map[string]any
	if code := s.call(t, "POST", "/api/library", alice, map[string]any{"manga_id": "one-piece", "status": "reading"}, &entry); code != http.StatusCreated {
		t.Fatalf("add to library: %d %v", code, entry)
	}

	laptop, w1 := s.dialTCP(t, alice, "laptop")
	phone, w2 := s.dialTCP(t, alice, "phone")
	bobDesk, _ := s.dialTCP(t, bob, "desk")
	if w1.Devices != 1 || w2.Devices != 2 || w2.Username != "alice" {
		t.Fatalf("welcome: %+v %+v", w1, w2)
	}

	// The laptop saves progress over HTTP, naming its TCP session: only the
	// phone gets the push, the laptop already shows the new value.
	var updated entryResp
	code := s.callSession(t, "PUT", "/api/library/one-piece/progress", alice, w1.SessionID, map[string]any{"current_chapter": 1095}, &updated)
	if code != http.StatusOK || updated.CurrentChapter != 1095 || updated.Version != 2 {
		t.Fatalf("update progress: %d %+v", code, updated)
	}
	var u models.ProgressUpdate
	phone.read(t, &u)
	if u.Type != models.SyncProgressUpdated || u.MangaID != "one-piece" || u.Chapter != 1095 || u.Version != 2 ||
		u.Source != "http:e2e" || u.MangaTitle != "One Piece" {
		t.Fatalf("unexpected update %+v", u)
	}
	laptop.expectSilence(t)  // the session that made the change
	bobDesk.expectSilence(t) // another user

	// An update sent from the phone over TCP: the phone gets progress_saved,
	// the laptop gets progress_updated.
	phone.send(t, models.SyncRequest{Type: models.SyncProgress, MangaID: "one-piece", Chapter: ptr(int32(1096))})
	phone.read(t, &u)
	if u.Type != models.SyncProgressSaved || u.Chapter != 1096 || u.Version != 3 {
		t.Fatalf("sender: %+v", u)
	}
	laptop.read(t, &u)
	if u.Type != models.SyncProgressUpdated || u.Chapter != 1096 || u.Source != "tcp:phone" || u.Version != 3 {
		t.Fatalf("other session: %+v", u)
	}
	phone.expectSilence(t)
	bobDesk.expectSilence(t)

	// Invalid progress is rejected with an error to the sender only.
	phone.send(t, models.SyncRequest{Type: models.SyncProgress, MangaID: "one-piece", Chapter: ptr(int32(5000))})
	var e models.Reply
	phone.read(t, &e)
	if e.Type != models.SyncError || !strings.Contains(e.Message, "out of range") {
		t.Fatalf("expected range error, got %+v", e)
	}
	laptop.expectSilence(t)

	phone.send(t, models.SyncRequest{Type: models.SyncPing})
	phone.read(t, &e)
	if e.Type != models.SyncPong {
		t.Fatalf("expected pong, got %+v", e)
	}

	// The progress is stored: HTTP reads it back.
	var lib libResp
	s.call(t, "GET", "/api/library", alice, nil, &lib)
	if len(lib.Items) != 1 || lib.Items[0].CurrentChapter != 1096 || lib.Items[0].Version != 3 {
		t.Fatalf("library: %+v", lib)
	}
}

func TestTCPRejectsBadToken(t *testing.T) {
	s := start(t)
	conn, err := net.Dial("tcp", s.tcpAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.Write([]byte(`{"type":"auth","token":"forged"}` + "\n"))
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	r := bufio.NewScanner(conn)
	if !r.Scan() || !strings.Contains(r.Text(), "authentication failed") {
		t.Fatalf("expected auth error, got %q", r.Text())
	}
	if r.Scan() {
		t.Fatalf("connection should be closed, got %q", r.Text())
	}
}

func TestAcceptanceTCP(t *testing.T) {
	s := startWith(t, catalog)
	alice := s.registerFull(t, "alice")
	bob := s.register(t, "bob")
	s.call(t, "POST", "/users/library", alice.Token, map[string]any{"manga_id": "one-piece", "status": "reading"}, nil)
	s.call(t, "POST", "/users/library", alice.Token, map[string]any{"manga_id": "death-note", "status": "reading"}, nil)
	s.call(t, "POST", "/users/library", bob, map[string]any{"manga_id": "one-piece", "status": "reading"}, nil)

	t.Run("TC-TCP-01 ping is answered before authentication", func(t *testing.T) {
		c := s.rawTCP(t)
		c.send(t, models.SyncRequest{Type: models.SyncPing})
		var r models.Reply
		c.read(t, &r)
		if r.Type != models.SyncPong {
			t.Fatalf("got %+v", r)
		}
		c.send(t, models.SyncRequest{Type: models.SyncAuth, Token: alice.Token, Device: "after-ping"})
		var w models.SyncWelcomeReply
		c.read(t, &w)
		if w.Type != models.SyncWelcome {
			t.Fatalf("auth after ping: %+v", w)
		}
	})
	t.Run("TC-TCP-02 welcome has session, user and device", func(t *testing.T) {
		_, w := s.dialTCP(t, alice.Token, "laptop")
		if !strings.HasPrefix(w.SessionID, "sess_") || w.UserID != alice.User.ID || w.Username != "alice" || w.Device != "laptop" || w.Devices < 1 {
			t.Fatalf("welcome %+v", w)
		}
		_, w = s.dialTCP(t, alice.Token, "")
		if w.Device != "device" {
			t.Errorf("default device name: %q", w.Device)
		}
	})
	t.Run("TC-TCP-03 sessions get different ids", func(t *testing.T) {
		_, w1 := s.dialTCP(t, alice.Token, "a")
		_, w2 := s.dialTCP(t, alice.Token, "b")
		if w1.SessionID == w2.SessionID {
			t.Fatal("same session id twice")
		}
	})
	t.Run("TC-TCP-04 a first message that is not auth closes the connection", func(t *testing.T) {
		for _, line := range []string{`{"type":"progress","manga_id":"one-piece","chapter":1}`, `not json`, `{"type":"status"}`} {
			c := s.rawTCP(t)
			c.conn.Write([]byte(line + "\n"))
			var r models.Reply
			c.read(t, &r)
			if r.Type != models.SyncError || !strings.Contains(r.Message, "auth") {
				t.Errorf("%s: got %+v", line, r)
			}
			c.expectClosed(t)
		}
	})
	t.Run("TC-TCP-05 invalid, expired and service tokens are refused", func(t *testing.T) {
		expired, _ := auth.NewTokenManager("e2e-secret", -time.Minute).Issue(alice.User.ID, "alice", auth.RoleUser)
		service, _ := s.tokens.Issue(0, "svc", auth.RoleService)
		for name, tok := range map[string]string{"empty": "", "expired": expired, "service": service, "garbage": "x.y.z"} {
			c := s.rawTCP(t)
			c.send(t, models.SyncRequest{Type: models.SyncAuth, Token: tok})
			var r models.Reply
			c.read(t, &r)
			if r.Type != models.SyncError || !strings.Contains(r.Message, "authentication failed") {
				t.Errorf("%s token: %+v", name, r)
			}
			c.expectClosed(t)
		}
	})
	t.Run("TC-TCP-06 bad messages after auth get an error but keep the connection", func(t *testing.T) {
		c, _ := s.dialTCP(t, alice.Token, "robust")
		for _, line := range []string{`garbage`, `{"type":"dance"}`, `{"type":"progress","manga_id":"one-piece"}`, `{"type":"progress","chapter":5}`} {
			c.conn.Write([]byte(line + "\n"))
			var r models.Reply
			c.next(t, models.SyncError, &r)
			if r.Message == "" {
				t.Errorf("%s: empty error", line)
			}
		}
		c.send(t, models.SyncRequest{Type: models.SyncPing})
		var r models.Reply
		c.next(t, models.SyncPong, &r)
	})
	t.Run("TC-TCP-07 status reports the session", func(t *testing.T) {
		c, w := s.dialTCP(t, bob, "desk")
		c.send(t, models.SyncRequest{Type: models.SyncPing})
		var r models.Reply
		c.read(t, &r)
		c.send(t, models.SyncRequest{Type: models.SyncStatus})
		var st models.SyncStatusReply
		c.next(t, models.SyncStatus, &st)
		if st.SessionID != w.SessionID || st.Device != "desk" || st.Devices != 1 || st.Received != 2 || st.Sent < 2 || st.ConnectedAt == 0 {
			t.Fatalf("status %+v", st)
		}
	})
	t.Run("TC-TCP-08 a progress update reaches the user's other sessions only", func(t *testing.T) {
		laptop, _ := s.dialTCP(t, alice.Token, "laptop")
		phone, _ := s.dialTCP(t, alice.Token, "phone")
		bobDesk, _ := s.dialTCP(t, bob, "desk")
		phone.send(t, models.SyncRequest{Type: models.SyncProgress, MangaID: "one-piece", Chapter: ptr(int32(42))})
		var u models.ProgressUpdate
		laptop.next(t, models.SyncProgressUpdated, &u)
		if u.MangaID != "one-piece" || u.Chapter != 42 || u.Source != "tcp:phone" || u.Username != "alice" ||
			u.UserID != alice.User.ID || u.MangaTitle != "One Piece" || u.TotalChapters != 1100 || u.Timestamp == 0 || u.Version < 2 {
			t.Fatalf("update %+v", u)
		}
		var saved models.ProgressUpdate
		phone.next(t, models.SyncProgressSaved, &saved)
		if saved.Chapter != 42 || saved.Version != u.Version {
			t.Fatalf("sender confirmation %+v", saved)
		}
		phone.expectSilence(t) // no progress_updated echo to the sender
		bobDesk.expectSilence(t)
	})
	t.Run("TC-TCP-09 progress with a status", func(t *testing.T) {
		c, _ := s.dialTCP(t, alice.Token, "laptop")
		c.send(t, models.SyncRequest{Type: models.SyncProgress, MangaID: "death-note", Chapter: ptr(int32(108)), Status: "completed"})
		var u models.ProgressUpdate
		c.next(t, models.SyncProgressSaved, &u)
		if u.Status != "completed" || u.Chapter != 108 {
			t.Fatalf("update %+v", u)
		}
	})
	t.Run("TC-TCP-10 invalid progress is rejected and not stored", func(t *testing.T) {
		c, _ := s.dialTCP(t, alice.Token, "laptop")
		cases := map[string]models.SyncRequest{
			"out of range":   {Type: models.SyncProgress, MangaID: "one-piece", Chapter: ptr(int32(5000))},
			"negative":       {Type: models.SyncProgress, MangaID: "one-piece", Chapter: ptr(int32(-1))},
			"not in library": {Type: models.SyncProgress, MangaID: "berserk", Chapter: ptr(int32(1))},
			"unknown manga":  {Type: models.SyncProgress, MangaID: "nope", Chapter: ptr(int32(1))},
			"bad status":     {Type: models.SyncProgress, MangaID: "one-piece", Chapter: ptr(int32(1)), Status: "finished"},
		}
		for name, req := range cases {
			c.send(t, req)
			var r models.Reply
			c.next(t, models.SyncError, &r)
			if r.Message == "" {
				t.Errorf("%s: empty error", name)
			}
		}
		c.expectSilence(t)
		var lib libResp
		s.call(t, "GET", "/users/library?status=reading", alice.Token, nil, &lib)
		for _, e := range lib.Items {
			if e.MangaID == "one-piece" && e.CurrentChapter != 42 {
				t.Errorf("rejected update was stored: %+v", e)
			}
		}
	})
	t.Run("TC-TCP-11 updates from both HTTP routes reach TCP sessions", func(t *testing.T) {
		c, _ := s.dialTCP(t, alice.Token, "laptop")
		s.call(t, "PUT", "/users/progress", alice.Token, map[string]any{"manga_id": "one-piece", "current_chapter": 100}, nil)
		var u models.ProgressUpdate
		c.next(t, models.SyncProgressUpdated, &u)
		if u.Chapter != 100 || u.Source != "http:e2e" {
			t.Fatalf("from /users/progress: %+v", u)
		}
		s.call(t, "PUT", "/api/library/one-piece/progress", alice.Token, map[string]any{"current_chapter": 101}, nil)
		c.next(t, models.SyncProgressUpdated, &u)
		if u.Chapter != 101 || u.Version <= 1 {
			t.Fatalf("from /api/library: %+v", u)
		}
	})
	t.Run("TC-TCP-12 device count follows connects and disconnects", func(t *testing.T) {
		carol := s.register(t, "carol")
		a, w1 := s.dialTCP(t, carol, "a")
		b, w2 := s.dialTCP(t, carol, "b")
		if w1.Devices != 1 || w2.Devices != 2 {
			t.Fatalf("devices %d then %d", w1.Devices, w2.Devices)
		}
		b.conn.Close()
		waitFor(t, "disconnect to be noticed", func() bool {
			a.send(t, models.SyncRequest{Type: models.SyncStatus})
			var st models.SyncStatusReply
			a.next(t, models.SyncStatus, &st)
			return st.Devices == 1
		})
		if _, w3 := s.dialTCP(t, carol, "c"); w3.Devices != 2 {
			t.Errorf("after reconnect: %d devices", w3.Devices)
		}
	})
	t.Run("TC-TCP-13 the nine other sessions of one user receive the update", func(t *testing.T) {
		dave := s.register(t, "dave")
		s.call(t, "POST", "/users/library", dave, map[string]any{"manga_id": "one-piece"}, nil)
		var devs []*tcpClient
		for i := range 10 {
			c, w := s.dialTCP(t, dave, fmt.Sprintf("dev%d", i))
			if w.Devices != i+1 {
				t.Fatalf("device %d: welcome says %d devices", i, w.Devices)
			}
			devs = append(devs, c)
		}
		devs[3].send(t, models.SyncRequest{Type: models.SyncProgress, MangaID: "one-piece", Chapter: ptr(int32(7))})
		for i, c := range devs {
			typ := models.SyncProgressUpdated
			if i == 3 {
				typ = models.SyncProgressSaved
			}
			var u models.ProgressUpdate
			c.next(t, typ, &u)
			if u.Chapter != 7 || u.Source != "tcp:dev3" {
				t.Fatalf("device %d: %+v", i, u)
			}
		}
	})
	t.Run("TC-TCP-14 concurrent users only receive their own updates", func(t *testing.T) {
		const users = 5
		type pair struct {
			a, b *tcpClient
			ch   int32
		}
		pairs := make([]pair, users)
		for i := range users {
			tok := s.register(t, fmt.Sprintf("conc%d", i))
			s.call(t, "POST", "/users/library", tok, map[string]any{"manga_id": "one-piece"}, nil)
			a, _ := s.dialTCP(t, tok, "a")
			b, _ := s.dialTCP(t, tok, "b")
			pairs[i] = pair{a, b, int32(200 + i)}
		}
		var wg sync.WaitGroup
		for _, p := range pairs {
			wg.Go(func() {
				data, _ := json.Marshal(models.SyncRequest{Type: models.SyncProgress, MangaID: "one-piece", Chapter: ptr(p.ch)})
				p.a.conn.Write(append(data, '\n'))
			})
		}
		wg.Wait()
		for i, p := range pairs {
			for j, c := range []*tcpClient{p.a, p.b} {
				typ := models.SyncProgressSaved // a sent it
				if j == 1 {
					typ = models.SyncProgressUpdated
				}
				var u models.ProgressUpdate
				c.next(t, typ, &u)
				if u.Chapter != p.ch {
					t.Errorf("user %d got chapter %d, want %d", i, u.Chapter, p.ch)
				}
				c.expectSilence(t)
			}
		}
	})
	t.Run("TC-TCP-15 an oversized line drops only that client", func(t *testing.T) {
		big, _ := s.dialTCP(t, bob, "big")
		big.conn.Write([]byte(`{"type":"ping","x":"` + strings.Repeat("a", 20000) + "\"}\n"))
		big.expectClosed(t)
		c, _ := s.dialTCP(t, bob, "after")
		c.send(t, models.SyncRequest{Type: models.SyncPing})
		var r models.Reply
		c.next(t, models.SyncPong, &r)
	})
	t.Run("TC-TCP-16 abrupt disconnects do not break the server", func(t *testing.T) {
		for range 5 {
			c := s.rawTCP(t)
			c.conn.Write([]byte(`{"type":"auth","tok`))
			c.conn.Close()
		}
		c, _ := s.dialTCP(t, bob, "still-works")
		c.send(t, models.SyncRequest{Type: models.SyncPing})
		var r models.Reply
		c.next(t, models.SyncPong, &r)
	})
}
