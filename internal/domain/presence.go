package domain

import (
	"time"
)

// PresenceStatus represents the current status of a user
type PresenceStatus string

const (
	StatusOnline  PresenceStatus = "online"
	StatusOffline PresenceStatus = "offline"
	StatusAway    PresenceStatus = "away"
	StatusIdle    PresenceStatus = "idle"
	StatusInCall  PresenceStatus = "in_call"
)

// ActivityStatus represents ephemeral activities
type ActivityStatus string

const (
	ActivityTyping ActivityStatus = "typing"
	ActivityIdle   ActivityStatus = "idle"
)

// Session represents a single connection session for a user
type Session struct {
	SessionID     string         `json:"session_id"`
	UserID        string         `json:"user_id"`
	Status        PresenceStatus `json:"status"`
	DeviceType    string         `json:"device_type"` // mobile, web, desktop
	ConnectedAt   time.Time      `json:"connected_at"`
	LastHeartbeat time.Time      `json:"last_heartbeat"`
	IPAddress     string         `json:"ip_address,omitempty"`
}

// UserPresence aggregates all sessions for a user
type UserPresence struct {
	UserID        string         `json:"user_id"`
	Status        PresenceStatus `json:"status"` // Effective status
	LastActive    time.Time      `json:"last_active"`
	Sessions      []Session      `json:"sessions"`
	TotalSessions int            `json:"total_sessions"`
}

// PresenceUpdate represents a presence change event
type PresenceUpdate struct {
	UserID         string         `json:"user_id"`
	Status         PresenceStatus `json:"status"`
	PreviousStatus PresenceStatus `json:"previous_status,omitempty"`
	SessionID      string         `json:"session_id,omitempty"`
	Timestamp      time.Time      `json:"timestamp"`
}

// ActivityUpdate represents ephemeral activity events (e.g., typing)
type ActivityUpdate struct {
	UserID    string         `json:"user_id"`
	Activity  ActivityStatus `json:"activity"`
	ChannelID string         `json:"channel_id,omitempty"`
	Timestamp time.Time      `json:"timestamp"`
}

// HeartbeatMessage represents a heartbeat from client
type HeartbeatMessage struct {
	SessionID string    `json:"session_id"`
	Timestamp time.Time `json:"timestamp"`
}

// IsActive checks if the session is still active based on timeout
func (s *Session) IsActive(timeout time.Duration) bool {
	return time.Since(s.LastHeartbeat) < timeout
}

// DetermineEffectiveStatus determines the overall status from multiple sessions
func DetermineEffectiveStatus(sessions []Session, timeout time.Duration) PresenceStatus {
	if len(sessions) == 0 {
		return StatusOffline
	}

	hasOnline := false
	hasAway := false
	hasInCall := false

	for _, session := range sessions {
		if !session.IsActive(timeout) {
			continue
		}

		switch session.Status {
		case StatusOnline:
			hasOnline = true
		case StatusInCall:
			hasInCall = true
		case StatusAway:
			hasAway = true
		}
	}

	// Priority: in_call > online > away > offline
	if hasInCall {
		return StatusInCall
	}
	if hasOnline {
		return StatusOnline
	}
	if hasAway {
		return StatusAway
	}

	return StatusOffline
}
