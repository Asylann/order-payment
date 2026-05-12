package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/Asylann/order-service/internal/order/model"
)

const keyPrefix = "order:"

// RedisOrderCache implements model.OrderCache using go-redis.
type RedisOrderCache struct {
	client *redis.Client
}

func NewRedisOrderCache(client *redis.Client) model.OrderCache {
	return &RedisOrderCache{client: client}
}

// Get fetches a cached Order. Returns nil, nil on cache miss.
func (c *RedisOrderCache) Get(ctx context.Context, id string) (*model.Order, error) {
	data, err := c.client.Get(ctx, key(id)).Bytes()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("redis GET: %w", err)
	}
	var order model.Order
	if err := json.Unmarshal(data, &order); err != nil {
		return nil, fmt.Errorf("unmarshal cached order: %w", err)
	}
	return &order, nil
}

// Set stores an Order as JSON with the given TTL.
func (c *RedisOrderCache) Set(ctx context.Context, order *model.Order, ttl time.Duration) error {
	data, err := json.Marshal(order)
	if err != nil {
		return fmt.Errorf("marshal order: %w", err)
	}
	return c.client.Set(ctx, key(order.ID), data, ttl).Err()
}

// Del removes a cached Order immediately (cache invalidation).
func (c *RedisOrderCache) Del(ctx context.Context, id string) error {
	return c.client.Del(ctx, key(id)).Err()
}

func key(id string) string { return keyPrefix + id }
