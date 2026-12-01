package models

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
