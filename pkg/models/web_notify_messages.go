package models

// Message types of the notification socket (GET /ws/notify). The client
// authenticates first; after that only the server talks.
const (
	WebNotifyAuth    = "auth"    // client → server, first message: {"type":"auth","token":"<jwt>"}
	WebNotifyReady   = "ready"   // server → client: authenticated
	WebNotifyRelease = "release" // server → client: a new chapter of a title in the user's library
)

// WebNotifyRequest is the message a notification client sends.
type WebNotifyRequest struct {
	Type  string `json:"type"`
	Token string `json:"token"`
}

// ReleaseNotice tells a follower that a chapter came out (F-5).
type ReleaseNotice struct {
	Type       string `json:"type"` // "release"
	MangaID    string `json:"manga_id"`
	MangaTitle string `json:"manga_title"`
	Chapter    int32  `json:"chapter"`
	Timestamp  int64  `json:"timestamp"`
}
