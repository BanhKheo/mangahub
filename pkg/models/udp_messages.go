package models

// Message types of the UDP notification protocol.
// Every datagram carries one JSON object.
const (
	NotifySubscribe    = "subscribe"   // client → server: record my address for new_chapter events
	NotifyUnsubscribe  = "unsubscribe" // client → server: forget my address
	NotifyRegister     = "register"    // older name of subscribe, still accepted
	NotifyUnregister   = "unregister"  // older name of unsubscribe, still accepted
	NotifyPing         = "ping"        // client → server, also keeps the subscription alive
	NotifyAck          = "ack"         // client → server, confirms a notification
	NotifyTest         = "test"        // client → server: send me a test notification
	NotifyRegistered   = "subscribed"
	NotifyUnregistered = "unsubscribed"
	NotifyPong         = "pong"
	NotifyError        = "error"

	NotifyChapterRelease = "new_chapter" // Notification.Type of a chapter release
	NotifyTestMessage    = "test"        // Notification.Type
)

// NotifyRequest is every datagram a UDP client sends.
type NotifyRequest struct {
	Type  string `json:"type"`
	Token string `json:"token,omitempty"` // subscribe
	All   bool   `json:"all,omitempty"`   // subscribe: every release, not only the manga in my library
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
