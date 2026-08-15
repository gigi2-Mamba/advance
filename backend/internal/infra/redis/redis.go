package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"rag-agent/internal/config"
)

var client *redis.Client

// Init 初始化 Redis 连接池并探活。返回 nil 表示连接成功。
func Init(ctx context.Context, cfg config.RedisConfig) error {
	if cfg.Addr == "" {
		return nil // Redis 不是必选依赖
	}

	opts := &redis.Options{
		Addr:     cfg.Addr,
		Username: cfg.Username,
		Password: cfg.Password,
		DB:       cfg.DB,
	}
	if cfg.PoolSize > 0 {
		opts.PoolSize = cfg.PoolSize
	}
	if cfg.DialSeconds > 0 {
		opts.DialTimeout = time.Duration(cfg.DialSeconds) * time.Second
	}
	if cfg.ReadSeconds > 0 {
		opts.ReadTimeout = time.Duration(cfg.ReadSeconds) * time.Second
	}
	if cfg.WriteSeconds > 0 {
		opts.WriteTimeout = time.Duration(cfg.WriteSeconds) * time.Second
	}

	c := redis.NewClient(opts)
	if err := c.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("redis: ping %s failed: %w", cfg.Addr, err)
	}

	client = c
	return nil
}

// Client 返回全局 Redis 客户端。Init 之后调用，未初始化返回 nil。
func Client() *redis.Client {
	return client
}

// Close 关闭 Redis 连接池。
func Close() error {
	if client != nil {
		return client.Close()
	}
	return nil
}
