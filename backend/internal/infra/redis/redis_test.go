package redis

import (
	"context"
	"testing"
	"time"

	"rag-agent/internal/config"
)

// TestInit_Ping 验证用 ACL 用户 root/root 连接真实 Redis 并 Ping 成功。
// 依赖宿主机 6380 端口的 Redis（rag-platform rag-redis 容器，已配置 root 用户）。
func TestInit_Ping(t *testing.T) {
	cfg := config.RedisConfig{
		Addr:         "127.0.0.1:6380",
		Username:     "root",
		Password:     "root",
		DB:           0,
		PoolSize:     10,
		DialSeconds:  3,
		ReadSeconds:  3,
		WriteSeconds: 3,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Init 内部会对 Redis 执行 Ping 探活，失败即返回错误。
	if err := Init(ctx, cfg); err != nil {
		t.Fatalf("redis Init ping failed: %v", err)
	}
	defer Close()

	// 显式再 Ping 一次，确认连接可用。
	if err := Client().Ping(ctx).Err(); err != nil {
		t.Fatalf("redis Ping failed: %v", err)
	}
}

// TestInit_WrongPassword 验证错误密码下 Ping 应失败，确保认证真正生效。
func TestInit_WrongPassword(t *testing.T) {
	// 复用全局 client 的测试可能互相干扰，这里直接构造独立客户端验证。
	cfg := config.RedisConfig{
		Addr:         "127.0.0.1:6380",
		Username:     "root",
		Password:     "wrong-password",
		DB:           0,
		DialSeconds:  3,
		ReadSeconds:  3,
		WriteSeconds: 3,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := Init(ctx, cfg); err == nil {
		Close()
		t.Fatal("Init with wrong password should fail, got nil")
	}
}
