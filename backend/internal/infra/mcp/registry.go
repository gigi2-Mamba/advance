package mcp

import (
	"context"
	"fmt"
	"sync"

	"rag-agent/internal/config"
)

// Registry 管理多个 MCP server session，按 name 索引。
//
// 启动时通过 Init 批量注册并连接所有配置的 server，运行时 tool 层通过 Get 获取对应 session。
// 所有 agent 的 tool 调用共享同一个注册表，确保每个 MCP server 只建立一个连接。
type Registry struct {
	mu       sync.RWMutex
	sessions map[string]*Session
}

var globalRegistry = &Registry{
	sessions: make(map[string]*Session),
}

// InitRegistry 根据配置初始化并连接所有 MCP server。
// 启动时立刻 connect 以探活，连接失败直接返回错误，确保配置问题在启动期暴露。
func InitRegistry(ctx context.Context, cfgs []config.MCPServerConfig) error {
	if len(cfgs) == 0 {
		return nil
	}

	globalRegistry.mu.Lock()
	defer globalRegistry.mu.Unlock()

	for _, cfg := range cfgs {
		if _, exists := globalRegistry.sessions[cfg.Name]; exists {
			return fmt.Errorf("mcp registry: duplicate server name %q", cfg.Name)
		}
		s, err := NewSession(cfg)
		if err != nil {
			return fmt.Errorf("mcp registry: create session for %q failed: %w", cfg.Name, err)
		}
		if err := s.Connect(ctx); err != nil {
			return fmt.Errorf("mcp registry: connect %q (%s) failed: %w", cfg.Name, cfg.Endpoint, err)
		}
		globalRegistry.sessions[cfg.Name] = s
	}
	return nil
}

// Get 按 name 获取 MCP session。name 未注册返回 nil。
func Get(name string) *Session {
	globalRegistry.mu.RLock()
	defer globalRegistry.mu.RUnlock()
	return globalRegistry.sessions[name]
}

// CloseAll 关闭所有 MCP session，进程退出时调用。
func CloseAll() {
	globalRegistry.mu.Lock()
	sessions := make(map[string]*Session, len(globalRegistry.sessions))
	for k, v := range globalRegistry.sessions {
		sessions[k] = v
	}
	globalRegistry.sessions = make(map[string]*Session)
	globalRegistry.mu.Unlock()

	for _, s := range sessions {
		_ = s.Close()
	}
}
