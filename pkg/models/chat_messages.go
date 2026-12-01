package models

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
