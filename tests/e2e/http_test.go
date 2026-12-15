package e2e

import (
	"net/http"
	"strings"
	"testing"
)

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

func TestAcceptanceHTTPServer(t *testing.T) {
	s := startWith(t, catalog)

	t.Run("TC-HTTP-01 health reports ok", func(t *testing.T) {
		var h map[string]any
		if code := s.call(t, "GET", "/health", "", nil, &h); code != http.StatusOK || h["status"] != "ok" || h["catalog"] != "ok" {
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
