package service

import (
	"context"
	"fmt"
	"time"

	"presence-service/config"
	"presence-service/internal/domain"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

type presenceService struct {
	repo   domain.PresenceRepository
	pubsub domain.PubSubService
	config *config.PresenceConfig
	logger *logrus.Logger
}

func NewPresenceService(
	repo domain.PresenceRepository,
	pubsub domain.PubSubService,
	cfg *config.PresenceConfig,
	logger *logrus.Logger,
) domain.PresenceService {
	return &presenceService{
		repo:   repo,
		pubsub: pubsub,
		config: cfg,
		logger: logger,
	}
}

func (s *presenceService) RegisterSession(ctx context.Context, userID, deviceType, ipAddress string) (*domain.Session, error) {
	// Check session limit
	existingSessions, err := s.repo.GetUserSessions(ctx, userID)
	if err != nil {
		s.logger.WithError(err).Error("Failed to get existing sessions")
	}

	if len(existingSessions) >= s.config.MaxSessionsPerUser {
		return nil, fmt.Errorf("maximum sessions limit reached for user")
	}

	// Create new session
	session := &domain.Session{
		SessionID:     uuid.New().String(),
		UserID:        userID,
		Status:        domain.StatusOnline,
		DeviceType:    deviceType,
		ConnectedAt:   time.Now(),
		LastHeartbeat: time.Now(),
		IPAddress:     ipAddress,
	}

	if err := s.repo.SaveSession(ctx, session); err != nil {
		return nil, fmt.Errorf("failed to save session: %w", err)
	}

	s.logger.WithFields(logrus.Fields{
		"session_id":  session.SessionID,
		"user_id":     userID,
		"device_type": deviceType,
	}).Info("Session registered")

	// Update user presence
	if err := s.updateUserPresence(ctx, userID); err != nil {
		s.logger.WithError(err).Error("Failed to update user presence")
	}

	return session, nil
}

func (s *presenceService) UnregisterSession(ctx context.Context, sessionID string) error {
	session, err := s.repo.GetSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("failed to get session: %w", err)
	}

	if err := s.repo.DeleteSession(ctx, sessionID); err != nil {
		return fmt.Errorf("failed to delete session: %w", err)
	}

	s.logger.WithFields(logrus.Fields{
		"session_id": sessionID,
		"user_id":    session.UserID,
	}).Info("Session unregistered")

	// Update user presence
	if err := s.updateUserPresence(ctx, session.UserID); err != nil {
		s.logger.WithError(err).Error("Failed to update user presence")
	}

	return nil
}

func (s *presenceService) ProcessHeartbeat(ctx context.Context, sessionID string) error {
	session, err := s.repo.GetSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("session not found: %w", err)
	}

	// Update last heartbeat
	session.LastHeartbeat = time.Now()
	if err := s.repo.SaveSession(ctx, session); err != nil {
		return fmt.Errorf("failed to update session: %w", err)
	}

	s.logger.WithFields(logrus.Fields{
		"session_id": sessionID,
		"user_id":    session.UserID,
	}).Debug("Heartbeat processed")

	return nil
}

func (s *presenceService) UpdateSessionStatus(ctx context.Context, sessionID string, status domain.PresenceStatus) error {
	session, err := s.repo.GetSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("failed to get session: %w", err)
	}

	previousStatus := session.Status
	session.Status = status
	session.LastHeartbeat = time.Now()

	if err := s.repo.SaveSession(ctx, session); err != nil {
		return fmt.Errorf("failed to update session: %w", err)
	}

	s.logger.WithFields(logrus.Fields{
		"session_id":      sessionID,
		"user_id":         session.UserID,
		"previous_status": previousStatus,
		"new_status":      status,
	}).Info("Session status updated")

	// Update user presence
	if err := s.updateUserPresence(ctx, session.UserID); err != nil {
		s.logger.WithError(err).Error("Failed to update user presence")
	}

	return nil
}

func (s *presenceService) GetUserPresence(ctx context.Context, userID string) (*domain.UserPresence, error) {
	sessions, err := s.repo.GetUserSessions(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get sessions: %w", err)
	}

	effectiveStatus := domain.DetermineEffectiveStatus(sessions, s.config.HeartbeatTimeout)

	var lastActive time.Time
	for _, session := range sessions {
		if session.LastHeartbeat.After(lastActive) {
			lastActive = session.LastHeartbeat
		}
	}

	presence := &domain.UserPresence{
		UserID:        userID,
		Status:        effectiveStatus,
		LastActive:    lastActive,
		Sessions:      sessions,
		TotalSessions: len(sessions),
	}

	return presence, nil
}

func (s *presenceService) GetMultiplePresences(ctx context.Context, userIDs []string) (map[string]*domain.UserPresence, error) {
	result := make(map[string]*domain.UserPresence)

	for _, userID := range userIDs {
		presence, err := s.GetUserPresence(ctx, userID)
		if err != nil {
			s.logger.WithError(err).WithField("user_id", userID).Warn("Failed to get user presence")
			continue
		}
		result[userID] = presence
	}

	return result, nil
}

func (s *presenceService) UpdateActivity(ctx context.Context, userID, channelID string, activity domain.ActivityStatus) error {
	update := &domain.ActivityUpdate{
		UserID:    userID,
		Activity:  activity,
		ChannelID: channelID,
		Timestamp: time.Now(),
	}

	if err := s.pubsub.PublishActivityUpdate(ctx, update); err != nil {
		return fmt.Errorf("failed to publish activity update: %w", err)
	}

	s.logger.WithFields(logrus.Fields{
		"user_id":    userID,
		"channel_id": channelID,
		"activity":   activity,
	}).Debug("Activity updated")

	return nil
}

func (s *presenceService) CleanupExpiredSessions(ctx context.Context) error {
	expiredSessions, err := s.repo.GetExpiredSessions(ctx, s.config.HeartbeatTimeout)
	if err != nil {
		return fmt.Errorf("failed to get expired sessions: %w", err)
	}

	for _, session := range expiredSessions {
		if err := s.repo.DeleteSession(ctx, session.SessionID); err != nil {
			s.logger.WithError(err).WithField("session_id", session.SessionID).Error("Failed to delete expired session")
			continue
		}

		s.logger.WithFields(logrus.Fields{
			"session_id": session.SessionID,
			"user_id":    session.UserID,
		}).Info("Expired session cleaned up")

		// Update user presence
		if err := s.updateUserPresence(ctx, session.UserID); err != nil {
			s.logger.WithError(err).Error("Failed to update user presence after cleanup")
		}
	}

	if len(expiredSessions) > 0 {
		s.logger.WithField("count", len(expiredSessions)).Info("Cleaned up expired sessions")
	}

	return nil
}

// Internal helper to update and broadcast user presence
func (s *presenceService) updateUserPresence(ctx context.Context, userID string) error {
	// Get previous status BEFORE calculating new one
	previousPresence, _ := s.repo.GetUserPresence(ctx, userID)
	var previousStatus domain.PresenceStatus
	if previousPresence != nil {
		previousStatus = previousPresence.Status
	}

	// Calculate new presence
	presence, err := s.GetUserPresence(ctx, userID)
	if err != nil {
		return err
	}

	// Save presence
	if err := s.repo.SaveUserPresence(ctx, presence); err != nil {
		return err
	}

	// Publish update only if status changed
	if previousStatus != presence.Status || previousPresence == nil {
		update := &domain.PresenceUpdate{
			UserID:         userID,
			Status:         presence.Status,
			PreviousStatus: previousStatus,
			Timestamp:      time.Now(),
		}

		if err := s.pubsub.PublishPresenceUpdate(ctx, update); err != nil {
			return err
		}

		s.logger.WithFields(logrus.Fields{
			"user_id":         userID,
			"status":          presence.Status,
			"previous_status": previousStatus,
		}).Info("Presence update broadcast")
	}

	return nil
}
