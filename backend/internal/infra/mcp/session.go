package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	go_mcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"rag-agent/internal/config"
)

const defaultTimeout = 10 * time.Second

// Session 为单个远端 MCP server 维护共享的 ClientSession。
//
// 同一进程内不同 goroutine（包括不同 agent 的 tool 调用）并发访问时，
// 底层 jsonrpc2.Connection 通过原子序列号 + 互斥锁保证并发安全。
// Session 内部用 sync.Mutex 保护 lazy connect 和故障 reset。
type Session struct {
	cfg     config.MCPServerConfig
	mu      sync.Mutex
	client  *go_mcp.Client
	session *go_mcp.ClientSession
}

// NewSession 创建一个与指定 MCP server 关联的 session 管理器。
func NewSession(cfg config.MCPServerConfig) (*Session, error) {
	if err := validateConfig(cfg); err != nil {
		return nil, err
	}
	return &Session{cfg: cfg}, nil
}

// CallTool 使用共享 session 调用远端 MCP tool。
func (s *Session) CallTool(ctx context.Context, name string, arguments any) (*go_mcp.CallToolResult, error) {
	session, err := s.getSession(ctx)
	if err != nil {
		return nil, err
	}

	result, err := session.CallTool(ctx, &go_mcp.CallToolParams{
		Name:      name,
		Arguments: arguments,
	})
	if err != nil {
		s.resetIfCurrent(session)
		return nil, fmt.Errorf("mcp[%s]: call tool %s failed: %w", s.cfg.Name, name, err)
	}
	return result, nil
}

// ListTools 使用共享 session 列出远端 MCP tools，便于启动探活或本地调试。
func (s *Session) ListTools(ctx context.Context) (*go_mcp.ListToolsResult, error) {
	session, err := s.getSession(ctx)
	if err != nil {
		return nil, err
	}
	result, err := session.ListTools(ctx, &go_mcp.ListToolsParams{})
	if err != nil {
		s.resetIfCurrent(session)
		return nil, fmt.Errorf("mcp[%s]: list tools failed: %w", s.cfg.Name, err)
	}
	return result, nil
}

// Close 关闭当前共享 session。
func (s *Session) Close() error {
	s.mu.Lock()
	session := s.session
	s.session = nil
	s.client = nil
	s.mu.Unlock()

	if session == nil {
		return nil
	}
	return session.Close()
}

// Connect 立即建立 MCP 连接，用于启动时探活。
// 连接失败直接返回错误，不静默兜底，确保启动期发现配置问题。
// 若 session 已连接，幂等返回 nil。
func (s *Session) Connect(ctx context.Context) error {
	_, err := s.getSession(ctx)
	return err
}

func (s *Session) getSession(ctx context.Context) (*go_mcp.ClientSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.session != nil {
		return s.session, nil
	}

	client := go_mcp.NewClient(&go_mcp.Implementation{
		Name:    fmt.Sprintf("advance-%s-mcp-client", s.cfg.Name),
		Version: "0.1.0",
	}, nil)
	session, err := client.Connect(ctx, newTransport(s.cfg), nil)
	if err != nil {
		return nil, fmt.Errorf("mcp[%s]: connect %s failed: %w", s.cfg.Name, s.cfg.Endpoint, err)
	}

	s.client = client
	s.session = session
	return session, nil
}

func (s *Session) resetIfCurrent(session *go_mcp.ClientSession) {
	s.mu.Lock()
	if s.session != session {
		s.mu.Unlock()
		return
	}
	s.session = nil
	s.client = nil
	s.mu.Unlock()
	_ = session.Close()
}

func validateConfig(cfg config.MCPServerConfig) error {
	if cfg.Name == "" {
		return errors.New("mcp: server name is empty")
	}
	if cfg.Endpoint == "" {
		return fmt.Errorf("mcp[%s]: endpoint is empty", cfg.Name)
	}
	return nil
}

func newTransport(cfg config.MCPServerConfig) *go_mcp.StreamableClientTransport {
	timeout := defaultTimeout
	if cfg.TimeoutSeconds > 0 {
		timeout = time.Duration(cfg.TimeoutSeconds) * time.Second
	}
	return &go_mcp.StreamableClientTransport{
		Endpoint: cfg.Endpoint,
		HTTPClient: &http.Client{
			Timeout: timeout,
			Transport: &authRoundTripper{
				base:  http.DefaultTransport,
				token: cfg.Token,
			},
		},
	}
}

type authRoundTripper struct {
	base  http.RoundTripper
	token string
}

func (r *authRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	base := r.base
	if base == nil {
		base = http.DefaultTransport
	}
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	return base.RoundTrip(req)
}
