package e2e

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"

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

// TestAcceptanceCatalogUnavailable stops the Catalog Service while the
// backend runs. Calls that need manga data answer 503 within the deadline;
// accounts and libraries, which the backend owns, keep working.
func TestAcceptanceCatalogUnavailable(t *testing.T) {
	s := startWith(t, catalog)
	alice := s.register(t, "alice")
	s.call(t, "POST", "/api/library", alice, map[string]any{"manga_id": "one-piece", "status": "reading", "current_chapter": 5}, nil)
	s.stopCatalog()

	t.Run("TC-FAIL-04 health reports the catalog as unavailable (503)", func(t *testing.T) {
		var h map[string]any
		if code := s.call(t, "GET", "/api/health", "", nil, &h); code != http.StatusServiceUnavailable || h["status"] != "degraded" || h["catalog"] != "unavailable" || h["backend"] != "ok" {
			t.Fatalf("health: %d %v", code, h)
		}
	})
	t.Run("TC-FAIL-05 manga requests get 503 with a clear message, not a hang", func(t *testing.T) {
		for _, r := range []struct {
			method, path string
			body         any
		}{
			{"GET", "/api/manga?q=one", nil},
			{"GET", "/api/manga/one-piece", nil},
			{"PUT", "/api/library/one-piece/progress", map[string]any{"current_chapter": 6}},
			{"POST", "/api/library", map[string]any{"manga_id": "death-note"}},
		} {
			start := time.Now()
			var e entryResp
			code := s.call(t, r.method, r.path, alice, r.body, &e)
			expectStatus(t, r.method+" "+r.path, code, http.StatusServiceUnavailable, e.Error)
			if !strings.Contains(e.Error, "catalog") {
				t.Errorf("%s %s: unclear message %q", r.method, r.path, e.Error)
			}
			if took := time.Since(start); took > catalogTimeout+2*time.Second {
				t.Errorf("%s %s took %v", r.method, r.path, took)
			}
		}
	})
	t.Run("TC-FAIL-06 login and the library list still work without the catalog", func(t *testing.T) {
		var a authResp
		if code := s.call(t, "POST", "/api/auth/login", "", map[string]string{"username": "alice", "password": "secret123"}, &a); code != http.StatusOK {
			t.Fatalf("login: %d %s", code, a.Error)
		}
		var lib libResp
		if code := s.call(t, "GET", "/api/library", alice, nil, &lib); code != http.StatusOK || len(lib.Items) != 1 || lib.Items[0].CurrentChapter != 5 {
			t.Fatalf("library: %d %+v", code, lib)
		}
	})
}

// TestAcceptancePersistence restarts both processes on the same files.
func TestAcceptancePersistence(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "manga.json"), []byte(catalog), 0o644); err != nil {
		t.Fatal(err)
	}
	s := startIn(t, dir)
	alice := s.registerFull(t, "alice")
	s.call(t, "POST", "/api/library", alice.Token, map[string]any{"manga_id": "one-piece", "status": "reading", "current_chapter": 321, "rating": 7}, nil)
	s.call(t, "PUT", "/api/library/one-piece/progress", alice.Token, map[string]any{"current_chapter": 322}, nil)
	if code := s.call(t, "POST", "/api/admin/manga/one-piece/release", s.adminToken(t), nil, nil); code != http.StatusOK {
		t.Fatalf("release: %d", code)
	}
	s.stop()

	s = startIn(t, dir)

	t.Run("TC-FAIL-07 accounts survive a restart", func(t *testing.T) {
		var a authResp
		if code := s.call(t, "POST", "/api/auth/login", "", map[string]string{"username": "alice", "password": "secret123"}, &a); code != http.StatusOK || a.User.ID != alice.User.ID {
			t.Fatalf("login after restart: %d %+v", code, a)
		}
		var again authResp
		code := s.call(t, "POST", "/api/auth/register", "", map[string]string{"username": "alice", "password": "secret123"}, &again)
		expectStatus(t, "re-register", code, http.StatusConflict, again.Error)
	})
	t.Run("TC-FAIL-08 library, progress and version survive a restart", func(t *testing.T) {
		var lib libResp
		s.call(t, "GET", "/api/library", alice.Token, nil, &lib)
		if len(lib.Items) != 1 || lib.Items[0].CurrentChapter != 322 || lib.Items[0].Rating != 7 || lib.Items[0].Version != 2 {
			t.Fatalf("library after restart: %+v", lib)
		}
	})
	t.Run("TC-FAIL-09 released chapters are not reset by the seed files", func(t *testing.T) {
		var m mangaResp
		if s.call(t, "GET", "/api/manga/one-piece", "", nil, &m); m.TotalChapters != 1101 {
			t.Fatalf("one-piece after restart: %+v", m)
		}
		var page pageResp
		if s.call(t, "GET", "/api/manga?limit=100", "", nil, &page); page.Total != catalogSize {
			t.Errorf("catalog has %d manga after restart, want %d (no duplicates)", page.Total, catalogSize)
		}
	})
	t.Run("TC-FAIL-10 the admin account is not duplicated or reset", func(t *testing.T) {
		s.adminToken(t)
	})
}
