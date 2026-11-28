package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// apiClient calls the REST API.
type apiClient struct {
	base  string
	token string
	http  *http.Client
}

func newAPI(cfg cliConfig) *apiClient {
	return &apiClient{base: strings.TrimSuffix(cfg.HTTPURL, "/"), token: cfg.Token, http: &http.Client{Timeout: 10 * time.Second}}
}

// apiError is an error response of the REST API.
type apiError struct {
	Status  int
	Message string
}

func (e *apiError) Error() string { return e.Message }

// do sends body as JSON and decodes the response into out (if not nil).
func (a *apiClient) do(method, path string, body, out any) error {
	var r io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, a.base+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Mangahub-Client", "cli")
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return withHint(fmt.Errorf("cannot reach the MangaHub API at %s", a.base),
			"Is the server running? Start it with: mangahub server start")
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &e) != nil || e.Error == "" {
			e.Error = resp.Status
		}
		apiErr := &apiError{Status: resp.StatusCode, Message: e.Error}
		if resp.StatusCode == http.StatusUnauthorized && a.token != "" {
			return withHint(apiErr, "Your session may have expired. Run: mangahub auth login --username <name>")
		}
		return apiErr
	}
	if out != nil && len(data) > 0 {
		if raw, ok := out.(*json.RawMessage); ok {
			*raw = data
			return nil
		}
		return json.Unmarshal(data, out)
	}
	return nil
}

func statusOf(err error) int {
	var e *apiError
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}

// ---------- response shapes ----------

type userResp struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	CreatedAt int64  `json:"created_at"`
}

type authResp struct {
	Token     string   `json:"token"`
	ExpiresAt int64    `json:"expires_at"`
	User      userResp `json:"user"`
}

type mangaResp struct {
	ID            string     `json:"id"`
	Title         string     `json:"title"`
	Author        string     `json:"author"`
	Genres        []string   `json:"genres"`
	Status        string     `json:"status"`
	TotalChapters int32      `json:"total_chapters"`
	Description   string     `json:"description"`
	CoverURL      string     `json:"cover_url"`
	MyEntry       *entryResp `json:"my_entry"`
}

type entryResp struct {
	MangaID        string `json:"manga_id"`
	MangaTitle     string `json:"manga_title"`
	Status         string `json:"status"`
	CurrentChapter int32  `json:"current_chapter"`
	TotalChapters  int32  `json:"total_chapters"`
	Rating         int32  `json:"rating"`
	UpdatedAt      int64  `json:"updated_at"`
}

type searchResp struct {
	Items []mangaResp `json:"items"`
	Total int         `json:"total"`
}

type libraryResp struct {
	Items []entryResp `json:"items"`
	Total int         `json:"total"`
}
