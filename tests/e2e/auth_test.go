package e2e

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"mangahub/backend/auth"
)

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
	t.Run("TC-AUTH-12 unknown account is 401, the same answer as a wrong password", func(t *testing.T) {
		var out fullAuthResp
		code := s.call(t, "POST", "/auth/login", "", map[string]string{"username": "nobody", "password": "secret123"}, &out)
		expectStatus(t, "unknown user", code, http.StatusUnauthorized, out.Error)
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
