package manga

import "mangahub/backend/httpserver/library"

type mangaJSON struct {
	ID            string         `json:"id"`
	Title         string         `json:"title"`
	Author        string         `json:"author"`
	Genres        []string       `json:"genres"`
	Status        string         `json:"status"`
	TotalChapters int32          `json:"total_chapters"`
	Description   string         `json:"description"`
	CoverURL      string         `json:"cover_url,omitempty"`
	AddedAt       int64          `json:"added_at,omitempty"`   // Unix seconds
	UpdatedAt     int64          `json:"updated_at,omitempty"` // last chapter release, Unix seconds
	MyEntry       *library.Entry `json:"my_entry,omitempty"` // the caller's library entry, when logged in
}

type searchResponse struct {
	Items  []mangaJSON `json:"items"`
	Total  int32       `json:"total"`
	Limit  int         `json:"limit"`
	Offset int         `json:"offset"`
}
