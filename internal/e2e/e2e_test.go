package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"

	"mangahub/internal/api"
	"mangahub/internal/auth"
	"mangahub/internal/core"
	"mangahub/internal/coreclient"
	"mangahub/internal/tcp"
	"mangahub/internal/udp"
	"mangahub/internal/websocket"
	"mangahub/pkg/database"
	"mangahub/pkg/models"
)

const seed = `[
 {"id":"one-piece","title":"One Piece","author":"Oda Eiichiro","genres":["Action","Shounen"],"status":"ongoing","total_chapters":1100,"description":"Pirates."},
 {"id":"death-note","title":"Death Note","author":"Ohba Tsugumi","genres":["Mystery","Shounen"],"status":"completed","total_chapters":108,"description":"A notebook."}
]`

type system struct {
	httpURL  string
	tcpAddr  string
	udpAddr  string
	wsURL    string
	grpcAddr string
	tokens   *auth.TokenManager
	core     *coreclient.Client
	stop     func() // shuts every server down; safe to call more than once
}

func start(t *testing.T) *system {
	t.Helper()
	return startWith(t, seed)
}

// startWith starts every server with manga loaded from catalog (a JSON array).
func startWith(t *testing.T, catalog string) *system {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "manga.json"), []byte(catalog), 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(dir, "e2e.db"))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if testing.Verbose() {
		log = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	tokens := auth.NewTokenManager("e2e-secret", time.Hour)
	ctx, cancel := context.WithCancel(context.Background())

	svc := core.New(db, tokens, log.With("service", "grpc"))
	if err := svc.Bootstrap(ctx, dir, "admin", "admin123"); err != nil {
		t.Fatal(err)
	}
	coreLis := listen(t)
	httpLis := listen(t)
	tcpLis := listen(t)
	udpConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	client, err := coreclient.Dial(coreLis.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	notifier := udp.New(client, tokens, log.With("service", "udp"))
	notifier.RetryInterval = 200 * time.Millisecond

	done := make(chan struct{}, 4)
	run := func(f func() error) {
		go func() {
			if err := f(); err != nil {
				t.Errorf("server stopped: %v", err)
			}
			done <- struct{}{}
		}()
	}
	run(func() error { return svc.Serve(ctx, coreLis) })
	run(func() error {
		return api.New(client, tokens, websocket.NewHub(log), log.With("service", "http")).Serve(ctx, httpLis)
	})
	run(func() error { return tcp.New(client, tokens, log.With("service", "tcp")).Serve(ctx, tcpLis) })
	run(func() error { return notifier.Serve(ctx, udpConn) })
	stop := sync.OnceFunc(func() {
		// Connections the client opened but never used would hold up the
		// HTTP server's graceful shutdown.
		http.DefaultClient.CloseIdleConnections()
		cancel()
		for range 4 {
			<-done
		}
		client.Close()
		db.Close()
	})
	t.Cleanup(stop)

	// Events published before the HTTP, TCP and UDP servers subscribe would
	// not reach them, so wait for their streams.
	waitFor(t, "event subscribers", func() bool { return svc.Events().Subscribers() == 3 })
	return &system{
		httpURL:  "http://" + httpLis.Addr().String(),
		tcpAddr:  tcpLis.Addr().String(),
		udpAddr:  udpConn.LocalAddr().String(),
		wsURL:    "ws://" + httpLis.Addr().String() + "/ws/chat",
		grpcAddr: coreLis.Addr().String(),
		tokens:   tokens,
		core:     client,
		stop:     stop,
	}
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// call sends a JSON request and decodes the JSON response into out.
func (s *system) call(t *testing.T, method, path, token string, body, out any) int {
	t.Helper()
	var r io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		r = bytes.NewReader(data)
	}
	req, _ := http.NewRequest(method, s.httpURL+path, r)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Mangahub-Client", "e2e")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
	return resp.StatusCode
}

type authResp struct {
	Token string `json:"token"`
	User  struct {
		ID   int64  `json:"id"`
		Role string `json:"role"`
	} `json:"user"`
	Error string `json:"error"`
}

func (s *system) register(t *testing.T, name string) string {
	t.Helper()
	var out authResp
	if code := s.call(t, "POST", "/auth/register", "", map[string]string{"username": name, "email": name + "@example.com", "password": "secret123"}, &out); code != http.StatusCreated {
		t.Fatalf("register %s: %d %s", name, code, out.Error)
	}
	return out.Token
}

func (s *system) adminToken(t *testing.T) string {
	t.Helper()
	var out authResp
	if code := s.call(t, "POST", "/auth/login", "", map[string]string{"username": "admin", "password": "admin123"}, &out); code != http.StatusOK || out.User.Role != "admin" {
		t.Fatalf("admin login: %d %+v", code, out)
	}
	return out.Token
}

// ---------- TCP helpers ----------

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
}

func TestProgressSyncAcrossHTTPAndTCP(t *testing.T) {
	s := start(t)
	alice := s.register(t, "alice")
	bob := s.register(t, "bob")

	var entry map[string]any
	if code := s.call(t, "POST", "/users/library", alice, map[string]any{"manga_id": "one-piece", "status": "reading"}, &entry); code != http.StatusCreated {
		t.Fatalf("add to library: %d %v", code, entry)
	}

	laptop, w1 := s.dialTCP(t, alice, "laptop")
	phone, w2 := s.dialTCP(t, alice, "phone")
	bobDesk, _ := s.dialTCP(t, bob, "desk")
	if w1.Devices != 1 || w2.Devices != 2 || w2.Username != "alice" {
		t.Fatalf("welcome: %+v %+v", w1, w2)
	}

	// An update through HTTP reaches both of alice's devices over TCP.
	var updated map[string]any
	if code := s.call(t, "PUT", "/users/progress", alice, map[string]any{"manga_id": "one-piece", "current_chapter": 1095}, &updated); code != http.StatusOK {
		t.Fatalf("update progress: %d %v", code, updated)
	}
	for _, dev := range []*tcpClient{laptop, phone} {
		var u models.ProgressUpdate
		dev.read(t, &u)
		if u.Type != "progress" || u.MangaID != "one-piece" || u.Chapter != 1095 || u.Source != "http:e2e" || u.MangaTitle != "One Piece" {
			t.Fatalf("unexpected update %+v", u)
		}
	}
	bobDesk.expectSilence(t) // bob does not see alice's progress

	// An update sent from the phone over TCP reaches the laptop too.
	phone.send(t, models.SyncRequest{Type: models.SyncProgress, MangaID: "one-piece", Chapter: ptr(int32(1096))})
	for _, dev := range []*tcpClient{laptop, phone} {
		var u models.ProgressUpdate
		dev.read(t, &u)
		if u.Chapter != 1096 || u.Source != "tcp:phone" {
			t.Fatalf("unexpected update %+v", u)
		}
	}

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
	var lib struct {
		Items []struct {
			MangaID        string `json:"manga_id"`
			CurrentChapter int32  `json:"current_chapter"`
		} `json:"items"`
	}
	s.call(t, "GET", "/users/library", alice, nil, &lib)
	if len(lib.Items) != 1 || lib.Items[0].CurrentChapter != 1096 {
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

func TestHTTPErrors(t *testing.T) {
	s := start(t)
	alice := s.register(t, "alice")
	var out authResp
	cases := []struct {
		method, path, token string
		body                any
		want                int
	}{
		{"POST", "/auth/register", "", map[string]string{"username": "alice", "password": "secret123"}, http.StatusConflict},
		{"POST", "/auth/register", "", map[string]string{"username": "x", "password": "secret123"}, http.StatusBadRequest},
		{"POST", "/auth/login", "", map[string]string{"username": "alice", "password": "wrong-pass1"}, http.StatusUnauthorized},
		{"GET", "/users/library", "", nil, http.StatusUnauthorized},
		{"GET", "/users/library", "forged", nil, http.StatusUnauthorized},
		{"GET", "/manga/nope", "", nil, http.StatusNotFound},
		{"PUT", "/users/progress", alice, map[string]any{"manga_id": "one-piece", "current_chapter": 1}, http.StatusNotFound},
		{"POST", "/manga/one-piece/release", alice, nil, http.StatusForbidden},
		{"GET", "/manga?limit=abc", "", nil, http.StatusBadRequest},
	}
	for _, c := range cases {
		out = authResp{}
		if got := s.call(t, c.method, c.path, c.token, c.body, &out); got != c.want || out.Error == "" {
			t.Errorf("%s %s: got %d %q, want %d with an error message", c.method, c.path, got, out.Error, c.want)
		}
	}

	var page struct {
		Items []struct{ ID string } `json:"items"`
		Total int                   `json:"total"`
	}
	if code := s.call(t, "GET", "/manga?q=death&genre=shounen", "", nil, &page); code != http.StatusOK || page.Total != 1 || page.Items[0].ID != "death-note" {
		t.Fatalf("search: %d %+v", code, page)
	}
}

// ---------- UDP ----------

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
	c.send(t, models.NotifyRequest{Type: models.NotifyRegister, Token: token, All: all})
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

// ---------- WebSocket ----------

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

func ptr[T any](v T) *T { return &v }
