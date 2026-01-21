package websocket

import (
	"net/http"

	"presence-service/internal/domain"
	"presence-service/internal/validator"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/sirupsen/logrus"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		// In production, implement proper origin checking
		return true
	},
}

// Handler handles WebSocket connections
type Handler struct {
	hub     *Hub
	service domain.PresenceService
	logger  *logrus.Logger
}

// NewHandler creates a new WebSocket handler
func NewHandler(hub *Hub, service domain.PresenceService, logger *logrus.Logger) *Handler {
	return &Handler{
		hub:     hub,
		service: service,
		logger:  logger,
	}
}

// ServeWS handles WebSocket requests from clients
func (h *Handler) ServeWS(w http.ResponseWriter, r *http.Request) {
	// Extract user ID from query parameters or JWT token
	// In production, implement proper authentication
	userID := r.URL.Query().Get("user_id")
	if userID == "" {
		http.Error(w, "user_id is required", http.StatusBadRequest)
		return
	}

	// Validate user ID
	if err := validator.ValidateUserID(userID); err != nil {
		http.Error(w, "invalid user_id format", http.StatusBadRequest)
		return
	}

	// Upgrade connection to WebSocket
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.logger.WithError(err).Error("Failed to upgrade connection")
		return
	}

	// Create client
	clientID := uuid.New().String()
	client := NewClient(clientID, userID, conn, h.hub, h.service, h.logger)

	// Register client
	h.hub.Register <- client

	// Start client goroutines
	go client.WritePump()
	go client.ReadPump()

	h.logger.WithFields(logrus.Fields{
		"client_id":   clientID,
		"user_id":     userID,
		"remote_addr": r.RemoteAddr,
	}).Info("WebSocket connection established")
}
