package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"mempool-explorer/internal/config"
	"mempool-explorer/internal/models"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
)

type Client struct {
	rdb *redis.Client
}

// NewClient creates a new Redis client
func NewClient(cfg *config.Config) (*Client, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr: fmt.Sprintf("%s:%s", cfg.RedisHost, cfg.RedisPort),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to Redis: %w", err)
	}

	logrus.Info("Successfully connected to Redis")
	return &Client{rdb: rdb}, nil
}

// Close closes the Redis connection
func (c *Client) Close() error {
	return c.rdb.Close()
}

// CachePendingTxs caches pending transactions
func (c *Client) CachePendingTxs(ctx context.Context, txs []*models.PendingTx, ttl time.Duration) error {
	data, err := json.Marshal(txs)
	if err != nil {
		return err
	}

	return c.rdb.Set(ctx, "pending_txs", data, ttl).Err()
}

// GetCachedPendingTxs retrieves cached pending transactions
func (c *Client) GetCachedPendingTxs(ctx context.Context) ([]*models.PendingTx, error) {
	data, err := c.rdb.Get(ctx, "pending_txs").Result()
	if err != nil {
		if err == redis.Nil {
			return nil, nil
		}
		return nil, err
	}

	var txs []*models.PendingTx
	err = json.Unmarshal([]byte(data), &txs)
	return txs, err
}

// CacheGasStats caches gas statistics
func (c *Client) CacheGasStats(ctx context.Context, stats *models.GasStats, ttl time.Duration) error {
	data, err := json.Marshal(stats)
	if err != nil {
		return err
	}

	return c.rdb.Set(ctx, "gas_stats", data, ttl).Err()
}

// GetCachedGasStats retrieves cached gas statistics
func (c *Client) GetCachedGasStats(ctx context.Context) (*models.GasStats, error) {
	data, err := c.rdb.Get(ctx, "gas_stats").Result()
	if err != nil {
		if err == redis.Nil {
			return nil, nil
		}
		return nil, err
	}

	var stats models.GasStats
	err = json.Unmarshal([]byte(data), &stats)
	return &stats, err
}

// PublishPendingTx publishes a new pending transaction to subscribers
func (c *Client) PublishPendingTx(ctx context.Context, tx *models.PendingTx) error {
	data, err := json.Marshal(tx)
	if err != nil {
		return err
	}

	return c.rdb.Publish(ctx, "pending_tx_updates", data).Err()
}

// SubscribePendingTxUpdates subscribes to pending transaction updates
func (c *Client) SubscribePendingTxUpdates(ctx context.Context) *redis.PubSub {
	return c.rdb.Subscribe(ctx, "pending_tx_updates")
}

// IncrementCounter increments a counter in Redis
func (c *Client) IncrementCounter(ctx context.Context, key string) error {
	return c.rdb.Incr(ctx, key).Err()
}

// GetCounter retrieves a counter value from Redis
func (c *Client) GetCounter(ctx context.Context, key string) (int64, error) {
	return c.rdb.Get(ctx, key).Int64()
}

// SetExpiringKey sets a key with expiration
func (c *Client) SetExpiringKey(ctx context.Context, key string, value interface{}, ttl time.Duration) error {
	return c.rdb.Set(ctx, key, value, ttl).Err()
}

// GetKey retrieves a key value
func (c *Client) GetKey(ctx context.Context, key string) (string, error) {
	return c.rdb.Get(ctx, key).Result()
}
