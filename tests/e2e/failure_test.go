package e2e

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/backend/auth"
	"mangahub/backend/grpcserver"
	"mangahub/backend/httpserver"
	"mangahub/backend/httpserver/websocket"
	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/grpcclient"
	"mangahub/pkg/models"
)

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
	client, err := grpcclient.Dial(deadAddr)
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
		httpserver.New(client, tokens, websocket.NewHub(log), log).Serve(ctx, httpLis)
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
func startCore(t *testing.T, dir string) (*grpcclient.Client, func()) {
	t.Helper()
	svc, err := grpcserver.Open(filepath.Join(dir, "persist.db"), auth.NewTokenManager("e2e-secret", time.Hour), quietLog())
	if err != nil {
		t.Fatal(err)
	}
	closeDB := sync.OnceFunc(func() { svc.Close() })
	t.Cleanup(closeDB)
	if err := svc.Bootstrap(context.Background(), dir, "admin", "admin123"); err != nil {
		t.Fatal(err)
	}
	lis := listen(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { svc.Serve(ctx, lis); close(done) }()
	client, err := grpcclient.Dial(lis.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	stop := sync.OnceFunc(func() { client.Close(); cancel(); <-done; closeDB() })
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
	aliceCtx := grpcclient.WithToken(ctx, reg.Token)
	c.Library.AddToLibrary(aliceCtx, &pb.AddToLibraryRequest{MangaId: "one-piece", Status: "reading", CurrentChapter: 321, Rating: 7})
	adm, _ := c.Auth.Login(ctx, &pb.LoginRequest{Username: "admin", Password: "admin123"})
	if _, err := c.Manga.ReleaseChapter(grpcclient.WithToken(ctx, adm.Token), &pb.ReleaseChapterRequest{MangaId: "one-piece"}); err != nil {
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
		lib, err := c.Library.GetLibrary(grpcclient.WithToken(ctx, reg.Token), &pb.GetLibraryRequest{})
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
