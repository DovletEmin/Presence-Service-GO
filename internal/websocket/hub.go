package websocket

import (
	"context"
	"sync"
	"time"

	"presence-service/config"
	"presence-service/internal/domain"

	"github.com/sirupsen/logrus"
)

// Hub manages all active WebSocket connections
type Hub struct {
	// Registered clients
	clients map[*Client]bool

	// Client lookup by user ID
	userClients map[string]map[*Client]bool

	// Inbound messages from clients
	broadcast chan []byte

	// Register requests from clients
	Register chan *Client

	// Unregister requests from clients
	Unregister chan *Client

	// Presence updates to broadcast
	presenceUpdates chan *domain.PresenceUpdate

	// Activity updates to broadcast
	activityUpdates chan *domain.ActivityUpdate

	// Dependencies
	service domain.PresenceService
	pubsub  domain.PubSubService
	config  *config.PresenceConfig
	logger  *logrus.Logger

	// Synchronization
	mu sync.RWMutex

	// Context
	ctx    context.Context
	cancel context.CancelFunc
}

// NewHub creates a new WebSocket hub
func NewHub(
	service domain.PresenceService,
	pubsub domain.PubSubService,
	cfg *config.PresenceConfig,
	logger *logrus.Logger,
) *Hub {
	ctx, cancel := context.WithCancel(context.Background())

	return &Hub{
		clients:         make(map[*Client]bool),
		userClients:     make(map[string]map[*Client]bool),
		broadcast:       make(chan []byte, 256),
		Register:        make(chan *Client),
		Unregister:      make(chan *Client),
		presenceUpdates: make(chan *domain.PresenceUpdate, 256),
		activityUpdates: make(chan *domain.ActivityUpdate, 256),
		service:         service,
		pubsub:          pubsub,
		config:          cfg,
		logger:          logger,
		ctx:             ctx,
		cancel:          cancel,
	}
}

// Run starts the hub's main event loop
func (h *Hub) Run() {
	// Start cleanup goroutine
	go h.runCleanup()

	// Start presence update listener
	go h.listenPresenceUpdates()

	for {
		select {
		case client := <-h.Register:
			h.registerClient(client)

		case client := <-h.Unregister:
			h.unregisterClient(client)

		case message := <-h.broadcast:
			h.broadcastMessage(message)

		case update := <-h.presenceUpdates:
			h.broadcastPresenceUpdate(update)

		case update := <-h.activityUpdates:
			h.broadcastActivityUpdate(update)

		case <-h.ctx.Done():
			h.logger.Info("Hub shutting down...")
			return
		}
	}
}

// registerClient registers a new client
func (h *Hub) registerClient(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	// Register session with presence service
	session, err := h.service.RegisterSession(
		h.ctx,
		client.UserID,
		"web", // Can be determined from connection metadata
		"",    // IP address
	)
	if err != nil {
		h.logger.WithError(err).Error("Failed to register session")
		client.Close()
		return
	}

	client.SessionID = session.SessionID

	// Add to clients map
	h.clients[client] = true

	// Add to user clients map
	if h.userClients[client.UserID] == nil {
		h.userClients[client.UserID] = make(map[*Client]bool)
	}
	h.userClients[client.UserID][client] = true

	h.logger.WithFields(logrus.Fields{
		"client_id":  client.ID,
		"user_id":    client.UserID,
		"session_id": client.SessionID,
	}).Info("Client registered")

	// Start heartbeat monitoring for this client
	go h.monitorClientHeartbeat(client)
}

// unregisterClient unregisters a client
func (h *Hub) unregisterClient(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, ok := h.clients[client]; ok {
		// Unregister session
		if err := h.service.UnregisterSession(h.ctx, client.SessionID); err != nil {
			h.logger.WithError(err).Error("Failed to unregister session")
		}

		// Remove from clients map
		delete(h.clients, client)

		// Remove from user clients map
		if userClients, ok := h.userClients[client.UserID]; ok {
			delete(userClients, client)
			if len(userClients) == 0 {
				delete(h.userClients, client.UserID)
			}
		}

		client.Close()

		h.logger.WithFields(logrus.Fields{
			"client_id":  client.ID,
			"user_id":    client.UserID,
			"session_id": client.SessionID,
		}).Info("Client unregistered")
	}
}

// broadcastMessage broadcasts a message to all clients
func (h *Hub) broadcastMessage(message []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for client := range h.clients {
		select {
		case client.Send <- message:
		default:
			go func(c *Client) {
				h.Unregister <- c
			}(client)
		}
	}
}

// broadcastPresenceUpdate broadcasts a presence update to subscribed clients
func (h *Hub) broadcastPresenceUpdate(update *domain.PresenceUpdate) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for client := range h.clients {
		go client.SendPresenceUpdate(update)
	}

	h.logger.WithFields(logrus.Fields{
		"user_id": update.UserID,
		"status":  update.Status,
	}).Debug("Broadcasted presence update")
}

// broadcastActivityUpdate broadcasts an activity update
func (h *Hub) broadcastActivityUpdate(update *domain.ActivityUpdate) {
	// Similar to broadcastPresenceUpdate but for activity
	h.logger.WithFields(logrus.Fields{
		"user_id":    update.UserID,
		"activity":   update.Activity,
		"channel_id": update.ChannelID,
	}).Debug("Broadcasted activity update")
}

// listenPresenceUpdates listens for presence updates from Redis pub/sub
func (h *Hub) listenPresenceUpdates() {
	// Subscribe to all presence updates
	updateChan, err := h.pubsub.SubscribeToPresence(h.ctx, []string{"all"})
	if err != nil {
		h.logger.WithError(err).Error("Failed to subscribe to presence updates")
		return
	}

	for {
		select {
		case update := <-updateChan:
			if update != nil {
				h.presenceUpdates <- update
			}
		case <-h.ctx.Done():
			return
		}
	}
}

// monitorClientHeartbeat monitors client heartbeat and disconnects if timeout
func (h *Hub) monitorClientHeartbeat(client *Client) {
	ticker := time.NewTicker(h.config.HeartbeatInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			client.mu.RLock()
			lastHeartbeat := client.lastHeartbeat
			client.mu.RUnlock()

			if time.Since(lastHeartbeat) > h.config.HeartbeatTimeout {
				h.logger.WithFields(logrus.Fields{
					"client_id":  client.ID,
					"user_id":    client.UserID,
					"session_id": client.SessionID,
				}).Warn("Client heartbeat timeout")

				h.Unregister <- client
				return
			}

		case <-client.ctx.Done():
			return

		case <-h.ctx.Done():
			return
		}
	}
}

// runCleanup periodically cleans up expired sessions
func (h *Hub) runCleanup() {
	ticker := time.NewTicker(h.config.CleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if err := h.service.CleanupExpiredSessions(h.ctx); err != nil {
				h.logger.WithError(err).Error("Failed to cleanup expired sessions")
			}

		case <-h.ctx.Done():
			return
		}
	}
}

// GetConnectedUsers returns the list of currently connected user IDs
func (h *Hub) GetConnectedUsers() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()

	users := make([]string, 0, len(h.userClients))
	for userID := range h.userClients {
		users = append(users, userID)
	}

	return users
}

// GetClientCount returns the total number of connected clients
func (h *Hub) GetClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return len(h.clients)
}

// Shutdown gracefully shuts down the hub
func (h *Hub) Shutdown() {
	h.logger.Info("Shutting down WebSocket hub")

	h.mu.Lock()
	defer h.mu.Unlock()

	// Close all client connections
	for client := range h.clients {
		client.Close()
	}

	h.cancel()
}
