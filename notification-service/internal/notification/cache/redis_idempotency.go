package cache

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/Asylann/notification-service/internal/notification/model"
)

const keyPrefix = "notification:processed:"

// RedisIdempotencyRepo implements model.MessageRepository using Redis.
type RedisIdempotencyRepo struct {
	client *redis.Client
	ttl    time.Duration
}

func NewRedisIdempotencyRepo(client *redis.Client, ttl time.Duration) model.MessageRepository {
	return &RedisIdempotencyRepo{client: client, ttl: ttl}
}

// IsProcessed returns true if the message_id already exists in Redis.
func (r *RedisIdempotencyRepo) IsProcessed(ctx context.Context, messageID string) (bool, error) {
	exists, err := r.client.Exists(ctx, key(messageID)).Result()
	if err != nil {
		return false, fmt.Errorf("redis EXISTS: %w", err)
	}
	return exists > 0, nil
}

// MarkProcessed stores the message_id with the configured TTL.
func (r *RedisIdempotencyRepo) MarkProcessed(ctx context.Context, messageID string) error {
	return r.client.Set(ctx, key(messageID), "1", r.ttl).Err()
}

func key(id string) string { return keyPrefix + id }
