package api

import (
	"net/url"
	"strconv"
)

type Entry struct {
	MangaID        string `json:"manga_id"`
	MangaTitle     string `json:"manga_title"`
	Status         string `json:"status"`
	CurrentChapter int32  `json:"current_chapter"`
	TotalChapters  int32  `json:"total_chapters"`
	Rating         int32  `json:"rating"`
	UpdatedAt      int64  `json:"updated_at"`
}

type Library struct {
	Items []Entry `json:"items"`
	Total int     `json:"total"`
}

type Progress struct {
	MangaID string  `json:"manga_id"`
	Chapter *int32  `json:"current_chapter,omitempty"`
	Status  *string `json:"status,omitempty"`
	Rating  *int32  `json:"rating,omitempty"`
}

func (c *Client) Add(id, status string, chapter, rating int32) (Entry, error) {
	body := map[string]any{"manga_id": id, "status": status, "current_chapter": chapter, "rating": rating}
	return fetch[Entry](c, "POST", "/users/library", body)
}

func (c *Client) Library(status string) (Library, error) {
	return fetch[Library](c, "GET", "/users/library?status="+url.QueryEscape(status), nil)
}

func (c *Client) Update(progress Progress) (Entry, error) {
	return fetch[Entry](c, "PUT", "/users/progress", progress)
}

func (c *Client) Remove(id string) error {
	return c.do("DELETE", "/users/library/"+url.PathEscape(id), nil, nil)
}

// Visit is one chapter in the reading history.
type Visit struct {
	MangaID    string `json:"manga_id"`
	MangaTitle string `json:"manga_title"`
	ChapterID  string `json:"chapter_id"`
	Chapter    string `json:"chapter"`
	ReadAt     int64  `json:"read_at"`
}

type ReadingHistory struct {
	Items []Visit `json:"items"`
}

func (c *Client) History(limit int) (ReadingHistory, error) {
	return fetch[ReadingHistory](c, "GET", "/users/history?limit="+strconv.Itoa(limit), nil)
}

func (c *Client) ClearHistory() error {
	return c.do("DELETE", "/users/history", nil, nil)
}
