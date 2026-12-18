package core

// The backend's own values. They never leave this process, so they are plain
// Go structs: only the calls to the Catalog Service cross a process boundary
// and use Protobuf (proto/manga.proto).

// Account is a user as the services return it, without the password hash.
type Account struct {
	ID        int64
	Username  string
	Role      string // auth.RoleUser or auth.RoleAdmin
	Email     string
	CreatedAt int64 // Unix seconds
}

// Session is what a successful register, login or refresh returns.
type Session struct {
	Token     string
	ExpiresAt int64 // Unix seconds; equal to the token's exp claim
	User      Account
}

// LibraryEntry is one manga in a user's reading list, joined with the
// catalog's title and chapter count.
type LibraryEntry struct {
	MangaID        string
	MangaTitle     string // the manga id when the catalog could not be reached
	Status         string // plan_to_read | reading | completed | on_hold | dropped
	CurrentChapter int32
	TotalChapters  int32 // 0 when the catalog could not be reached
	Rating         int32 // 0 = not rated, otherwise 1-10
	UpdatedAt      int64 // Unix seconds
	Version        int64 // grows by one on every saved change
}

// AddToLibraryRequest adds a manga to the caller's reading list.
type AddToLibraryRequest struct {
	MangaID        string
	Status         string // empty means plan_to_read
	CurrentChapter int32
	Rating         int32
	Source         string // who made the change, e.g. "http:tui"
	OriginSession  string // TCP session that made the change: not pushed back to it
}

// UpdateProgressRequest changes an entry. Nil fields keep their value.
type UpdateProgressRequest struct {
	MangaID        string
	CurrentChapter *int32
	Status         *string
	Rating         *int32
	Source         string // who made the change, e.g. "http:web" or "tcp:laptop"
	OriginSession  string // TCP session that made the change: not pushed back to it
}

// HistoryEntry is one chapter the user opened.
type HistoryEntry struct {
	MangaID    string
	MangaTitle string
	CoverURL   string
	ChapterID  string // MangaDex chapter id
	Chapter    string // chapter label as shown, e.g. "12.5"
	ReadAt     int64  // Unix seconds
}

// EventType tells what an Event carries.
type EventType int

const (
	EventProgressUpdated EventType = iota + 1 // Progress is set
	EventLibraryAdded                         // Progress is set
	EventChapterReleased                      // Chapter is set
)

// Event travels on the in-process bus (Broker). Subscribers share the same
// value, so they must not change it.
type Event struct {
	Type     EventType
	At       int64 // Unix seconds
	Seq      int64 // set by Broker.Publish, one more per event
	Progress *ProgressEvent
	Chapter  *ChapterEvent
}

// ProgressEvent is a saved library change.
type ProgressEvent struct {
	UserID        int64
	Username      string
	Entry         LibraryEntry
	Source        string
	OriginSession string // TCP session that made the change, if any
}

// ChapterEvent is an admin chapter release.
type ChapterEvent struct {
	MangaID    string
	MangaTitle string
	Chapter    int32
	UserIDs    []int64 // users who follow this manga (library entries not dropped)
}
