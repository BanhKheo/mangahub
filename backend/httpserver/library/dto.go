package library

type addToLibraryRequest struct {
	MangaID        string `json:"manga_id"`
	Status         string `json:"status"`
	CurrentChapter int32  `json:"current_chapter"`
	Rating         int32  `json:"rating"`
}

type updateProgressRequest struct {
	MangaID        string  `json:"manga_id"`
	CurrentChapter *int32  `json:"current_chapter"`
	Status         *string `json:"status"`
	Rating         *int32  `json:"rating"`
}

type Entry struct {
	MangaID        string `json:"manga_id"`
	MangaTitle     string `json:"manga_title"`
	Status         string `json:"status"`
	CurrentChapter int32  `json:"current_chapter"`
	TotalChapters  int32  `json:"total_chapters"`
	Rating         int32  `json:"rating"`
	UpdatedAt      int64  `json:"updated_at"`
	Version        int64  `json:"version"` // grows by one on every saved change
}

type listResponse struct {
	Items []Entry `json:"items"`
	Total int     `json:"total"`
}

type recordHistoryRequest struct {
	MangaID   string `json:"manga_id"`
	ChapterID string `json:"chapter_id"`
	Chapter   string `json:"chapter"`
}

// HistoryEntry is one chapter in the reading history.
type HistoryEntry struct {
	MangaID    string `json:"manga_id"`
	MangaTitle string `json:"manga_title"`
	CoverURL   string `json:"cover_url,omitempty"`
	ChapterID  string `json:"chapter_id"`
	Chapter    string `json:"chapter"`
	ReadAt     int64  `json:"read_at"` // Unix seconds
}

type historyResponse struct {
	Items []HistoryEntry `json:"items"`
}
