package e2e

// Acceptance tests: one numbered case (TC-...) per requirement, the way a
// grader's checklist is written. docs/testcases.md lists every case. Run them
// with scripts/run-tests.ps1 or:
//
//	go test ./internal/e2e -run Acceptance -v

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "mangahub/gen/mangahubpb"
	"mangahub/internal/api"
	"mangahub/internal/auth"
	"mangahub/internal/core"
	"mangahub/internal/coreclient"
	"mangahub/internal/websocket"
	"mangahub/pkg/database"
	"mangahub/pkg/models"
)

// catalog has one series of every publication status, one with an unknown
// chapter count (frieren) and enough entries to page through. Sorted by title:
// berserk, dead-tube, death-note, frieren, fruits-basket, nana, one-piece.
const catalog = `[
 {"id":"one-piece","title":"One Piece","author":"Oda Eiichiro","genres":["Action","Adventure","Shounen"],"status":"ongoing","total_chapters":1100,"description":"Pirates."},
 {"id":"death-note","title":"Death Note","author":"Ohba Tsugumi","genres":["Mystery","Shounen"],"status":"completed","total_chapters":108,"description":"A notebook."},
 {"id":"fruits-basket","title":"Fruits Basket","author":"Takaya Natsuki","genres":["Romance","Shoujo"],"status":"completed","total_chapters":136,"description":"The zodiac."},
 {"id":"berserk","title":"Berserk","author":"Miura Kentarou","genres":["Action","Seinen"],"status":"hiatus","total_chapters":374,"description":"Guts."},
 {"id":"nana","title":"NANA","author":"Yazawa Ai","genres":["Romance","Josei"],"status":"hiatus","total_chapters":84,"description":"Two Nanas."},
 {"id":"dead-tube","title":"Dead Tube","author":"Kitakawa Touta","genres":["Horror"],"status":"cancelled","total_chapters":96,"description":"Videos."},
 {"id":"frieren","title":"Frieren","author":"Yamada Kanehito","genres":["Adventure","Fantasy","Shounen"],"status":"ongoing","total_chapters":0,"description":"An elf."}
]`

const catalogSize = 7

// ---------- response shapes ----------

type mangaResp struct {
	ID            string     `json:"id"`
	Title         string     `json:"title"`
	Author        string     `json:"author"`
	Genres        []string   `json:"genres"`
	Status        string     `json:"status"`
	TotalChapters int32      `json:"total_chapters"`
	Description   string     `json:"description"`
	MyEntry       *entryResp `json:"my_entry"`
	Error         string     `json:"error"`
}

type pageResp struct {
	Items  []mangaResp `json:"items"`
	Total  int         `json:"total"`
	Limit  int         `json:"limit"`
	Offset int         `json:"offset"`
	Error  string      `json:"error"`
}

type entryResp struct {
	MangaID        string `json:"manga_id"`
	MangaTitle     string `json:"manga_title"`
	Status         string `json:"status"`
	CurrentChapter int32  `json:"current_chapter"`
	TotalChapters  int32  `json:"total_chapters"`
	Rating         int32  `json:"rating"`
	UpdatedAt      int64  `json:"updated_at"`
	Error          string `json:"error"`
}

type libResp struct {
	Items []entryResp `json:"items"`
	Total int         `json:"total"`
	Error string      `json:"error"`
}

type fullAuthResp struct {
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
	User      struct {
		ID        int64  `json:"id"`
		Username  string `json:"username"`
		Email     string `json:"email"`
		Role      string `json:"role"`
		CreatedAt int64  `json:"created_at"`
	} `json:"user"`
	Error string `json:"error"`
}

// ---------- helpers ----------

func quietLog() *slog.Logger {
	if testing.Verbose() {
		return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	}
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// do is call without *testing.T, for use in goroutines.
func (s *system) do(method, path, token string, body, out any) (int, error) {
	var r io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		r = strings.NewReader(string(data))
	}
	req, err := http.NewRequest(method, s.httpURL+path, r)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return resp.StatusCode, fmt.Errorf("decode: %w", err)
		}
	}
	return resp.StatusCode, nil
}

// raw sends body as is and returns the status, headers and body text.
func (s *system) raw(t *testing.T, method, path string, header map[string]string, body string) (int, http.Header, string) {
	t.Helper()
	req, _ := http.NewRequest(method, s.httpURL+path, strings.NewReader(body))
	for k, v := range header {
		req.Header.Set(k, v)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(data)
}

func (s *system) registerFull(t *testing.T, name string) fullAuthResp {
	t.Helper()
	var out fullAuthResp
	if code := s.call(t, "POST", "/auth/register", "", map[string]string{"username": name, "email": name + "@example.com", "password": "secret123"}, &out); code != http.StatusCreated {
		t.Fatalf("register %s: %d %s", name, code, out.Error)
	}
	return out
}

// expectStatus checks the HTTP status and, for errors, that the body has an error message.
func expectStatus(t *testing.T, what string, got, want int, errMsg string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got HTTP %d, want %d (error %q)", what, got, want, errMsg)
		return
	}
	if want >= 400 && errMsg == "" {
		t.Errorf("%s: HTTP %d without an error message", what, got)
	}
}

func ids(items []mangaResp) []string {
	out := make([]string, 0, len(items))
	for _, m := range items {
		out = append(out, m.ID)
	}
	return out
}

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

// ======================================================================
// Authentication (HTTP)
// ======================================================================

func TestAcceptanceAuth(t *testing.T) {
	s := startWith(t, catalog)
	var alice fullAuthResp

	t.Run("TC-AUTH-01 register returns 201, a token and the user", func(t *testing.T) {
		alice = s.registerFull(t, "alice")
		if alice.Token == "" || alice.User.ID <= 0 || alice.User.Username != "alice" || alice.User.Role != "user" ||
			alice.User.Email != "alice@example.com" || alice.ExpiresAt <= time.Now().Unix() || alice.User.CreatedAt == 0 {
			t.Fatalf("unexpected register response %+v", alice)
		}
	})
	t.Run("TC-AUTH-02 email is optional", func(t *testing.T) {
		var out fullAuthResp
		code := s.call(t, "POST", "/auth/register", "", map[string]string{"username": "noemail", "password": "secret123"}, &out)
		expectStatus(t, "register without email", code, http.StatusCreated, out.Error)
	})
	t.Run("TC-AUTH-03 duplicate username is 409", func(t *testing.T) {
		for _, name := range []string{"alice", "ALICE", "Alice"} {
			var out fullAuthResp
			code := s.call(t, "POST", "/auth/register", "", map[string]string{"username": name, "password": "secret123"}, &out)
			expectStatus(t, "register "+name, code, http.StatusConflict, out.Error)
		}
	})
	t.Run("TC-AUTH-04 duplicate email is 409", func(t *testing.T) {
		var out fullAuthResp
		code := s.call(t, "POST", "/auth/register", "", map[string]string{"username": "alice2", "email": "ALICE@example.com", "password": "secret123"}, &out)
		expectStatus(t, "duplicate email", code, http.StatusConflict, out.Error)
	})
	t.Run("TC-AUTH-05 invalid usernames are 400", func(t *testing.T) {
		for _, name := range []string{"", "ab", strings.Repeat("a", 31), "bad name", "bad-name", "bad!", "<script>"} {
			var out fullAuthResp
			code := s.call(t, "POST", "/auth/register", "", map[string]string{"username": name, "password": "secret123"}, &out)
			expectStatus(t, fmt.Sprintf("username %q", name), code, http.StatusBadRequest, out.Error)
		}
	})
	t.Run("TC-AUTH-06 weak passwords are 400", func(t *testing.T) {
		for _, pw := range []string{"", "short1", "abcdefgh", "12345678", strings.Repeat("a1", 37)} {
			var out fullAuthResp
			code := s.call(t, "POST", "/auth/register", "", map[string]string{"username": "weakpw", "password": pw}, &out)
			expectStatus(t, fmt.Sprintf("password %q", pw), code, http.StatusBadRequest, out.Error)
		}
	})
	t.Run("TC-AUTH-07 invalid emails are 400", func(t *testing.T) {
		for _, email := range []string{"not-an-email", "a@b", "@example.com", "alice@", "Alice <a@example.com>"} {
			var out fullAuthResp
			code := s.call(t, "POST", "/auth/register", "", map[string]string{"username": "bademail", "email": email, "password": "secret123"}, &out)
			expectStatus(t, fmt.Sprintf("email %q", email), code, http.StatusBadRequest, out.Error)
		}
	})
	t.Run("TC-AUTH-08 malformed JSON is 400", func(t *testing.T) {
		for _, path := range []string{"/auth/register", "/auth/login"} {
			code, _, body := s.raw(t, "POST", path, map[string]string{"Content-Type": "application/json"}, `{"username":`)
			if code != http.StatusBadRequest || !strings.Contains(body, `"error"`) {
				t.Errorf("%s: got %d %s", path, code, body)
			}
		}
	})
	t.Run("TC-AUTH-09 login with username returns a working token", func(t *testing.T) {
		var out fullAuthResp
		code := s.call(t, "POST", "/auth/login", "", map[string]string{"username": "alice", "password": "secret123"}, &out)
		expectStatus(t, "login", code, http.StatusOK, out.Error)
		if out.Token == "" || out.User.ID != alice.User.ID {
			t.Fatalf("login response %+v", out)
		}
		var me struct {
			User struct{ Username string } `json:"user"`
		}
		if code := s.call(t, "GET", "/auth/me", out.Token, nil, &me); code != http.StatusOK || me.User.Username != "alice" {
			t.Fatalf("login token does not work: %d %+v", code, me)
		}
	})
	t.Run("TC-AUTH-10 login with email works", func(t *testing.T) {
		for _, body := range []map[string]string{
			{"username": "alice@example.com", "password": "secret123"},
			{"email": "alice@example.com", "password": "secret123"},
		} {
			var out fullAuthResp
			code := s.call(t, "POST", "/auth/login", "", body, &out)
			expectStatus(t, fmt.Sprint("login ", body), code, http.StatusOK, out.Error)
		}
	})
	t.Run("TC-AUTH-11 wrong password is 401", func(t *testing.T) {
		var out fullAuthResp
		code := s.call(t, "POST", "/auth/login", "", map[string]string{"username": "alice", "password": "wrong-pass1"}, &out)
		expectStatus(t, "wrong password", code, http.StatusUnauthorized, out.Error)
		if out.Token != "" {
			t.Error("a token was issued for a wrong password")
		}
	})
	t.Run("TC-AUTH-12 unknown account is 404", func(t *testing.T) {
		var out fullAuthResp
		code := s.call(t, "POST", "/auth/login", "", map[string]string{"username": "nobody", "password": "secret123"}, &out)
		expectStatus(t, "unknown user", code, http.StatusNotFound, out.Error)
	})
	t.Run("TC-AUTH-13 missing login fields are 400", func(t *testing.T) {
		for _, body := range []map[string]string{{"username": "alice"}, {"password": "secret123"}, {}} {
			var out fullAuthResp
			code := s.call(t, "POST", "/auth/login", "", body, &out)
			expectStatus(t, fmt.Sprint("login ", body), code, http.StatusBadRequest, out.Error)
		}
	})
	t.Run("TC-AUTH-14 GET /auth/me returns the token's user", func(t *testing.T) {
		var me struct {
			User struct {
				ID       int64
				Username string
				Role     string
			} `json:"user"`
			ExpiresAt int64 `json:"expires_at"`
		}
		code := s.call(t, "GET", "/auth/me", alice.Token, nil, &me)
		if code != http.StatusOK || me.User.ID != alice.User.ID || me.User.Role != "user" || me.ExpiresAt == 0 {
			t.Fatalf("me: %d %+v", code, me)
		}
	})
	t.Run("TC-AUTH-15 bad tokens are 401", func(t *testing.T) {
		expired, _ := auth.NewTokenManager("e2e-secret", -time.Minute).Issue(alice.User.ID, "alice", auth.RoleUser)
		wrongKey, _ := auth.NewTokenManager("not-the-secret", time.Hour).Issue(alice.User.ID, "alice", auth.RoleAdmin)
		service, _ := s.tokens.Issue(0, "tcp-server", auth.RoleService)
		algNone := "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJ1aWQiOjEsInVzZXJuYW1lIjoiYWRtaW4iLCJyb2xlIjoiYWRtaW4ifQ."
		cases := map[string]string{
			"no header":        "",
			"wrong scheme":     "Token " + alice.Token,
			"garbage":          "Bearer garbage",
			"expired":          "Bearer " + expired,
			"wrong secret":     "Bearer " + wrongKey,
			"alg none":         "Bearer " + algNone,
			"service token":    "Bearer " + service,
			"tampered payload": "Bearer " + alice.Token[:len(alice.Token)-4] + "AAAA",
		}
		for name, header := range cases {
			h := map[string]string{}
			if header != "" {
				h["Authorization"] = header
			}
			code, _, body := s.raw(t, "GET", "/auth/me", h, "")
			if code != http.StatusUnauthorized || !strings.Contains(body, `"error"`) {
				t.Errorf("%s: got %d %s, want 401", name, code, body)
			}
		}
	})
	t.Run("TC-AUTH-16 responses never contain the password or its hash", func(t *testing.T) {
		_, _, reg := s.raw(t, "POST", "/auth/register", map[string]string{"Content-Type": "application/json"},
			`{"username":"carol","email":"carol@example.com","password":"Sup3rSecretPw"}`)
		_, _, login := s.raw(t, "POST", "/auth/login", map[string]string{"Content-Type": "application/json"},
			`{"username":"carol","password":"Sup3rSecretPw"}`)
		for _, body := range []string{reg, login} {
			if strings.Contains(body, "Sup3rSecretPw") || strings.Contains(body, "$2a$") || strings.Contains(strings.ToLower(body), "password") {
				t.Errorf("response leaks the password: %s", body)
			}
		}
	})
	t.Run("TC-AUTH-17 admin account exists with the admin role", func(t *testing.T) {
		var out fullAuthResp
		code := s.call(t, "POST", "/auth/login", "", map[string]string{"username": "admin", "password": "admin123"}, &out)
		if code != http.StatusOK || out.User.Role != "admin" {
			t.Fatalf("admin login: %d %+v", code, out)
		}
	})
	t.Run("TC-AUTH-18 token from HTTP is accepted by TCP, UDP and WebSocket", func(t *testing.T) {
		s.dialTCP(t, alice.Token, "laptop")
		s.dialUDP(t, alice.Token, false)
		s.joinChat(t, alice.Token, "general")
	})
}

// ======================================================================
// Manga catalog (HTTP)
// ======================================================================

func TestAcceptanceManga(t *testing.T) {
	s := startWith(t, catalog)
	alice := s.register(t, "alice")

	search := func(t *testing.T, query string) pageResp {
		t.Helper()
		var p pageResp
		if code := s.call(t, "GET", "/manga"+query, "", nil, &p); code != http.StatusOK {
			t.Fatalf("GET /manga%s: %d %s", query, code, p.Error)
		}
		return p
	}

	t.Run("TC-MANGA-01 list returns every manga sorted by title", func(t *testing.T) {
		p := search(t, "")
		want := []string{"berserk", "dead-tube", "death-note", "frieren", "fruits-basket", "nana", "one-piece"}
		if p.Total != catalogSize || !slices.Equal(ids(p.Items), want) || p.Limit != 20 || p.Offset != 0 {
			t.Fatalf("list: total %d limit %d offset %d ids %v", p.Total, p.Limit, p.Offset, ids(p.Items))
		}
	})
	t.Run("TC-MANGA-02 search by title is case-insensitive and partial", func(t *testing.T) {
		for _, q := range []string{"one%20piece", "ONE%20PIECE", "piec"} {
			if p := search(t, "?q="+q); p.Total != 1 || p.Items[0].ID != "one-piece" {
				t.Errorf("q=%s: %v", q, ids(p.Items))
			}
		}
	})
	t.Run("TC-MANGA-03 search by author", func(t *testing.T) {
		if p := search(t, "?q=miura"); p.Total != 1 || p.Items[0].ID != "berserk" {
			t.Errorf("author: %v", ids(p.Items))
		}
	})
	t.Run("TC-MANGA-04 search by id", func(t *testing.T) {
		if p := search(t, "?q=fruits-basket"); p.Total != 1 || p.Items[0].ID != "fruits-basket" {
			t.Errorf("id: %v", ids(p.Items))
		}
	})
	t.Run("TC-MANGA-05 filter by genre (case-insensitive)", func(t *testing.T) {
		if p := search(t, "?genre=ROMANCE"); !slices.Equal(ids(p.Items), []string{"fruits-basket", "nana"}) {
			t.Errorf("genre: %v", ids(p.Items))
		}
	})
	t.Run("TC-MANGA-06 filter by status", func(t *testing.T) {
		want := map[string][]string{
			"ongoing":   {"frieren", "one-piece"},
			"completed": {"death-note", "fruits-basket"},
			"hiatus":    {"berserk", "nana"},
			"cancelled": {"dead-tube"},
		}
		for st, w := range want {
			if p := search(t, "?status="+st); !slices.Equal(ids(p.Items), w) {
				t.Errorf("status %s: %v", st, ids(p.Items))
			}
		}
	})
	t.Run("TC-MANGA-07 query, genre and status combine", func(t *testing.T) {
		if p := search(t, "?genre=seinen&status=hiatus"); !slices.Equal(ids(p.Items), []string{"berserk"}) {
			t.Errorf("genre+status: %v", ids(p.Items))
		}
		if p := search(t, "?q=death&genre=shounen&status=completed"); !slices.Equal(ids(p.Items), []string{"death-note"}) {
			t.Errorf("q+genre+status: %v", ids(p.Items))
		}
	})
	t.Run("TC-MANGA-08 no match returns 200 with an empty list", func(t *testing.T) {
		code, _, body := s.raw(t, "GET", "/manga?q=zzzz-nothing", nil, "")
		if code != http.StatusOK || !strings.Contains(body, `"items":[]`) || !strings.Contains(body, `"total":0`) {
			t.Errorf("empty search: %d %s", code, body)
		}
	})
	t.Run("TC-MANGA-09 pagination with limit and offset", func(t *testing.T) {
		p1, p2, p4 := search(t, "?limit=3&offset=0"), search(t, "?limit=3&offset=3"), search(t, "?limit=3&offset=6")
		all := append(append(ids(p1.Items), ids(p2.Items)...), ids(p4.Items)...)
		if p1.Total != catalogSize || len(p1.Items) != 3 || len(p2.Items) != 3 || len(p4.Items) != 1 ||
			!slices.Equal(all, ids(search(t, "").Items)) {
			t.Errorf("pages: %v %v %v", ids(p1.Items), ids(p2.Items), ids(p4.Items))
		}
		if p := search(t, "?offset=100"); len(p.Items) != 0 || p.Total != catalogSize {
			t.Errorf("past the end: %+v", p)
		}
	})
	t.Run("TC-MANGA-10 invalid search parameters are 400", func(t *testing.T) {
		for _, q := range []string{"limit=abc", "offset=xyz", "limit=101", "limit=-1", "offset=-1", "status=finished",
			"q=" + strings.Repeat("a", 101)} {
			var p pageResp
			code := s.call(t, "GET", "/manga?"+q, "", nil, &p)
			expectStatus(t, q, code, http.StatusBadRequest, p.Error)
		}
	})
	t.Run("TC-MANGA-11 SQL injection and LIKE wildcards are treated as text", func(t *testing.T) {
		for _, q := range []string{"'%20OR%20'1'%3D'1", "one'%3B%20DROP%20TABLE%20manga%3B%20--", "%25", "_", "%5C"} {
			if p := search(t, "?q="+q); p.Total != 0 {
				t.Errorf("q=%s matched %v", q, ids(p.Items))
			}
		}
		if p := search(t, ""); p.Total != catalogSize {
			t.Errorf("catalog changed after injection attempts: %d", p.Total)
		}
	})
	t.Run("TC-MANGA-12 non-ASCII search works", func(t *testing.T) {
		if p := search(t, "?q=%E3%83%AF%E3%83%B3%E3%83%94%E3%83%BC%E3%82%B9"); p.Total != 0 {
			t.Errorf("unicode query: %+v", p)
		}
	})
	t.Run("TC-MANGA-13 details have every field", func(t *testing.T) {
		var m mangaResp
		code := s.call(t, "GET", "/manga/one-piece", "", nil, &m)
		if code != http.StatusOK || m.Title != "One Piece" || m.Author != "Oda Eiichiro" || len(m.Genres) != 3 ||
			m.Status != "ongoing" || m.TotalChapters != 1100 || m.Description == "" || m.MyEntry != nil {
			t.Fatalf("details: %d %+v", code, m)
		}
	})
	t.Run("TC-MANGA-14 unknown manga is 404", func(t *testing.T) {
		for _, id := range []string{"nope", "ONE-PIECE", "one-piece%27%20OR%201%3D1"} {
			var m mangaResp
			code := s.call(t, "GET", "/manga/"+id, "", nil, &m)
			expectStatus(t, id, code, http.StatusNotFound, m.Error)
		}
	})
	t.Run("TC-MANGA-15 details include my progress when logged in", func(t *testing.T) {
		s.call(t, "POST", "/users/library", alice, map[string]any{"manga_id": "berserk", "status": "reading", "current_chapter": 40}, nil)
		var m mangaResp
		s.call(t, "GET", "/manga/berserk", alice, nil, &m)
		if m.MyEntry == nil || m.MyEntry.CurrentChapter != 40 || m.MyEntry.Status != "reading" {
			t.Errorf("with token: %+v", m.MyEntry)
		}
		m = mangaResp{}
		s.call(t, "GET", "/manga/berserk", "", nil, &m)
		if m.MyEntry != nil {
			t.Errorf("without token: %+v", m.MyEntry)
		}
		m = mangaResp{}
		s.call(t, "GET", "/manga/nana", alice, nil, &m)
		if m.MyEntry != nil {
			t.Errorf("manga not in library: %+v", m.MyEntry)
		}
	})
	t.Run("TC-MANGA-16 an invalid token on a public endpoint is ignored", func(t *testing.T) {
		var m mangaResp
		if code := s.call(t, "GET", "/manga/berserk", "garbage", nil, &m); code != http.StatusOK || m.MyEntry != nil {
			t.Errorf("got %d %+v", code, m)
		}
	})
}

// ======================================================================
// Library and progress (HTTP)
// ======================================================================

func TestAcceptanceLibrary(t *testing.T) {
	s := startWith(t, catalog)
	alice := s.register(t, "alice")
	bob := s.register(t, "bob")

	add := func(t *testing.T, token string, body map[string]any) (int, entryResp) {
		t.Helper()
		var e entryResp
		return s.call(t, "POST", "/users/library", token, body, &e), e
	}
	update := func(t *testing.T, token string, body map[string]any) (int, entryResp) {
		t.Helper()
		var e entryResp
		return s.call(t, "PUT", "/users/progress", token, body, &e), e
	}
	entry := func(t *testing.T, id string) *entryResp {
		t.Helper()
		var lib libResp
		s.call(t, "GET", "/users/library", alice, nil, &lib)
		for _, e := range lib.Items {
			if e.MangaID == id {
				return &e
			}
		}
		return nil
	}

	t.Run("TC-LIB-01 add with defaults: plan_to_read, chapter 0", func(t *testing.T) {
		code, e := add(t, alice, map[string]any{"manga_id": "one-piece"})
		if code != http.StatusCreated || e.Status != "plan_to_read" || e.CurrentChapter != 0 || e.MangaTitle != "One Piece" ||
			e.TotalChapters != 1100 || e.UpdatedAt == 0 {
			t.Fatalf("add: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-02 add with status, chapter and rating", func(t *testing.T) {
		code, e := add(t, alice, map[string]any{"manga_id": "berserk", "status": "reading", "current_chapter": 50, "rating": 8})
		if code != http.StatusCreated || e.Status != "reading" || e.CurrentChapter != 50 || e.Rating != 8 {
			t.Fatalf("add: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-03 status spellings are normalized", func(t *testing.T) {
		for id, st := range map[string]string{"fruits-basket": "plan-to-read", "nana": "On-Hold", "dead-tube": "DROPPED"} {
			code, e := add(t, alice, map[string]any{"manga_id": id, "status": st})
			want := strings.ReplaceAll(strings.ToLower(st), "-", "_")
			if code != http.StatusCreated || e.Status != want {
				t.Errorf("%s as %s: %d %+v", id, st, code, e)
			}
		}
	})
	t.Run("TC-LIB-04 adding a finished series as completed sets the last chapter", func(t *testing.T) {
		code, e := add(t, alice, map[string]any{"manga_id": "death-note", "status": "completed", "rating": 10})
		if code != http.StatusCreated || e.CurrentChapter != 108 || e.Status != "completed" {
			t.Fatalf("add completed: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-05 adding the same manga twice is 409", func(t *testing.T) {
		code, e := add(t, alice, map[string]any{"manga_id": "one-piece", "status": "reading"})
		expectStatus(t, "duplicate", code, http.StatusConflict, e.Error)
	})
	t.Run("TC-LIB-06 adding an unknown manga is 404", func(t *testing.T) {
		code, e := add(t, alice, map[string]any{"manga_id": "no-such-manga"})
		expectStatus(t, "unknown manga", code, http.StatusNotFound, e.Error)
	})
	t.Run("TC-LIB-07 invalid add requests are 400", func(t *testing.T) {
		cases := map[string]map[string]any{
			"missing manga_id": {"status": "reading"},
			"bad status":       {"manga_id": "frieren", "status": "finished"},
			"chapter too high": {"manga_id": "frieren", "current_chapter": 100001},
			"negative chapter": {"manga_id": "frieren", "current_chapter": -1},
			"rating 11":        {"manga_id": "frieren", "rating": 11},
			"rating -1":        {"manga_id": "frieren", "rating": -1},
			"chapter as text":  {"manga_id": "frieren", "current_chapter": "ten"},
		}
		for name, body := range cases {
			code, e := add(t, alice, body)
			expectStatus(t, name, code, http.StatusBadRequest, e.Error)
		}
		if entry(t, "frieren") != nil {
			t.Error("a rejected request added frieren")
		}
	})
	t.Run("TC-LIB-08 unknown chapter count allows any chapter up to 100000", func(t *testing.T) {
		code, e := add(t, alice, map[string]any{"manga_id": "frieren", "status": "reading", "current_chapter": 500})
		if code != http.StatusCreated || e.CurrentChapter != 500 {
			t.Fatalf("frieren: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-09 list returns every entry with a total", func(t *testing.T) {
		var lib libResp
		code := s.call(t, "GET", "/users/library", alice, nil, &lib)
		if code != http.StatusOK || lib.Total != 7 || len(lib.Items) != 7 {
			t.Fatalf("library: %d total %d items %d", code, lib.Total, len(lib.Items))
		}
		for _, e := range lib.Items {
			if e.MangaTitle == "" || e.UpdatedAt == 0 {
				t.Errorf("incomplete entry %+v", e)
			}
		}
	})
	t.Run("TC-LIB-10 list filtered by status", func(t *testing.T) {
		var lib libResp
		s.call(t, "GET", "/users/library?status=reading", alice, nil, &lib)
		var got []string
		for _, e := range lib.Items {
			got = append(got, e.MangaID)
		}
		slices.Sort(got)
		if !slices.Equal(got, []string{"berserk", "frieren"}) {
			t.Errorf("reading: %v", got)
		}
		lib = libResp{}
		code := s.call(t, "GET", "/users/library?status=bogus", alice, nil, &lib)
		expectStatus(t, "bad status filter", code, http.StatusBadRequest, lib.Error)
	})
	t.Run("TC-LIB-11 progress update on a planned manga moves it to reading", func(t *testing.T) {
		code, e := update(t, alice, map[string]any{"manga_id": "one-piece", "current_chapter": 10})
		if code != http.StatusOK || e.CurrentChapter != 10 || e.Status != "reading" {
			t.Fatalf("update: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-12 reaching the last chapter of a finished series completes it", func(t *testing.T) {
		code, e := update(t, alice, map[string]any{"manga_id": "fruits-basket", "current_chapter": 136})
		if code != http.StatusOK || e.Status != "completed" {
			t.Fatalf("update: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-13 updating only the rating keeps chapter and status", func(t *testing.T) {
		code, e := update(t, alice, map[string]any{"manga_id": "berserk", "rating": 9})
		if code != http.StatusOK || e.Rating != 9 || e.CurrentChapter != 50 || e.Status != "reading" {
			t.Fatalf("rating: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-14 updating only the status keeps chapter and rating", func(t *testing.T) {
		code, e := update(t, alice, map[string]any{"manga_id": "berserk", "status": "on-hold"})
		if code != http.StatusOK || e.Status != "on_hold" || e.CurrentChapter != 50 || e.Rating != 9 {
			t.Fatalf("status: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-15 invalid updates are 400 and change nothing", func(t *testing.T) {
		cases := map[string]map[string]any{
			"nothing to update": {"manga_id": "one-piece"},
			"missing manga_id":  {"current_chapter": 5},
			"chapter too high":  {"manga_id": "one-piece", "current_chapter": 1101},
			"negative chapter":  {"manga_id": "one-piece", "current_chapter": -5},
			"bad status":        {"manga_id": "one-piece", "status": "finished"},
			"rating 11":         {"manga_id": "one-piece", "rating": 11},
		}
		for name, body := range cases {
			code, e := update(t, alice, body)
			expectStatus(t, name, code, http.StatusBadRequest, e.Error)
		}
		if e := entry(t, "one-piece"); e == nil || e.CurrentChapter != 10 || e.Status != "reading" || e.Rating != 0 {
			t.Errorf("entry changed: %+v", e)
		}
		_, e := update(t, alice, map[string]any{"manga_id": "one-piece", "current_chapter": 1101})
		if !strings.Contains(e.Error, "out of range") || !strings.Contains(e.Error, "0-1100") {
			t.Errorf("range error should name the valid range: %q", e.Error)
		}
	})
	t.Run("TC-LIB-16 updating a manga that is not in the library is 404", func(t *testing.T) {
		code, e := update(t, bob, map[string]any{"manga_id": "one-piece", "current_chapter": 1})
		expectStatus(t, "not in library", code, http.StatusNotFound, e.Error)
	})
	t.Run("TC-LIB-17 remove is 204, removing again is 404", func(t *testing.T) {
		if code := s.call(t, "DELETE", "/users/library/nana", alice, nil, nil); code != http.StatusNoContent {
			t.Fatalf("remove: %d", code)
		}
		if entry(t, "nana") != nil {
			t.Error("nana is still in the library")
		}
		var e entryResp
		code := s.call(t, "DELETE", "/users/library/nana", alice, nil, &e)
		expectStatus(t, "remove again", code, http.StatusNotFound, e.Error)
	})
	t.Run("TC-LIB-18 a removed manga can be added again", func(t *testing.T) {
		if code, e := add(t, alice, map[string]any{"manga_id": "nana"}); code != http.StatusCreated {
			t.Fatalf("re-add: %d %+v", code, e)
		}
	})
	t.Run("TC-LIB-19 users only see and change their own library", func(t *testing.T) {
		var lib libResp
		s.call(t, "GET", "/users/library", bob, nil, &lib)
		if lib.Total != 0 {
			t.Errorf("bob sees %d entries", lib.Total)
		}
		var e entryResp
		code := s.call(t, "DELETE", "/users/library/one-piece", bob, nil, &e)
		expectStatus(t, "bob deletes alice's entry", code, http.StatusNotFound, e.Error)
		if entry(t, "one-piece") == nil {
			t.Error("bob removed alice's entry")
		}
		if code, _ := add(t, bob, map[string]any{"manga_id": "one-piece", "current_chapter": 3}); code != http.StatusCreated {
			t.Errorf("bob cannot add a manga alice has: %d", code)
		}
		if e := entry(t, "one-piece"); e.CurrentChapter != 10 {
			t.Errorf("bob's add changed alice's progress: %+v", e)
		}
	})
	t.Run("TC-LIB-20 library endpoints need a token", func(t *testing.T) {
		for _, r := range []struct{ method, path string }{
			{"GET", "/users/library"}, {"POST", "/users/library"}, {"PUT", "/users/progress"}, {"DELETE", "/users/library/one-piece"},
		} {
			var e entryResp
			code := s.call(t, r.method, r.path, "", map[string]any{"manga_id": "one-piece", "current_chapter": 1}, &e)
			expectStatus(t, r.method+" "+r.path, code, http.StatusUnauthorized, e.Error)
		}
	})
}

// ======================================================================
// Admin chapter release (HTTP → gRPC → UDP / chat)
// ======================================================================

func TestAcceptanceAdmin(t *testing.T) {
	s := startWith(t, catalog)
	admin := s.adminToken(t)
	alice := s.register(t, "alice")

	t.Run("TC-ADMIN-01 a normal user cannot release chapters (403)", func(t *testing.T) {
		var m mangaResp
		code := s.call(t, "POST", "/manga/one-piece/release", alice, nil, &m)
		expectStatus(t, "user release", code, http.StatusForbidden, m.Error)
	})
	t.Run("TC-ADMIN-02 release without a token is 401", func(t *testing.T) {
		var m mangaResp
		code := s.call(t, "POST", "/manga/one-piece/release", "", nil, &m)
		expectStatus(t, "anonymous release", code, http.StatusUnauthorized, m.Error)
	})
	t.Run("TC-ADMIN-03 releasing an unknown manga is 404", func(t *testing.T) {
		var m mangaResp
		code := s.call(t, "POST", "/manga/nope/release", admin, nil, &m)
		expectStatus(t, "unknown manga", code, http.StatusNotFound, m.Error)
	})
	t.Run("TC-ADMIN-04 completed and cancelled series get no chapters (422)", func(t *testing.T) {
		for _, id := range []string{"death-note", "dead-tube"} {
			var m mangaResp
			code := s.call(t, "POST", "/manga/"+id+"/release", admin, nil, &m)
			expectStatus(t, id, code, http.StatusUnprocessableEntity, m.Error)
		}
	})
	t.Run("TC-ADMIN-05 release adds one chapter and is stored", func(t *testing.T) {
		var m mangaResp
		if code := s.call(t, "POST", "/manga/one-piece/release", admin, nil, &m); code != http.StatusOK || m.TotalChapters != 1101 {
			t.Fatalf("release: %d %+v", code, m)
		}
		m = mangaResp{}
		if s.call(t, "GET", "/manga/one-piece", "", nil, &m); m.TotalChapters != 1101 {
			t.Fatalf("not stored: %+v", m)
		}
		if code := s.call(t, "POST", "/manga/berserk/release", admin, nil, &m); code != http.StatusOK || m.TotalChapters != 375 {
			t.Errorf("hiatus release: %d %+v", code, m)
		}
	})
	t.Run("TC-ADMIN-06 a released chapter can be read", func(t *testing.T) {
		s.call(t, "POST", "/users/library", alice, map[string]any{"manga_id": "one-piece"}, nil)
		var e entryResp
		if code := s.call(t, "PUT", "/users/progress", alice, map[string]any{"manga_id": "one-piece", "current_chapter": 1101}, &e); code != http.StatusOK {
			t.Fatalf("read new chapter: %d %+v", code, e)
		}
	})
}

// ======================================================================
// TCP progress sync
// ======================================================================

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
	t.Run("TC-TCP-08 a progress update reaches every device of the user, sender included", func(t *testing.T) {
		laptop, _ := s.dialTCP(t, alice.Token, "laptop")
		phone, _ := s.dialTCP(t, alice.Token, "phone")
		bobDesk, _ := s.dialTCP(t, bob, "desk")
		phone.send(t, models.SyncRequest{Type: models.SyncProgress, MangaID: "one-piece", Chapter: ptr(int32(42))})
		for _, dev := range []*tcpClient{laptop, phone} {
			var u models.ProgressUpdate
			dev.next(t, models.SyncProgress, &u)
			if u.MangaID != "one-piece" || u.Chapter != 42 || u.Source != "tcp:phone" || u.Username != "alice" ||
				u.UserID != alice.User.ID || u.MangaTitle != "One Piece" || u.TotalChapters != 1100 || u.Timestamp == 0 {
				t.Fatalf("update %+v", u)
			}
		}
		bobDesk.expectSilence(t)
	})
	t.Run("TC-TCP-09 progress with a status", func(t *testing.T) {
		c, _ := s.dialTCP(t, alice.Token, "laptop")
		c.send(t, models.SyncRequest{Type: models.SyncProgress, MangaID: "death-note", Chapter: ptr(int32(108)), Status: "completed"})
		var u models.ProgressUpdate
		c.next(t, models.SyncProgress, &u)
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
	t.Run("TC-TCP-11 updates from HTTP and gRPC reach TCP devices", func(t *testing.T) {
		c, _ := s.dialTCP(t, alice.Token, "laptop")
		s.call(t, "PUT", "/users/progress", alice.Token, map[string]any{"manga_id": "one-piece", "current_chapter": 100}, nil)
		var u models.ProgressUpdate
		c.next(t, models.SyncProgress, &u)
		if u.Chapter != 100 || u.Source != "http:e2e" {
			t.Fatalf("from HTTP: %+v", u)
		}
		ctx := coreclient.WithToken(context.Background(), alice.Token)
		if _, err := s.core.Library.UpdateProgress(ctx, &pb.UpdateProgressRequest{MangaId: "one-piece", CurrentChapter: ptr(int32(101)), Source: "grpc:test"}); err != nil {
			t.Fatal(err)
		}
		c.next(t, models.SyncProgress, &u)
		if u.Chapter != 101 || u.Source != "grpc:test" {
			t.Fatalf("from gRPC: %+v", u)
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
	t.Run("TC-TCP-13 ten devices of one user all receive the update", func(t *testing.T) {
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
			var u models.ProgressUpdate
			c.next(t, models.SyncProgress, &u)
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
			for _, c := range []*tcpClient{p.a, p.b} {
				var u models.ProgressUpdate
				c.next(t, models.SyncProgress, &u)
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

// ======================================================================
// UDP notifications
// ======================================================================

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
	t.Run("TC-UDP-02 registration with a bad token is refused", func(t *testing.T) {
		service, _ := s.tokens.Issue(0, "svc", auth.RoleService)
		for _, tok := range []string{"", "garbage", service} {
			r := reply(t, s.rawUDP(t), models.NotifyRequest{Type: models.NotifyRegister, Token: tok})
			if r.Type != models.NotifyError || !strings.Contains(r.Message, "registration failed") {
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
	t.Run("TC-UDP-04 test before registering asks to register", func(t *testing.T) {
		if r := reply(t, s.rawUDP(t), models.NotifyRequest{Type: models.NotifyTest}); r.Type != models.NotifyError || !strings.Contains(r.Message, "register") {
			t.Fatalf("got %+v", r)
		}
	})
	t.Run("TC-UDP-05 registration confirms the user and the scope", func(t *testing.T) {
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

// ======================================================================
// WebSocket chat
// ======================================================================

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

// ======================================================================
// gRPC
// ======================================================================

func TestAcceptanceGRPC(t *testing.T) {
	s := startWith(t, catalog)
	alice := s.register(t, "alice")
	ctx := context.Background()
	aliceCtx := coreclient.WithToken(ctx, alice)

	code := func(err error) codes.Code { return status.Code(err) }

	t.Run("TC-GRPC-01 health check reports SERVING", func(t *testing.T) {
		if err := s.core.Ping(ctx); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("TC-GRPC-02 GetManga and SearchManga need no token", func(t *testing.T) {
		m, err := s.core.Manga.GetManga(ctx, &pb.GetMangaRequest{Id: "one-piece"})
		if err != nil || m.Title != "One Piece" {
			t.Fatalf("get: %v %v", err, m)
		}
		r, err := s.core.Manga.SearchManga(ctx, &pb.SearchMangaRequest{Query: "yazawa"})
		if err != nil || r.Total != 1 || r.Items[0].Id != "nana" {
			t.Fatalf("search: %v %v", err, r)
		}
	})
	t.Run("TC-GRPC-03 status codes: NotFound, InvalidArgument", func(t *testing.T) {
		if _, err := s.core.Manga.GetManga(ctx, &pb.GetMangaRequest{Id: "nope"}); code(err) != codes.NotFound {
			t.Errorf("unknown manga: %v", err)
		}
		if _, err := s.core.Manga.GetManga(ctx, &pb.GetMangaRequest{}); code(err) != codes.InvalidArgument {
			t.Errorf("empty id: %v", err)
		}
		if _, err := s.core.Manga.SearchManga(ctx, &pb.SearchMangaRequest{Limit: 1000}); code(err) != codes.InvalidArgument {
			t.Errorf("limit 1000: %v", err)
		}
	})
	t.Run("TC-GRPC-04 library methods need a token (Unauthenticated)", func(t *testing.T) {
		if _, err := s.core.Library.GetLibrary(ctx, &pb.GetLibraryRequest{}); code(err) != codes.Unauthenticated {
			t.Errorf("no token: %v", err)
		}
		if _, err := s.core.Library.GetLibrary(coreclient.WithToken(ctx, "garbage"), &pb.GetLibraryRequest{}); code(err) != codes.Unauthenticated {
			t.Errorf("bad token: %v", err)
		}
	})
	t.Run("TC-GRPC-05 an HTTP login token works over gRPC", func(t *testing.T) {
		e, err := s.core.Library.AddToLibrary(aliceCtx, &pb.AddToLibraryRequest{MangaId: "one-piece", Status: "reading"})
		if err != nil || e.MangaTitle != "One Piece" {
			t.Fatalf("add: %v %v", err, e)
		}
		if _, err := s.core.Library.AddToLibrary(aliceCtx, &pb.AddToLibraryRequest{MangaId: "one-piece"}); code(err) != codes.AlreadyExists {
			t.Errorf("duplicate: %v", err)
		}
	})
	t.Run("TC-GRPC-06 gRPC progress update is visible over HTTP", func(t *testing.T) {
		if _, err := s.core.Library.UpdateProgress(aliceCtx, &pb.UpdateProgressRequest{MangaId: "one-piece", CurrentChapter: ptr(int32(77))}); err != nil {
			t.Fatal(err)
		}
		var lib libResp
		s.call(t, "GET", "/users/library", alice, nil, &lib)
		if len(lib.Items) != 1 || lib.Items[0].CurrentChapter != 77 {
			t.Fatalf("library %+v", lib)
		}
		if _, err := s.core.Library.UpdateProgress(aliceCtx, &pb.UpdateProgressRequest{MangaId: "one-piece", CurrentChapter: ptr(int32(9999))}); code(err) != codes.InvalidArgument {
			t.Errorf("out of range: %v", err)
		}
	})
	t.Run("TC-GRPC-07 users cannot release chapters or open the event stream (PermissionDenied)", func(t *testing.T) {
		if _, err := s.core.Manga.ReleaseChapter(aliceCtx, &pb.ReleaseChapterRequest{MangaId: "one-piece"}); code(err) != codes.PermissionDenied {
			t.Errorf("release: %v", err)
		}
		cctx, cancel := context.WithTimeout(aliceCtx, 3*time.Second)
		defer cancel()
		stream, err := s.core.Events.Subscribe(cctx, &pb.SubscribeRequest{Subscriber: "alice"})
		if err == nil {
			_, err = stream.Recv()
		}
		if code(err) != codes.PermissionDenied {
			t.Errorf("subscribe: %v", err)
		}
	})
	t.Run("TC-GRPC-08 remove over gRPC", func(t *testing.T) {
		if _, err := s.core.Library.RemoveFromLibrary(aliceCtx, &pb.RemoveFromLibraryRequest{MangaId: "one-piece"}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.core.Library.RemoveFromLibrary(aliceCtx, &pb.RemoveFromLibraryRequest{MangaId: "one-piece"}); code(err) != codes.NotFound {
			t.Errorf("remove again: %v", err)
		}
	})
}

// ======================================================================
// HTTP server behaviour
// ======================================================================

func TestAcceptanceHTTPServer(t *testing.T) {
	s := startWith(t, catalog)

	t.Run("TC-HTTP-01 health reports ok", func(t *testing.T) {
		var h map[string]any
		if code := s.call(t, "GET", "/health", "", nil, &h); code != http.StatusOK || h["status"] != "ok" || h["core"] != "ok" {
			t.Fatalf("health: %d %v", code, h)
		}
	})
	t.Run("TC-HTTP-02 responses are JSON", func(t *testing.T) {
		for _, path := range []string{"/manga", "/manga/nope", "/health"} {
			if _, h, _ := s.raw(t, "GET", path, nil, ""); !strings.HasPrefix(h.Get("Content-Type"), "application/json") {
				t.Errorf("%s: Content-Type %q", path, h.Get("Content-Type"))
			}
		}
	})
	t.Run("TC-HTTP-03 CORS headers and preflight", func(t *testing.T) {
		_, h, _ := s.raw(t, "GET", "/manga", map[string]string{"Origin": "http://example.com"}, "")
		if h.Get("Access-Control-Allow-Origin") != "*" {
			t.Errorf("Allow-Origin %q", h.Get("Access-Control-Allow-Origin"))
		}
		code, h, _ := s.raw(t, "OPTIONS", "/users/library", map[string]string{"Origin": "http://example.com", "Access-Control-Request-Method": "POST"}, "")
		if code != http.StatusNoContent || !strings.Contains(h.Get("Access-Control-Allow-Headers"), "Authorization") {
			t.Errorf("preflight: %d %v", code, h)
		}
	})
	t.Run("TC-HTTP-04 unknown routes are 404 with a JSON error", func(t *testing.T) {
		for _, r := range []struct{ method, path string }{{"GET", "/nope"}, {"DELETE", "/manga"}, {"GET", "/users"}} {
			code, _, body := s.raw(t, r.method, r.path, nil, "")
			if (code != http.StatusNotFound && code != http.StatusMethodNotAllowed) || !strings.Contains(body, `"error"`) {
				t.Errorf("%s %s: %d %s", r.method, r.path, code, body)
			}
		}
	})
	t.Run("TC-HTTP-05 web UI is served", func(t *testing.T) {
		code, h, body := s.raw(t, "GET", "/ui/", nil, "")
		if code != http.StatusOK || !strings.Contains(h.Get("Content-Type"), "text/html") || !strings.Contains(strings.ToLower(body), "<html") {
			t.Errorf("ui: %d %s", code, h.Get("Content-Type"))
		}
		if code, h, _ := s.raw(t, "GET", "/", nil, ""); code != http.StatusFound || h.Get("Location") != "/ui/" {
			t.Errorf("root redirect: %d %q", code, h.Get("Location"))
		}
	})
	t.Run("TC-HTTP-06 request bodies over 64 KB are refused", func(t *testing.T) {
		body := `{"username":"big","password":"secret123","email":"` + strings.Repeat("a", 70<<10) + `@example.com"}`
		code, _, resp := s.raw(t, "POST", "/auth/register", map[string]string{"Content-Type": "application/json"}, body)
		if code != http.StatusBadRequest || !strings.Contains(resp, `"error"`) {
			t.Errorf("big body: %d %s", code, resp)
		}
	})
	t.Run("TC-HTTP-07 health counts chat users", func(t *testing.T) {
		s.joinChat(t, s.register(t, "chatter"), "general")
		var h struct {
			ChatUsers int `json:"chat_users"`
		}
		s.call(t, "GET", "/health", "", nil, &h)
		if h.ChatUsers != 1 {
			t.Errorf("chat_users = %d", h.ChatUsers)
		}
	})
}

// ======================================================================
// Concurrency
// ======================================================================

func TestAcceptanceConcurrency(t *testing.T) {
	s := startWith(t, catalog)

	t.Run("TC-CONC-01 20 users register at the same time", func(t *testing.T) {
		var wg sync.WaitGroup
		var mu sync.Mutex
		seen := map[int64]bool{}
		for i := range 20 {
			wg.Go(func() {
				var out fullAuthResp
				code, err := s.do("POST", "/auth/register", "", map[string]string{"username": fmt.Sprintf("user%02d", i), "password": "secret123"}, &out)
				if err != nil || code != http.StatusCreated {
					t.Errorf("user%02d: %d %v %s", i, code, err, out.Error)
					return
				}
				mu.Lock()
				seen[out.User.ID] = true
				mu.Unlock()
			})
		}
		wg.Wait()
		if len(seen) != 20 {
			t.Errorf("%d distinct user ids, want 20", len(seen))
		}
	})
	t.Run("TC-CONC-02 the same username registered 10 times at once succeeds once", func(t *testing.T) {
		var wg sync.WaitGroup
		var mu sync.Mutex
		codesSeen := map[int]int{}
		for range 10 {
			wg.Go(func() {
				code, err := s.do("POST", "/auth/register", "", map[string]string{"username": "racer", "password": "secret123"}, nil)
				if err != nil {
					t.Error(err)
				}
				mu.Lock()
				codesSeen[code]++
				mu.Unlock()
			})
		}
		wg.Wait()
		if codesSeen[http.StatusCreated] != 1 || codesSeen[http.StatusConflict] != 9 {
			t.Errorf("status codes %v, want one 201 and nine 409", codesSeen)
		}
	})
	t.Run("TC-CONC-03 50 parallel progress updates all succeed", func(t *testing.T) {
		tok := s.register(t, "busy")
		s.call(t, "POST", "/users/library", tok, map[string]any{"manga_id": "one-piece"}, nil)
		var wg sync.WaitGroup
		for i := range 50 {
			wg.Go(func() {
				var e entryResp
				code, err := s.do("PUT", "/users/progress", tok, map[string]any{"manga_id": "one-piece", "current_chapter": i + 1}, &e)
				if err != nil || code != http.StatusOK {
					t.Errorf("update %d: %d %v %s", i, code, err, e.Error)
				}
			})
		}
		wg.Wait()
		var lib libResp
		s.call(t, "GET", "/users/library", tok, nil, &lib)
		if len(lib.Items) != 1 || lib.Items[0].CurrentChapter < 1 || lib.Items[0].CurrentChapter > 50 {
			t.Errorf("final state %+v", lib.Items)
		}
	})
	t.Run("TC-CONC-04 100 parallel searches", func(t *testing.T) {
		var wg sync.WaitGroup
		for range 100 {
			wg.Go(func() {
				var p pageResp
				if code, err := s.do("GET", "/manga?q=e", "", nil, &p); err != nil || code != http.StatusOK || p.Total == 0 {
					t.Errorf("search: %d %v", code, err)
				}
			})
		}
		wg.Wait()
	})
	t.Run("TC-CONC-05 a message reaches 20 chat users", func(t *testing.T) {
		var conns []*gws.Conn
		for i := range 20 {
			c, _ := s.joinChat(t, s.register(t, fmt.Sprintf("chat%02d", i)), "one-piece")
			conns = append(conns, c)
		}
		conns[0].WriteJSON(models.ChatRequest{Type: models.ChatSend, Message: "hello all"})
		for i, c := range conns {
			if msg := readUntil(t, c, models.ChatSend); msg.Message != "hello all" {
				t.Fatalf("user %d: %+v", i, msg)
			}
		}
	})
}

// ======================================================================
// Failure handling: shutdown, core down, restart
// ======================================================================

func TestAcceptanceGracefulShutdown(t *testing.T) {
	s := startWith(t, catalog)
	alice := s.register(t, "alice")
	tcpConn, _ := s.dialTCP(t, alice, "laptop")
	ws, _ := s.joinChat(t, alice, "general")

	s.stop()

	t.Run("TC-FAIL-01 TCP clients receive bye before the server closes", func(t *testing.T) {
		var r models.Reply
		tcpConn.next(t, models.SyncBye, &r)
		if r.Message == "" {
			t.Errorf("bye without a reason: %+v", r)
		}
		tcpConn.expectClosed(t)
	})
	t.Run("TC-FAIL-02 chat clients receive a close frame", func(t *testing.T) {
		ws.SetReadDeadline(time.Now().Add(3 * time.Second))
		for {
			var m models.ChatMessage
			err := ws.ReadJSON(&m)
			if err == nil {
				continue
			}
			if !gws.IsCloseError(err, gws.CloseNormalClosure) {
				t.Errorf("expected a normal close frame, got %v", err)
			}
			break
		}
	})
	t.Run("TC-FAIL-03 ports are released after shutdown", func(t *testing.T) {
		if conn, err := net.DialTimeout("tcp", s.tcpAddr, time.Second); err == nil {
			conn.Close()
			t.Error("TCP server still accepts connections")
		}
		if _, err := http.Get(s.httpURL + "/health"); err == nil {
			t.Error("HTTP server still answers")
		}
	})
}

func TestAcceptanceCoreUnavailable(t *testing.T) {
	dead := listen(t)
	deadAddr := dead.Addr().String()
	dead.Close()
	client, err := coreclient.Dial(deadAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	tokens := auth.NewTokenManager("e2e-secret", time.Hour)
	log := quietLog()
	httpLis := listen(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		api.New(client, tokens, websocket.NewHub(log), log).Serve(ctx, httpLis)
		close(done)
	}()
	t.Cleanup(func() { cancel(); <-done })
	s := &system{httpURL: "http://" + httpLis.Addr().String(), tokens: tokens}
	tok, _ := tokens.Issue(5, "alice", auth.RoleUser)

	t.Run("TC-FAIL-04 health reports the core as unavailable (503)", func(t *testing.T) {
		var h map[string]any
		if code := s.call(t, "GET", "/health", "", nil, &h); code != http.StatusServiceUnavailable || h["status"] != "degraded" || h["core"] != "unavailable" {
			t.Fatalf("health: %d %v", code, h)
		}
	})
	t.Run("TC-FAIL-05 requests get 503 with a clear message, not a crash", func(t *testing.T) {
		for _, r := range []struct {
			method, path, token string
			body                any
		}{
			{"GET", "/manga", "", nil},
			{"POST", "/auth/login", "", map[string]string{"username": "alice", "password": "secret123"}},
			{"GET", "/users/library", tok, nil},
		} {
			var e entryResp
			code := s.call(t, r.method, r.path, r.token, r.body, &e)
			expectStatus(t, r.method+" "+r.path, code, http.StatusServiceUnavailable, e.Error)
		}
	})
	t.Run("TC-FAIL-06 token checks still work without the core", func(t *testing.T) {
		var me map[string]any
		if code := s.call(t, "GET", "/auth/me", tok, nil, &me); code != http.StatusOK {
			t.Errorf("/auth/me: %d", code)
		}
	})
}

// startCore runs only the gRPC core on the database in dir.
func startCore(t *testing.T, dir string) (*coreclient.Client, func()) {
	t.Helper()
	db, err := database.Open(filepath.Join(dir, "persist.db"))
	if err != nil {
		t.Fatal(err)
	}
	svc := core.New(db, auth.NewTokenManager("e2e-secret", time.Hour), quietLog())
	if err := svc.Bootstrap(context.Background(), dir, "admin", "admin123"); err != nil {
		t.Fatal(err)
	}
	lis := listen(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { svc.Serve(ctx, lis); close(done) }()
	client, err := coreclient.Dial(lis.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	stop := sync.OnceFunc(func() { client.Close(); cancel(); <-done; db.Close() })
	t.Cleanup(stop)
	return client, stop
}

func TestAcceptancePersistence(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "manga.json"), []byte(catalog), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	c, stop := startCore(t, dir)
	reg, err := c.Auth.Register(ctx, &pb.RegisterRequest{Username: "alice", Password: "secret123"})
	if err != nil {
		t.Fatal(err)
	}
	aliceCtx := coreclient.WithToken(ctx, reg.Token)
	c.Library.AddToLibrary(aliceCtx, &pb.AddToLibraryRequest{MangaId: "one-piece", Status: "reading", CurrentChapter: 321, Rating: 7})
	adm, _ := c.Auth.Login(ctx, &pb.LoginRequest{Username: "admin", Password: "admin123"})
	if _, err := c.Manga.ReleaseChapter(coreclient.WithToken(ctx, adm.Token), &pb.ReleaseChapterRequest{MangaId: "one-piece"}); err != nil {
		t.Fatal(err)
	}
	stop()

	c, _ = startCore(t, dir)

	t.Run("TC-FAIL-07 accounts survive a restart", func(t *testing.T) {
		login, err := c.Auth.Login(ctx, &pb.LoginRequest{Username: "alice", Password: "secret123"})
		if err != nil || login.User.Id != reg.User.Id {
			t.Fatalf("login after restart: %v %v", err, login)
		}
		if _, err := c.Auth.Register(ctx, &pb.RegisterRequest{Username: "alice", Password: "secret123"}); status.Code(err) != codes.AlreadyExists {
			t.Errorf("re-register: %v", err)
		}
	})
	t.Run("TC-FAIL-08 library and progress survive a restart", func(t *testing.T) {
		lib, err := c.Library.GetLibrary(coreclient.WithToken(ctx, reg.Token), &pb.GetLibraryRequest{})
		if err != nil || len(lib.Items) != 1 || lib.Items[0].CurrentChapter != 321 || lib.Items[0].Rating != 7 {
			t.Fatalf("library after restart: %v %v", err, lib)
		}
	})
	t.Run("TC-FAIL-09 released chapters are not reset by the seed files", func(t *testing.T) {
		m, err := c.Manga.GetManga(ctx, &pb.GetMangaRequest{Id: "one-piece"})
		if err != nil || m.TotalChapters != 1101 {
			t.Fatalf("one-piece after restart: %v %v", err, m)
		}
		r, _ := c.Manga.SearchManga(ctx, &pb.SearchMangaRequest{})
		if r.Total != catalogSize {
			t.Errorf("catalog has %d manga after restart, want %d (no duplicates)", r.Total, catalogSize)
		}
	})
	t.Run("TC-FAIL-10 the admin account is not duplicated or reset", func(t *testing.T) {
		if _, err := c.Auth.Login(ctx, &pb.LoginRequest{Username: "admin", Password: "admin123"}); err != nil {
			t.Fatal(err)
		}
	})
}
