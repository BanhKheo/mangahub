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
