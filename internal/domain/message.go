package domain

// MessageType represents WebSocket message types
type MessageType string

const (
	MessageTypeHeartbeat      MessageType = "heartbeat"
	MessageTypePresenceUpdate MessageType = "presence_update"
	MessageTypeActivityUpdate MessageType = "activity_update"
	MessageTypeSubscribe      MessageType = "subscribe"
	MessageTypeUnsubscribe    MessageType = "unsubscribe"
	MessageTypeError          MessageType = "error"
	MessageTypeAck            MessageType = "ack"
)

// WSMessage represents a generic WebSocket message
type WSMessage struct {
	Type      MessageType `json:"type"`
	Data      interface{} `json:"data,omitempty"`
	Timestamp int64       `json:"timestamp"`
	RequestID string      `json:"request_id,omitempty"`
}

// SubscribeRequest represents a subscription request
type SubscribeRequest struct {
	UserIDs []string `json:"user_ids"`
}

// ErrorResponse represents an error message
type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
