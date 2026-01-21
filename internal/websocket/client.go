package websocket

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"presence-service/internal/domain"

	"github.com/gorilla/websocket"
	"github.com/sirupsen/logrus"
)

// Client represents a WebSocket client connection
type Client struct {
	ID        string
	UserID    string
	SessionID string
	Conn      *websocket.Conn
	Send      chan []byte
	hub       *Hub
	service   domain.PresenceService
	logger    *logrus.Logger
	ctx       context.Context
	cancel    context.CancelFunc
	mu        sync.RWMutex

	// Heartbeat management
	lastHeartbeat   time.Time
	heartbeatTicker *time.Ticker

	// Subscriptions
	subscriptions map[string]bool
}

// NewClient creates a new WebSocket client
func NewClient(
	id, userID string,
	conn *websocket.Conn,
	hub *Hub,
	service domain.PresenceService,
	logger *logrus.Logger,
) *Client {
	ctx, cancel := context.WithCancel(context.Background())

	return &Client{
		ID:            id,
		UserID:        userID,
		Conn:          conn,
		Send:          make(chan []byte, 256),
		hub:           hub,
		service:       service,
		logger:        logger,
		ctx:           ctx,
		cancel:        cancel,
		lastHeartbeat: time.Now(),
		subscriptions: make(map[string]bool),
	}
}

// ReadPump handles incoming messages from the WebSocket connection
func (c *Client) ReadPump() {
	defer func() {
		c.hub.Unregister <- c
		c.Conn.Close()
	}()

	c.Conn.SetReadDeadline(time.Now().Add(120 * time.Second))
	c.Conn.SetPongHandler(func(string) error {
		c.Conn.SetReadDeadline(time.Now().Add(120 * time.Second))
		return nil
	})

	for {
		_, message, err := c.Conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				c.logger.WithError(err).Error("WebSocket error")
			}
			break
		}

		c.handleMessage(message)
	}
}

// WritePump handles outgoing messages to the WebSocket connection
func (c *Client) WritePump() {
	ticker := time.NewTicker(54 * time.Second)
	defer func() {
		ticker.Stop()
		c.Conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.Send:
			c.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			w, err := c.Conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			w.Write(message)

			// Add queued messages to the current websocket message
			n := len(c.Send)
			for i := 0; i < n; i++ {
				w.Write([]byte{'\n'})
				w.Write(<-c.Send)
			}

			if err := w.Close(); err != nil {
				return
			}

		case <-ticker.C:
			c.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// handleMessage processes incoming WebSocket messages
func (c *Client) handleMessage(message []byte) {
	var wsMsg domain.WSMessage
	if err := json.Unmarshal(message, &wsMsg); err != nil {
		c.logger.WithError(err).Error("Failed to unmarshal message")
		c.sendError("INVALID_MESSAGE", "Invalid message format")
		return
	}

	c.logger.WithFields(logrus.Fields{
		"type":       wsMsg.Type,
		"user_id":    c.UserID,
		"session_id": c.SessionID,
	}).Debug("Received message")

	switch wsMsg.Type {
	case domain.MessageTypeHeartbeat:
		c.handleHeartbeat(wsMsg)
	case domain.MessageTypePresenceUpdate:
		c.handlePresenceUpdate(wsMsg)
	case domain.MessageTypeActivityUpdate:
		c.handleActivityUpdate(wsMsg)
	case domain.MessageTypeSubscribe:
		c.handleSubscribe(wsMsg)
	case domain.MessageTypeUnsubscribe:
		c.handleUnsubscribe(wsMsg)
	default:
		c.sendError("UNKNOWN_MESSAGE_TYPE", fmt.Sprintf("Unknown message type: %s", wsMsg.Type))
	}
}

// handleHeartbeat processes heartbeat messages
func (c *Client) handleHeartbeat(msg domain.WSMessage) {
	c.mu.Lock()
	c.lastHeartbeat = time.Now()
	c.mu.Unlock()

	if err := c.service.ProcessHeartbeat(c.ctx, c.SessionID); err != nil {
		c.logger.WithError(err).Error("Failed to process heartbeat")
		return
	}

	// Send acknowledgment
	c.sendAck(msg.RequestID)
}

// handlePresenceUpdate processes presence status changes
func (c *Client) handlePresenceUpdate(msg domain.WSMessage) {
	data, ok := msg.Data.(map[string]interface{})
	if !ok {
		c.sendError("INVALID_DATA", "Invalid presence update data")
		return
	}

	statusStr, ok := data["status"].(string)
	if !ok {
		c.sendError("INVALID_STATUS", "Status field is required")
		return
	}

	status := domain.PresenceStatus(statusStr)
	if err := c.service.UpdateSessionStatus(c.ctx, c.SessionID, status); err != nil {
		c.logger.WithError(err).Error("Failed to update session status")
		c.sendError("UPDATE_FAILED", "Failed to update presence status")
		return
	}

	c.sendAck(msg.RequestID)
}

// handleActivityUpdate processes activity updates (e.g., typing)
func (c *Client) handleActivityUpdate(msg domain.WSMessage) {
	data, ok := msg.Data.(map[string]interface{})
	if !ok {
		c.sendError("INVALID_DATA", "Invalid activity update data")
		return
	}

	activityStr, _ := data["activity"].(string)
	channelID, _ := data["channel_id"].(string)

	activity := domain.ActivityStatus(activityStr)
	if err := c.service.UpdateActivity(c.ctx, c.UserID, channelID, activity); err != nil {
		c.logger.WithError(err).Error("Failed to update activity")
		c.sendError("UPDATE_FAILED", "Failed to update activity")
		return
	}

	c.sendAck(msg.RequestID)
}

// handleSubscribe subscribes to presence updates for specified users
func (c *Client) handleSubscribe(msg domain.WSMessage) {
	var subReq domain.SubscribeRequest
	dataBytes, _ := json.Marshal(msg.Data)
	if err := json.Unmarshal(dataBytes, &subReq); err != nil {
		c.sendError("INVALID_DATA", "Invalid subscribe request")
		return
	}

	c.mu.Lock()
	for _, userID := range subReq.UserIDs {
		c.subscriptions[userID] = true
	}
	c.mu.Unlock()

	c.logger.WithFields(logrus.Fields{
		"user_id":       c.UserID,
		"subscribed_to": subReq.UserIDs,
	}).Info("Client subscribed to presence updates")

	c.sendAck(msg.RequestID)
}

// handleUnsubscribe unsubscribes from presence updates
func (c *Client) handleUnsubscribe(msg domain.WSMessage) {
	var subReq domain.SubscribeRequest
	dataBytes, _ := json.Marshal(msg.Data)
	if err := json.Unmarshal(dataBytes, &subReq); err != nil {
		c.sendError("INVALID_DATA", "Invalid unsubscribe request")
		return
	}

	c.mu.Lock()
	for _, userID := range subReq.UserIDs {
		delete(c.subscriptions, userID)
	}
	c.mu.Unlock()

	c.logger.WithFields(logrus.Fields{
		"user_id":           c.UserID,
		"unsubscribed_from": subReq.UserIDs,
	}).Info("Client unsubscribed from presence updates")

	c.sendAck(msg.RequestID)
}

// SendPresenceUpdate sends a presence update to the client if subscribed
func (c *Client) SendPresenceUpdate(update *domain.PresenceUpdate) {
	c.mu.RLock()
	subscribed := c.subscriptions[update.UserID]
	c.mu.RUnlock()

	if !subscribed {
		return
	}

	msg := domain.WSMessage{
		Type:      domain.MessageTypePresenceUpdate,
		Data:      update,
		Timestamp: time.Now().Unix(),
	}

	data, err := json.Marshal(msg)
	if err != nil {
		c.logger.WithError(err).Error("Failed to marshal presence update")
		return
	}

	select {
	case c.Send <- data:
	case <-time.After(5 * time.Second):
		// Timeout to prevent blocking
		c.logger.Warn("Failed to send presence update: timeout")
	case <-c.ctx.Done():
		// Client is closing
		return
	default:
		c.logger.Warn("Client send buffer full, closing connection")
		c.hub.Unregister <- c
	}
}

// sendAck sends an acknowledgment message
func (c *Client) sendAck(requestID string) {
	msg := domain.WSMessage{
		Type:      domain.MessageTypeAck,
		Timestamp: time.Now().Unix(),
		RequestID: requestID,
	}
	c.sendMessage(msg)
}

// sendError sends an error message to the client
func (c *Client) sendError(code, message string) {
	errResp := domain.ErrorResponse{
		Code:    code,
		Message: message,
	}

	msg := domain.WSMessage{
		Type:      domain.MessageTypeError,
		Data:      errResp,
		Timestamp: time.Now().Unix(),
	}

	c.sendMessage(msg)
}

// sendMessage sends a message to the client
func (c *Client) sendMessage(msg domain.WSMessage) {
	data, err := json.Marshal(msg)
	if err != nil {
		c.logger.WithError(err).Error("Failed to marshal message")
		return
	}

	select {
	case c.Send <- data:
	default:
		c.logger.Warn("Failed to send message, buffer full")
	}
}

// Close gracefully closes the client connection
func (c *Client) Close() {
	c.cancel()
	close(c.Send)
}
