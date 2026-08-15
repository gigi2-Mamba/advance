package bootstrap

import (
	"context"
	"fmt"
	"log"

	"rag-agent/internal/config"
	"rag-agent/internal/infra/mcp"
	"rag-agent/internal/infra/mysql"
	"rag-agent/internal/infra/redis"
	"rag-agent/internal/session"
)

// Init 按顺序初始化所有基础设施依赖。
// 任一初始化失败直接返回错误，启动期 fatal。
func Init(ctx context.Context, cfg *config.Config) error {
	// 1. MySQL
	if cfg.MySQL.DSN != "" {
		if err := mysql.Init(ctx, cfg.MySQL); err != nil {
			return fmt.Errorf("bootstrap mysql: %w", err)
		}
		log.Println("bootstrap: mysql connected")
	}

	// 2. Redis
	if cfg.Redis.Addr != "" {
		if err := redis.Init(ctx, cfg.Redis); err != nil {
			return fmt.Errorf("bootstrap redis: %w", err)
		}
		log.Println("bootstrap: redis connected")
	}

	// 3. MCP
	if err := mcp.InitRegistry(ctx, cfg.MCP.Servers); err != nil {
		return fmt.Errorf("bootstrap mcp: %w", err)
	}
	if len(cfg.MCP.Servers) > 0 {
		log.Printf("bootstrap: mcp registry initialized, servers=%d", len(cfg.MCP.Servers))
	}

	// 4. SessionManager：依赖 Redis，未配置时降级为纯内存模式
	session.Init(redis.Client())
	log.Println("bootstrap: session manager initialized")

	return nil
}

// Shutdown 逆序关闭所有基础设施依赖。best-effort，失败只记日志不 panic。
func Shutdown() {
	mcp.CloseAll()
	log.Println("bootstrap: mcp sessions closed")

	if err := redis.Close(); err != nil {
		log.Printf("bootstrap: redis shutdown: %v", err)
	}

	if err := mysql.Close(); err != nil {
		log.Printf("bootstrap: mysql shutdown: %v", err)
	}
}
