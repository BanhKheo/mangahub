package e2e

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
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
	Version        int64  `json:"version"`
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
