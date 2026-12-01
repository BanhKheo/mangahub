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
}

type listResponse struct {
	Items []Entry `json:"items"`
	Total int     `json:"total"`
}
