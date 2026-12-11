package api

import (
	"net/url"
	"strconv"
)

type Manga struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Author        string   `json:"author"`
	Genres        []string `json:"genres"`
	Status        string   `json:"status"`
	TotalChapters int32    `json:"total_chapters"`
	Description   string   `json:"description"`
	CoverURL      string   `json:"cover_url"`
	AddedAt       int64    `json:"added_at"`
	UpdatedAt     int64    `json:"updated_at"`
	MyEntry       *Entry   `json:"my_entry"`
}

// SearchQuery is GET /manga's filters. Every genre must match.
type SearchQuery struct {
	Query, Status, StartsWith, Sort string
	Genres                          []string
	Limit, Offset                   int
}

type SearchResult struct {
	Items []Manga `json:"items"`
	Total int     `json:"total"`
}

func (c *Client) Search(s SearchQuery) (SearchResult, error) {
	q := url.Values{}
	q.Set("q", s.Query)
	q.Set("status", s.Status)
	q.Set("starts_with", s.StartsWith)
	q.Set("sort", s.Sort)
	for _, g := range s.Genres {
		q.Add("genre", g)
	}
	q.Set("limit", strconv.Itoa(s.Limit))
	q.Set("offset", strconv.Itoa(s.Offset))
	return fetch[SearchResult](c, "GET", "/manga?"+q.Encode(), nil)
}

// Related lists titles that share genres with a manga, without the ones in
// the logged-in user's library.
func (c *Client) Related(id string, limit int) (SearchResult, error) {
	return fetch[SearchResult](c, "GET", "/manga/"+url.PathEscape(id)+"/related?limit="+strconv.Itoa(limit), nil)
}

func (c *Client) GetManga(id string) (Manga, error) {
	return fetch[Manga](c, "GET", "/manga/"+url.PathEscape(id), nil)
}

func (c *Client) ReleaseChapter(id string) (Manga, error) {
	return fetch[Manga](c, "POST", "/manga/"+url.PathEscape(id)+"/release", nil)
}
