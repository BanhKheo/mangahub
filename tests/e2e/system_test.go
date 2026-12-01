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
	"mangahub/backend/grpcserver"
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

type system struct {
	httpURL  string
	tcpAddr  string
	udpAddr  string
	wsURL    string
	grpcAddr string
	tokens   *auth.TokenManager
	core     *grpcclient.Client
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
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if testing.Verbose() {
		log = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	tokens := auth.NewTokenManager("e2e-secret", time.Hour)
	ctx, cancel := context.WithCancel(context.Background())

	svc, err := grpcserver.Open(filepath.Join(dir, "e2e.db"), tokens, log.With("service", "grpc"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Close() })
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
	client, err := grpcclient.Dial(coreLis.Addr().String())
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
		return httpserver.New(client, tokens, websocket.NewHub(log), log.With("service", "http")).Serve(ctx, httpLis)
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

func ptr[T any](v T) *T { return &v }
