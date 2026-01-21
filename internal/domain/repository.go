package domain

import (
	"context"
	"time"
)

// PresenceRepository defines the interface for presence data storage
type PresenceRepository interface {
	// Session Management
	SaveSession(ctx context.Context, session *Session) error
	GetSession(ctx context.Context, sessionID string) (*Session, error)
	DeleteSession(ctx context.Context, sessionID string) error
	GetUserSessions(ctx context.Context, userID string) ([]Session, error)

	// User Presence
	SaveUserPresence(ctx context.Context, presence *UserPresence) error
	GetUserPresence(ctx context.Context, userID string) (*UserPresence, error)

	// Bulk Operations
	GetMultiplePresences(ctx context.Context, userIDs []string) (map[string]*UserPresence, error)

	// Cleanup
	GetExpiredSessions(ctx context.Context, timeout time.Duration) ([]Session, error)
}

// PubSubService defines the interface for pub/sub operations
type PubSubService interface {
	// Publishing
	PublishPresenceUpdate(ctx context.Context, update *PresenceUpdate) error
	PublishActivityUpdate(ctx context.Context, update *ActivityUpdate) error

	// Subscribing
	SubscribeToPresence(ctx context.Context, userIDs []string) (<-chan *PresenceUpdate, error)
	SubscribeToActivity(ctx context.Context, channelIDs []string) (<-chan *ActivityUpdate, error)

	// Close
	Close() error
}

// PresenceService defines the business logic interface
type PresenceService interface {
	// Session Lifecycle
	RegisterSession(ctx context.Context, userID, deviceType, ipAddress string) (*Session, error)
	UnregisterSession(ctx context.Context, sessionID string) error

	// Heartbeat
	ProcessHeartbeat(ctx context.Context, sessionID string) error

	// Status Management
	UpdateSessionStatus(ctx context.Context, sessionID string, status PresenceStatus) error
	GetUserPresence(ctx context.Context, userID string) (*UserPresence, error)
	GetMultiplePresences(ctx context.Context, userIDs []string) (map[string]*UserPresence, error)

	// Activity
	UpdateActivity(ctx context.Context, userID, channelID string, activity ActivityStatus) error

	// Cleanup
	CleanupExpiredSessions(ctx context.Context) error
}
