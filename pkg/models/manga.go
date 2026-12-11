// Package models holds the data structures shared by the MangaHub servers and
// clients: the manga JSON format and the messages sent over TCP, UDP and
// WebSocket. Timestamps on the wire are Unix seconds.
package models

import "strings"

// Manga is one series as stored in the data/*.json seed files.
type Manga struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Author        string   `json:"author"`
	Genres        []string `json:"genres"`
	Status        string   `json:"status"`
	TotalChapters int      `json:"total_chapters"`
	Description   string   `json:"description"`
	CoverURL      string   `json:"cover_url,omitempty"`
	AddedAt       int64    `json:"added_at,omitempty"`   // Unix seconds; set by the core
	UpdatedAt     int64    `json:"updated_at,omitempty"` // last chapter release, Unix seconds
}

// Catalog sort orders.
const (
	SortTitle    = "title"
	SortChapters = "chapters"
	SortUpdated  = "updated"
	SortAdded    = "added"
)

// ValidSort reports whether s is a known catalog sort ("" means title).
func ValidSort(s string) bool {
	switch s {
	case "", SortTitle, SortChapters, SortUpdated, SortAdded:
		return true
	}
	return false
}

// Publication status of a series.
const (
	MangaOngoing   = "ongoing"
	MangaCompleted = "completed"
	MangaHiatus    = "hiatus"
	MangaCancelled = "cancelled"
)

// ValidMangaStatus reports whether s is a known publication status.
func ValidMangaStatus(s string) bool {
	switch s {
	case MangaOngoing, MangaCompleted, MangaHiatus, MangaCancelled:
		return true
	}
	return false
}

// Reading status of a library entry.
const (
	StatusPlanToRead = "plan_to_read"
	StatusReading    = "reading"
	StatusCompleted  = "completed"
	StatusOnHold     = "on_hold"
	StatusDropped    = "dropped"
)

// LibraryStatuses lists the reading statuses in display order.
var LibraryStatuses = []string{StatusReading, StatusCompleted, StatusPlanToRead, StatusOnHold, StatusDropped}

// NormalizeLibraryStatus accepts the spellings people type ("Plan-To-Read",
// "plan to read") and returns the stored form, or "" if s is not a status.
func NormalizeLibraryStatus(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer("-", "_", " ", "_").Replace(s)
	for _, known := range LibraryStatuses {
		if s == known {
			return s
		}
	}
	return ""
}
