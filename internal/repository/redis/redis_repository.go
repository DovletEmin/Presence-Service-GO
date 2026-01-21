package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"presence-service/config"
	"presence-service/internal/domain"

	"github.com/redis/go-redis/v9"
)

const (
	sessionKeyPrefix      = "session:"
	userPresenceKeyPrefix = "user:presence:"
	sessionsByUserKey     = "user:sessions:"
	presenceChannelPrefix = "presence:updates:"
	activityChannelPrefix = "activity:updates:"
)

type RedisRepository struct {
	client *redis.Client
	ctx    context.Context
}

func NewRedisRepository(cfg *config.RedisConfig) (*RedisRepository, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		Password: cfg.Password,
		DB:       cfg.DB,
	})

	ctx := context.Background()
	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to Redis: %w", err)
	}

	return &RedisRepository{
		client: client,
		ctx:    ctx,
	}, nil
}

func (r *RedisRepository) SaveSession(ctx context.Context, session *domain.Session) error {
	key := sessionKeyPrefix + session.SessionID
	data, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("failed to marshal session: %w", err)
	}

	// Save session with TTL
	if err := r.client.Set(ctx, key, data, 2*time.Hour).Err(); err != nil {
		return fmt.Errorf("failed to save session: %w", err)
	}

	// Add to user's session set
	userSessionsKey := sessionsByUserKey + session.UserID
	if err := r.client.SAdd(ctx, userSessionsKey, session.SessionID).Err(); err != nil {
		return fmt.Errorf("failed to add session to user set: %w", err)
	}
	r.client.Expire(ctx, userSessionsKey, 2*time.Hour)

	return nil
}

func (r *RedisRepository) GetSession(ctx context.Context, sessionID string) (*domain.Session, error) {
	key := sessionKeyPrefix + sessionID
	data, err := r.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return nil, fmt.Errorf("session not found")
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get session: %w", err)
	}

	var session domain.Session
	if err := json.Unmarshal([]byte(data), &session); err != nil {
		return nil, fmt.Errorf("failed to unmarshal session: %w", err)
	}

	return &session, nil
}

func (r *RedisRepository) DeleteSession(ctx context.Context, sessionID string) error {
	// Get session first to find userID
	session, err := r.GetSession(ctx, sessionID)
	if err != nil {
		return err
	}

	// Delete session key
	key := sessionKeyPrefix + sessionID
	if err := r.client.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("failed to delete session: %w", err)
	}

	// Remove from user's session set
	userSessionsKey := sessionsByUserKey + session.UserID
	if err := r.client.SRem(ctx, userSessionsKey, sessionID).Err(); err != nil {
		return fmt.Errorf("failed to remove session from user set: %w", err)
	}

	return nil
}

func (r *RedisRepository) GetUserSessions(ctx context.Context, userID string) ([]domain.Session, error) {
	userSessionsKey := sessionsByUserKey + userID
	sessionIDs, err := r.client.SMembers(ctx, userSessionsKey).Result()
	if err != nil {
		return nil, fmt.Errorf("failed to get user sessions: %w", err)
	}

	sessions := make([]domain.Session, 0, len(sessionIDs))
	for _, sessionID := range sessionIDs {
		session, err := r.GetSession(ctx, sessionID)
		if err != nil {
			// Session might have expired, remove from set
			r.client.SRem(ctx, userSessionsKey, sessionID)
			continue
		}
		sessions = append(sessions, *session)
	}

	return sessions, nil
}

func (r *RedisRepository) SaveUserPresence(ctx context.Context, presence *domain.UserPresence) error {
	key := userPresenceKeyPrefix + presence.UserID
	data, err := json.Marshal(presence)
	if err != nil {
		return fmt.Errorf("failed to marshal presence: %w", err)
	}

	if err := r.client.Set(ctx, key, data, 1*time.Hour).Err(); err != nil {
		return fmt.Errorf("failed to save presence: %w", err)
	}

	return nil
}

func (r *RedisRepository) GetUserPresence(ctx context.Context, userID string) (*domain.UserPresence, error) {
	key := userPresenceKeyPrefix + userID
	data, err := r.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return nil, fmt.Errorf("presence not found")
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get presence: %w", err)
	}

	var presence domain.UserPresence
	if err := json.Unmarshal([]byte(data), &presence); err != nil {
		return nil, fmt.Errorf("failed to unmarshal presence: %w", err)
	}

	return &presence, nil
}

func (r *RedisRepository) GetMultiplePresences(ctx context.Context, userIDs []string) (map[string]*domain.UserPresence, error) {
	result := make(map[string]*domain.UserPresence)

	pipe := r.client.Pipeline()
	cmds := make(map[string]*redis.StringCmd)

	for _, userID := range userIDs {
		key := userPresenceKeyPrefix + userID
		cmds[userID] = pipe.Get(ctx, key)
	}

	_, err := pipe.Exec(ctx)
	if err != nil && err != redis.Nil {
		// Ignore redis.Nil, as some users might not have presence data
	}

	for userID, cmd := range cmds {
		data, err := cmd.Result()
		if err == redis.Nil {
			continue
		}
		if err != nil {
			continue
		}

		var presence domain.UserPresence
		if err := json.Unmarshal([]byte(data), &presence); err != nil {
			continue
		}
		result[userID] = &presence
	}

	return result, nil
}

func (r *RedisRepository) GetExpiredSessions(ctx context.Context, timeout time.Duration) ([]domain.Session, error) {
	// This is a scan operation, in production you might want to maintain a sorted set by last_heartbeat
	var expiredSessions []domain.Session

	iter := r.client.Scan(ctx, 0, sessionKeyPrefix+"*", 0).Iterator()
	for iter.Next(ctx) {
		sessionID := iter.Val()[len(sessionKeyPrefix):]
		session, err := r.GetSession(ctx, sessionID)
		if err != nil {
			continue
		}

		if !session.IsActive(timeout) {
			expiredSessions = append(expiredSessions, *session)
		}
	}

	if err := iter.Err(); err != nil {
		return nil, fmt.Errorf("failed to scan sessions: %w", err)
	}

	return expiredSessions, nil
}

func (r *RedisRepository) Close() error {
	return r.client.Close()
}
