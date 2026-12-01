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
	MyEntry       *Entry   `json:"my_entry"`
}

type SearchResult struct {
	Items []Manga `json:"items"`
	Total int     `json:"total"`
}

func (c *Client) Search(query, genre, status string, limit, offset int) (SearchResult, error) {
	q := url.Values{}
	q.Set("q", query)
	q.Set("genre", genre)
	q.Set("status", status)
	q.Set("limit", strconv.Itoa(limit))
	q.Set("offset", strconv.Itoa(offset))
	return fetch[SearchResult](c, "GET", "/manga?"+q.Encode(), nil)
}

func (c *Client) GetManga(id string) (Manga, error) {
	return fetch[Manga](c, "GET", "/manga/"+url.PathEscape(id), nil)
}

func (c *Client) ReleaseChapter(id string) (Manga, error) {
	return fetch[Manga](c, "POST", "/manga/"+url.PathEscape(id)+"/release", nil)
}
