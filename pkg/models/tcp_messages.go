package models

// Message types of the TCP sync protocol.
const (
	SyncAuth     = "auth"     // client → server, first message
	SyncProgress = "progress" // both ways
	SyncSaved    = "saved"    // reply to the session that sent progress
	SyncPing     = "ping"     // client → server
	SyncStatus   = "status"   // both ways
	SyncWelcome  = "welcome"  // server → client, after a successful auth
	SyncPong     = "pong"
	SyncError    = "error"
	SyncBye      = "bye" // server → client, before the server closes the connection
)

// SyncRequest is every message a TCP client sends.
type SyncRequest struct {
	Type    string `json:"type"`
	Token   string `json:"token,omitempty"`    // auth
	Device  string `json:"device,omitempty"`   // auth: name shown to the user's other devices
	MangaID string `json:"manga_id,omitempty"` // progress
	Chapter *int32 `json:"chapter,omitempty"`  // progress
	Status  string `json:"status,omitempty"`   // progress, optional
}

// SyncWelcomeReply confirms the TCP authentication.
type SyncWelcomeReply struct {
	Type      string `json:"type"`
	SessionID string `json:"session_id"`
	UserID    int64  `json:"user_id"`
	Username  string `json:"username"`
	Device    string `json:"device"`
	Devices   int    `json:"devices"` // connections this user has open, including this one
}

// ProgressUpdate is pushed to every device of a user when their progress changes.
type ProgressUpdate struct {
	Type          string `json:"type"` // "progress"
	UserID        int64  `json:"user_id"`
	Username      string `json:"username"`
	MangaID       string `json:"manga_id"`
	MangaTitle    string `json:"manga_title"`
	Chapter       int32  `json:"chapter"`
	TotalChapters int32  `json:"total_chapters"`
	Status        string `json:"status"`
	Source        string `json:"source"` // who made the change, e.g. "http:web" or "tcp:laptop"
	Timestamp     int64  `json:"timestamp"`
	OriginSession string `json:"-"` // session that sent the change; not broadcast to it
}

// SyncStatusReply answers a status request.
type SyncStatusReply struct {
	Type        string `json:"type"` // "status"
	SessionID   string `json:"session_id"`
	Device      string `json:"device"`
	Devices     int    `json:"devices"`
	ConnectedAt int64  `json:"connected_at"`
	Sent        int64  `json:"messages_sent"`
	Received    int64  `json:"messages_received"`
}
