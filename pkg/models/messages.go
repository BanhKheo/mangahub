package models

// Reply is the shape of the small control messages every protocol uses:
// pong, error, bye, registered, unregistered.
type Reply struct {
	Type    string `json:"type"`
	Message string `json:"message,omitempty"`
}

// Envelope is decoded first to find out which message type arrived.
type Envelope struct {
	Type string `json:"type"`
}

// ---------- TCP progress sync (one JSON object per line) ----------

// Message types of the TCP sync protocol.
const (
	SyncAuth     = "auth"     // client → server, first message
	SyncProgress = "progress" // both ways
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

// ---------- UDP notifications (one JSON object per datagram) ----------

// Message types of the UDP notification protocol.
const (
	NotifyRegister     = "register"   // client → server
	NotifyUnregister   = "unregister" // client → server
	NotifyPing         = "ping"       // client → server, also keeps the registration alive
	NotifyAck          = "ack"        // client → server, confirms a notification
	NotifyTest         = "test"       // client → server: send me a test notification
	NotifyRegistered   = "registered"
	NotifyUnregistered = "unregistered"
	NotifyPong         = "pong"
	NotifyError        = "error"

	NotifyChapterRelease = "chapter_release" // Notification.Type
	NotifyTestMessage    = "test"            // Notification.Type
)

// NotifyRequest is every datagram a UDP client sends.
type NotifyRequest struct {
	Type  string `json:"type"`
	Token string `json:"token,omitempty"` // register
	All   bool   `json:"all,omitempty"`   // register: every release, not only the manga in my library
	ID    string `json:"id,omitempty"`    // ack
}

// Notification announces a chapter release. Clients answer with an ack
// carrying ID; the server resends until it gets one or gives up.
type Notification struct {
	Type       string `json:"type"`
	ID         string `json:"id"`
	MangaID    string `json:"manga_id"`
	MangaTitle string `json:"manga_title,omitempty"`
	Chapter    int32  `json:"chapter,omitempty"`
	Message    string `json:"message"`
	Timestamp  int64  `json:"timestamp"`
}

// ---------- WebSocket chat ----------

// Message types of the chat protocol.
const (
	ChatJoin    = "join"    // client → server, first message
	ChatSend    = "message" // both ways
	ChatSwitch  = "switch"  // client → server: move to another room
	ChatUsers   = "users"   // both ways
	ChatHistory = "history" // both ways
	ChatPM      = "pm"      // both ways
	ChatJoined  = "joined"  // server → client
	ChatSystem  = "system"  // server → client: joins, leaves, announcements
	ChatError   = "error"

	GeneralRoom    = "general"
	MaxChatMessage = 500 // characters
)

// ChatRequest is every message a chat client sends.
type ChatRequest struct {
	Type    string `json:"type"`
	Token   string `json:"token,omitempty"`   // join
	Room    string `json:"room,omitempty"`    // join, switch, history
	Message string `json:"message,omitempty"` // message, pm
	To      string `json:"to,omitempty"`      // pm
}

// ChatMessage is a chat line as delivered to clients and kept in history.
type ChatMessage struct {
	Type      string `json:"type"` // message | system | pm
	Room      string `json:"room,omitempty"`
	UserID    int64  `json:"user_id,omitempty"`
	Username  string `json:"username,omitempty"`
	To        string `json:"to,omitempty"`
	Message   string `json:"message"`
	Timestamp int64  `json:"timestamp"`
}

// ChatUser is one entry of a users list.
type ChatUser struct {
	Username string `json:"username"`
	Room     string `json:"room"`
}

// ChatJoinedReply is sent after join and switch.
type ChatJoinedReply struct {
	Type    string        `json:"type"` // "joined"
	Room    string        `json:"room"`
	Users   []ChatUser    `json:"users"`
	History []ChatMessage `json:"history"`
}

// ChatUsersReply lists everyone online.
type ChatUsersReply struct {
	Type  string     `json:"type"` // "users"
	Users []ChatUser `json:"users"`
}

// ChatHistoryReply returns the recent messages of a room.
type ChatHistoryReply struct {
	Type     string        `json:"type"` // "history"
	Room     string        `json:"room"`
	Messages []ChatMessage `json:"messages"`
}
