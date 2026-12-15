package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"mangahub/backend/auth"
	catalogsvc "mangahub/backend/catalog"
	"mangahub/backend/core"
	"mangahub/backend/httpserver"
	"mangahub/backend/httpserver/websocket"
	"mangahub/backend/tcp"
	"mangahub/backend/udp"
	"mangahub/pkg/grpcclient"
)

const seed = `[
 {"id":"one-piece","title":"One Piece","author":"Oda Eiichiro","genres":["Action","Shounen"],"status":"ongoing","total_chapters":1100,"description":"Pirates."},
 {"id":"death-note","title":"Death Note","author":"Ohba Tsugumi","genres":["Mystery","Shounen"],"status":"completed","total_chapters":108,"description":"A notebook."}
]`

// catalogTimeout is the backend's deadline for catalog calls in the tests.
const catalogTimeout = time.Second

// system is a running MangaHub: the Catalog Service and the backend (HTTP,
// WebSocket, TCP and UDP), each on a random local port, as in production but
// inside the test process.
type system struct {
	httpURL     string
	tcpAddr     string
	udpAddr     string
	wsURL       string
	catalogAddr string
	tokens      *auth.TokenManager
	catalog     *grpcclient.Client // the backend's own client of the Catalog Service
	backend     *core.Core
	dir         string

	stopCatalog  func() // stops the Catalog Service only; safe to call more than once
	startCatalog func() // starts it again on the same address
	stop         func() // shuts everything down; safe to call more than once
}

func start(t *testing.T) *system {
	t.Helper()
	return startWith(t, seed)
}

// startWith starts the system with manga loaded from catalogJSON (a JSON array).
func startWith(t *testing.T, catalogJSON string) *system {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "manga.json"), []byte(catalogJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	return startIn(t, dir)
}

// runCatalog starts a Catalog Service on lis with the database in dir and
// returns a function that stops it.
func runCatalog(t *testing.T, dir string, lis net.Listener, tokens *auth.TokenManager, log *slog.Logger) func() {
	t.Helper()
	svc, err := catalogsvc.Open(filepath.Join(dir, "catalog.db"), tokens, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Bootstrap(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		if err := svc.Serve(ctx, lis); err != nil {
			t.Errorf("catalog stopped: %v", err)
		}
		close(done)
	}()
	stop := sync.OnceFunc(func() { cancel(); <-done; svc.Close() })
	t.Cleanup(stop)
	return stop
}

// startIn starts the system on the databases in dir (seed files in dir too),
// so a second call on the same dir is a restart.
func startIn(t *testing.T, dir string) *system {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if testing.Verbose() {
		log = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	tokens := auth.NewTokenManager("e2e-secret", time.Hour)

	catLis := listen(t)
	catAddr := catLis.Addr().String()
	var catMu sync.Mutex
	stopCat := runCatalog(t, dir, catLis, tokens, log.With("service", "catalog"))
	stopCatalog := func() {
		catMu.Lock()
		defer catMu.Unlock()
		stopCat()
	}
	startCatalog := func() {
		catMu.Lock()
		defer catMu.Unlock()
		l, err := net.Listen("tcp", catAddr)
		if err != nil {
			t.Fatalf("restart catalog on %s: %v", catAddr, err)
		}
		stopCat = runCatalog(t, dir, l, tokens, log.With("service", "catalog"))
	}

	client, err := grpcclient.Dial(catAddr)
	if err != nil {
		t.Fatal(err)
	}
	c, err := core.Open(filepath.Join(dir, "backend.db"), client.Manga, catalogTimeout, tokens, log.With("service", "core"))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Bootstrap(context.Background(), "admin", "admin123"); err != nil {
		t.Fatal(err)
	}

	httpLis := listen(t)
	tcpLis := listen(t)
	udpConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	notifier := udp.New(c.Events, tokens, log.With("service", "udp"))
	notifier.RetryInterval = 200 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{}, 3)
	run := func(f func() error) {
		go func() {
			if err := f(); err != nil {
				t.Errorf("server stopped: %v", err)
			}
			done <- struct{}{}
		}()
	}
	run(func() error {
		return httpserver.New(c, client, tokens, websocket.NewHub(log), log.With("service", "http")).Serve(ctx, httpLis)
	})
	run(func() error {
		return tcp.New(c.Library, c.Events, tokens, log.With("service", "tcp")).Serve(ctx, tcpLis)
	})
	run(func() error { return notifier.Serve(ctx, udpConn) })
	stop := sync.OnceFunc(func() {
		// Connections the client opened but never used would hold up the
		// HTTP server's graceful shutdown.
		http.DefaultClient.CloseIdleConnections()
		cancel()
		for range 3 {
			<-done
		}
		c.Close()
		client.Close()
		stopCatalog()
	})
	t.Cleanup(stop)

	// Events published before the HTTP, TCP and UDP servers subscribe would
	// not reach them, so wait for their subscriptions.
	waitFor(t, "event subscribers", func() bool { return c.Events.Subscribers() == 3 })
	return &system{
		httpURL:      "http://" + httpLis.Addr().String(),
		tcpAddr:      tcpLis.Addr().String(),
		udpAddr:      udpConn.LocalAddr().String(),
		wsURL:        "ws://" + httpLis.Addr().String() + "/ws",
		catalogAddr:  catAddr,
		tokens:       tokens,
		catalog:      client,
		backend:      c,
		dir:          dir,
		stopCatalog:  stopCatalog,
		startCatalog: startCatalog,
		stop:         stop,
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
	return s.callSession(t, method, path, token, "", body, out)
}

// callSession is call with the X-Mangahub-Session header, as the TUI sends
// it with its TCP session id.
func (s *system) callSession(t *testing.T, method, path, token, session string, body, out any) int {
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
	if session != "" {
		req.Header.Set("X-Mangahub-Session", session)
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

func ptr[T any](v T) *T { return &v }
