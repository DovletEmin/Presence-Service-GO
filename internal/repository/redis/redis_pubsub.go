package redis

import (
	"context"
	"encoding/json"
	"fmt"

	"presence-service/config"
	"presence-service/internal/domain"

	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
)

type RedisPubSub struct {
	client *redis.Client
	pubsub *redis.PubSub
	logger *logrus.Logger
}

func NewRedisPubSub(cfg *config.RedisConfig, logger *logrus.Logger) (*RedisPubSub, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		Password: cfg.Password,
		DB:       cfg.DB,
	})

	ctx := context.Background()
	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to Redis: %w", err)
	}

	return &RedisPubSub{
		client: client,
		logger: logger,
	}, nil
}

func (r *RedisPubSub) PublishPresenceUpdate(ctx context.Context, update *domain.PresenceUpdate) error {
	channel := presenceChannelPrefix + update.UserID
	data, err := json.Marshal(update)
	if err != nil {
		return fmt.Errorf("failed to marshal presence update: %w", err)
	}

	if err := r.client.Publish(ctx, channel, data).Err(); err != nil {
		return fmt.Errorf("failed to publish presence update: %w", err)
	}

	// Also publish to global channel for subscribers listening to all updates
	globalChannel := presenceChannelPrefix + "all"
	r.client.Publish(ctx, globalChannel, data)

	r.logger.WithFields(logrus.Fields{
		"user_id": update.UserID,
		"status":  update.Status,
		"channel": channel,
	}).Debug("Published presence update")

	return nil
}

func (r *RedisPubSub) PublishActivityUpdate(ctx context.Context, update *domain.ActivityUpdate) error {
	channel := activityChannelPrefix + update.ChannelID
	data, err := json.Marshal(update)
	if err != nil {
		return fmt.Errorf("failed to marshal activity update: %w", err)
	}

	if err := r.client.Publish(ctx, channel, data).Err(); err != nil {
		return fmt.Errorf("failed to publish activity update: %w", err)
	}

	r.logger.WithFields(logrus.Fields{
		"user_id":    update.UserID,
		"activity":   update.Activity,
		"channel_id": update.ChannelID,
	}).Debug("Published activity update")

	return nil
}

func (r *RedisPubSub) SubscribeToPresence(ctx context.Context, userIDs []string) (<-chan *domain.PresenceUpdate, error) {
	channels := make([]string, len(userIDs))
	for i, userID := range userIDs {
		channels[i] = presenceChannelPrefix + userID
	}

	pubsub := r.client.Subscribe(ctx, channels...)
	updateChan := make(chan *domain.PresenceUpdate, 100)

	go func() {
		defer close(updateChan)
		ch := pubsub.Channel()

		for msg := range ch {
			var update domain.PresenceUpdate
			if err := json.Unmarshal([]byte(msg.Payload), &update); err != nil {
				r.logger.WithError(err).Error("Failed to unmarshal presence update")
				continue
			}

			select {
			case updateChan <- &update:
			case <-ctx.Done():
				return
			}
		}
	}()

	return updateChan, nil
}

func (r *RedisPubSub) SubscribeToActivity(ctx context.Context, channelIDs []string) (<-chan *domain.ActivityUpdate, error) {
	channels := make([]string, len(channelIDs))
	for i, channelID := range channelIDs {
		channels[i] = activityChannelPrefix + channelID
	}

	pubsub := r.client.Subscribe(ctx, channels...)
	updateChan := make(chan *domain.ActivityUpdate, 100)

	go func() {
		defer close(updateChan)
		ch := pubsub.Channel()

		for msg := range ch {
			var update domain.ActivityUpdate
			if err := json.Unmarshal([]byte(msg.Payload), &update); err != nil {
				r.logger.WithError(err).Error("Failed to unmarshal activity update")
				continue
			}

			select {
			case updateChan <- &update:
			case <-ctx.Done():
				return
			}
		}
	}()

	return updateChan, nil
}

func (r *RedisPubSub) Close() error {
	if r.pubsub != nil {
		if err := r.pubsub.Close(); err != nil {
			return err
		}
	}
	return r.client.Close()
}
