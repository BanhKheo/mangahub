// Package client holds the TUI's network clients: HTTP for the REST API,
// TCP for progress sync, UDP for chapter notifications and WebSocket for the
// discussion rooms. None of them touches the screen: they return values or
// call callbacks, and the TUI moves the results onto its event loop.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// APIError is an HTTP error answer from the backend.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s (HTTP %d)", e.Message, e.Status)
}

// StatusOf returns the HTTP status of err, or 0 when the backend did not answer.
func StatusOf(err error) int {
	var e *APIError
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}

type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

type Auth struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

type Manga struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Author        string   `json:"author"`
	Genres        []string `json:"genres"`
	Status        string   `json:"status"`
	TotalChapters int32    `json:"total_chapters"`
	Description   string   `json:"description"`
	MyEntry       *Entry   `json:"my_entry"`
}

type Entry struct {
	MangaID        string `json:"manga_id"`
	MangaTitle     string `json:"manga_title"`
	Status         string `json:"status"`
	CurrentChapter int32  `json:"current_chapter"`
	TotalChapters  int32  `json:"total_chapters"`
	Rating         int32  `json:"rating"`
	Version        int64  `json:"version"`
	UpdatedAt      int64  `json:"updated_at"`
}

type Health struct {
	Status    string `json:"status"`
	Backend   string `json:"backend"`
	Catalog   string `json:"catalog"`
	ChatUsers int    `json:"chat_users"`
}

// API calls the backend's /api routes. It is safe for concurrent use: the
// TUI calls it from background goroutines so the screen never waits.
type API struct {
	base string
	hc   *http.Client

	mu      sync.RWMutex
	token   string
	session string // TCP session id, sent so that session is not pushed its own change
}

func NewAPI(base string) *API {
	return &API{base: strings.TrimRight(base, "/"), hc: &http.Client{Timeout: 8 * time.Second}}
}

// Base is the backend URL, e.g. http://localhost:8080.
func (a *API) Base() string { return a.base }

func (a *API) SetToken(token string) {
	a.mu.Lock()
	a.token = token
	a.mu.Unlock()
}

func (a *API) SetSession(id string) {
	a.mu.Lock()
	a.session = id
	a.mu.Unlock()
}

func (a *API) do(ctx context.Context, method, path string, body, out any) error {
	var r *bytes.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		r = bytes.NewReader(data)
	} else {
		r = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Mangahub-Client", "tui")
	a.mu.RLock()
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	if a.session != "" {
		req.Header.Set("X-Mangahub-Session", a.session)
	}
	a.mu.RUnlock()

	resp, err := a.hc.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach the backend at %s", a.base)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		json.NewDecoder(resp.Body).Decode(&e)
		if e.Error == "" {
			e.Error = http.StatusText(resp.StatusCode)
		}
		return &APIError{Status: resp.StatusCode, Message: e.Error}
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

func (a *API) Register(ctx context.Context, username, email, password string) (Auth, error) {
	var out Auth
	err := a.do(ctx, "POST", "/api/auth/register", map[string]string{"username": username, "email": email, "password": password}, &out)
	return out, err
}

func (a *API) Login(ctx context.Context, username, password string) (Auth, error) {
	var out Auth
	err := a.do(ctx, "POST", "/api/auth/login", map[string]string{"username": username, "password": password}, &out)
	return out, err
}

// Search lists manga matching q (title, author or id); the backend asks the
// Catalog Service over gRPC.
func (a *API) Search(ctx context.Context, q string, limit int) ([]Manga, int, error) {
	var out struct {
		Items []Manga `json:"items"`
		Total int     `json:"total"`
	}
	err := a.do(ctx, "GET", fmt.Sprintf("/api/manga?q=%s&limit=%d", url.QueryEscape(q), limit), nil, &out)
	return out.Items, out.Total, err
}

func (a *API) Manga(ctx context.Context, id string) (Manga, error) {
	var out Manga
	err := a.do(ctx, "GET", "/api/manga/"+url.PathEscape(id), nil, &out)
	return out, err
}

func (a *API) Library(ctx context.Context) ([]Entry, error) {
	var out struct {
		Items []Entry `json:"items"`
	}
	err := a.do(ctx, "GET", "/api/library", nil, &out)
	return out.Items, err
}

func (a *API) AddToLibrary(ctx context.Context, mangaID, status string) (Entry, error) {
	var out Entry
	err := a.do(ctx, "POST", "/api/library", map[string]any{"manga_id": mangaID, "status": status}, &out)
	return out, err
}

// UpdateProgress saves a chapter and/or a status; nil fields keep their value.
func (a *API) UpdateProgress(ctx context.Context, mangaID string, chapter *int32, status *string) (Entry, error) {
	body := map[string]any{}
	if chapter != nil {
		body["current_chapter"] = *chapter
	}
	if status != nil {
		body["status"] = *status
	}
	var out Entry
	err := a.do(ctx, "PUT", "/api/library/"+url.PathEscape(mangaID)+"/progress", body, &out)
	return out, err
}

// Release is the admin demo trigger: one more chapter, announced over UDP.
func (a *API) Release(ctx context.Context, mangaID string) (Manga, error) {
	var out Manga
	err := a.do(ctx, "POST", "/api/admin/manga/"+url.PathEscape(mangaID)+"/release", nil, &out)
	return out, err
}

// Health reports the backend and the catalog. A degraded backend answers 503
// with the details in the body.
func (a *API) Health(ctx context.Context) (Health, error) {
	var out Health
	err := a.do(ctx, "GET", "/api/health", nil, &out)
	if StatusOf(err) == http.StatusServiceUnavailable {
		out = Health{Status: "degraded", Backend: "ok", Catalog: "unavailable"}
		return out, nil
	}
	return out, err
}
