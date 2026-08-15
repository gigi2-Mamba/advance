// Package session 管理业务会话的短期对话记忆与工作记忆。
//
// 迁移自 demo/agent_test/utilt，作为生产 HTTP 服务共享的会话状态层：
// agent 本身无状态，所有会话级中间状态（意图/槽位/任务上下文/资源就绪状态）
// 都挂载在 Session 上，由 SessionManager 统一读写与持久化。
//
// 设计说明：
//   - 本地 map 做热读缓存，Redis 做持久化存储。
//   - 写路径为 write-through：先写 Redis 再更新本地，Redis 失败时仅写本地降级。
//   - 读路径为 read-through：先查本地，miss 时从 Redis 加载并回填本地。
//   - rdb 为 nil 时降级为纯内存模式，不依赖 Redis。
//   - 短期记忆按滚动窗口保留最近 N 轮，超出后 FIFO 淘汰最早轮次。
//   - 用 sync.Mutex 统一保护 localCache 与 Session 内部状态，避免并发访问
//     导致 slice append 数据竞争；sync.Map 只保护映射本身，无法覆盖 Session 内部字段。
package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/redis/go-redis/v9"
)

// ErrSessionNotFound 会话不存在。管理员介入等需要区分"不存在"与"空会话"的场景据此判断。
var ErrSessionNotFound = errors.New("session not found")

// Round 表示一轮完整对话，由用户输入与助手回复组成。
// 作为短期记忆的最小单位写入会话历史。
type Round struct { // 这里的assitant就是llm 响应的信息
	UserMessage      *schema.Message
	AssistantMessage *schema.Message
}

// roundPayload 是 Round 的 Redis 序列化格式。
// 使用 json.RawMessage 避免嵌套反序列化时丢失字段。
type roundPayload struct {
	User      json.RawMessage `json:"user,omitempty"`
	Assistant json.RawMessage `json:"assistant,omitempty"`
}

// marshalRound 将 Round 序列化为 JSON。
func marshalRound(r Round) ([]byte, error) {
	payload := roundPayload{}
	if r.UserMessage != nil {
		b, err := json.Marshal(r.UserMessage)
		if err != nil {
			return nil, fmt.Errorf("marshal user message: %w", err)
		}
		payload.User = b
	}
	if r.AssistantMessage != nil {
		b, err := json.Marshal(r.AssistantMessage)
		if err != nil {
			return nil, fmt.Errorf("marshal assistant message: %w", err)
		}
		payload.Assistant = b
	}
	return json.Marshal(payload)
}

// unmarshalRound 将 JSON 反序列化为 Round。
func unmarshalRound(data []byte) (Round, error) {
	var payload roundPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return Round{}, err
	}
	r := Round{}
	if payload.User != nil {
		var msg schema.Message
		if err := json.Unmarshal(payload.User, &msg); err != nil {
			return Round{}, fmt.Errorf("unmarshal user message: %w", err)
		}
		r.UserMessage = &msg
	}
	if payload.Assistant != nil {
		var msg schema.Message
		if err := json.Unmarshal(payload.Assistant, &msg); err != nil {
			return Round{}, fmt.Errorf("unmarshal assistant message: %w", err)
		}
		r.AssistantMessage = &msg
	}
	return r, nil
}

// Session 单个会话的状态，强绑定到 session_id。
//
// 字段分为两类，体现领域边界：
//   - RecentRounds：会话记忆短期记忆，按滚动窗口保留最近 N 轮对话，作为 agent 上下文历史。
//   - WorkingMemory：工作记忆，存放会话进行中累积的中间状态（如本轮意图、槽位、关键变量）。
type Session struct {
	SessionID     string
	RecentRounds  []Round
	WorkingMemory *ResourceWorkingMemory
}

// defaultMaxRounds 兜底窗口大小，避免调用方未指定时短期记忆无限增长。
const defaultMaxRounds = 10

// defaultTTL Session 在 Redis 中的默认过期时间。
const defaultTTL = 30 * time.Minute

// keyPrefix Redis key 前缀。
const keyPrefix = "agent:session"

// SessionManager 管理多会话的短期记忆与工作记忆。
//
// 设计说明见包文档。
type SessionManager struct {
	mu         sync.Mutex
	localCache map[string]*Session
	maxRounds  int
	rdb        *redis.Client // nil 表示纯内存模式
	ttl        time.Duration
}

// NewSessionManager 创建一个 SessionManager。
// maxRounds 为每个会话保留的最近对话轮数，<=0 时使用默认值。
// rdb 为 Redis 客户端，nil 时降级为纯内存模式。
// ttl 为 Redis key 过期时间，<=0 时使用默认 30 分钟。
func NewSessionManager(maxRounds int, rdb *redis.Client, ttl time.Duration) *SessionManager {
	if maxRounds <= 0 {
		maxRounds = defaultMaxRounds
	}
	if ttl <= 0 {
		ttl = defaultTTL
	}
	return &SessionManager{
		localCache: make(map[string]*Session),
		maxRounds:  maxRounds,
		rdb:        rdb,
		ttl:        ttl,
	}
}

// roundsKey 返回 session 对应的 Redis rounds list key。
func (s *SessionManager) roundsKey(sessionID string) string {
	return fmt.Sprintf("%s:%s:rounds", keyPrefix, sessionID)
}

// memoryKey 返回 session 对应的 Redis working memory key。
func (s *SessionManager) memoryKey(sessionID string) string {
	return fmt.Sprintf("%s:%s:memory", keyPrefix, sessionID)
}

// loadOrCreateLocked 从本地或 Redis 加载 Session，都不存在则创建新的。
// 调用方必须持有 s.mu，避免并发回填导致重复创建。
func (s *SessionManager) loadOrCreateLocked(sessionID string) *Session {
	if sess, ok := s.localCache[sessionID]; ok {
		return sess
	}

	if s.rdb != nil { //  但是这个没有考虑redis是不是崩了？
		if sess := s.loadFromRedis(sessionID); sess != nil {
			s.localCache[sessionID] = sess
			return sess
		}
	}
	// 本地查不到，就去redis查。 都查不到就是不存在。
	// 不存在就新建了，这里workingMemory 是不是应该设定一个pending或者initial
	sess := &Session{
		SessionID:     sessionID,
		RecentRounds:  make([]Round, 0, s.maxRounds),
		WorkingMemory: &ResourceWorkingMemory{},
	}
	s.localCache[sessionID] = sess
	return sess
}

// loadFromRedis 从 Redis 加载 Session。失败返回 nil。
// 本方法只读 Redis，不访问 localCache，调用方负责加锁与回填。
func (s *SessionManager) loadFromRedis(sessionID string) *Session {
	ctx := context.Background()

	// 加载 rounds
	roundsData, err := s.rdb.LRange(ctx, s.roundsKey(sessionID), 0, int64(s.maxRounds-1)).Result()
	if err != nil && err != redis.Nil {
		log.Printf("[session] load rounds from redis failed: session=%s err=%v", sessionID, err)
		return nil
	}

	rounds := make([]Round, 0, len(roundsData))
	for _, data := range roundsData {
		r, err := unmarshalRound([]byte(data))
		if err != nil {
			log.Printf("[session] unmarshal round failed: session=%s err=%v", sessionID, err)
			continue
		}
		rounds = append(rounds, r)
	}

	// 加载 working memory
	memoryData, err := s.rdb.Get(ctx, s.memoryKey(sessionID)).Bytes()
	if err != nil && err != redis.Nil {
		log.Printf("[session] load memory from redis failed: session=%s err=%v", sessionID, err)
		return nil
	}
	// rounds 和 memory 都没数据：视为会话不存在，返回 nil 让调用方走新建分支。
	if len(roundsData) == 0 && len(memoryData) == 0 {
		return nil
	}

	wm := &ResourceWorkingMemory{}
	if len(memoryData) > 0 {
		if err := json.Unmarshal(memoryData, wm); err != nil {
			log.Printf("[session] unmarshal memory failed: session=%s err=%v", sessionID, err)
			wm = &ResourceWorkingMemory{}
		}
	}

	return &Session{
		SessionID:     sessionID,
		RecentRounds:  rounds,
		WorkingMemory: wm,
	}
}

// NewSession 用 sessionID 注册一个会话。
//   - localCache 命中：直接返回（幂等）。
//   - localCache 未命中但 Redis 有数据：加载旧会话（wm + rounds），支持跨进程复用。
//   - 都没有：创建空会话并写 Redis。
//
// 修复点：原实现不查 Redis 直接建空 session，会覆盖传入 session_id 对应的旧 wm 和 rounds。
func (s *SessionManager) NewSession(sessionID string) *Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess, ok := s.localCache[sessionID]; ok {
		return sess
	}
	// 复用场景：先从 Redis 加载已有会话，避免覆盖旧 wm 和 rounds。
	if s.rdb != nil {
		if sess := s.loadFromRedis(sessionID); sess != nil {
			s.localCache[sessionID] = sess
			return sess
		}
	}
	// 本地和redis都查不到的同时就新建一个session并且写入redis
	sess := &Session{
		SessionID:     sessionID,
		RecentRounds:  make([]Round, 0, s.maxRounds),
		WorkingMemory: &ResourceWorkingMemory{},
	}
	if s.rdb != nil {
		s.writeMemoryToRedis(sessionID, sess.WorkingMemory)
	}
	s.localCache[sessionID] = sess
	return sess
}

// Get 返回指定会话，不存在返回 nil。
func (s *SessionManager) Get(sessionID string) *Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess, ok := s.localCache[sessionID]; ok {
		return sess
	}
	if s.rdb != nil {
		if sess := s.loadFromRedis(sessionID); sess != nil {
			s.localCache[sessionID] = sess
			return sess
		}
	}
	return nil
}

// AppendRound 向指定会话追加一轮对话。
// 超过 maxRounds 时按 FIFO 滚动淘汰最早轮次。
// 会话不存在时自动创建。
func (s *SessionManager) AppendRound(sessionID string, r Round) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.loadOrCreateLocked(sessionID)

	// 更新本地
	sess.RecentRounds = append(sess.RecentRounds, r)
	if len(sess.RecentRounds) > s.maxRounds {
		sess.RecentRounds = sess.RecentRounds[len(sess.RecentRounds)-s.maxRounds:]
	}

	// 写入 Redis
	if s.rdb == nil {
		return
	}
	if err := s.pushRoundToRedis(sessionID, r); err != nil {
		log.Printf("[session] push round to redis failed, degraded: session=%s err=%v", sessionID, err)
	}
}

// pushRoundToRedis 将单轮对话 LPUSH 到 Redis 并 LTRIM 保持窗口大小。
func (s *SessionManager) pushRoundToRedis(sessionID string, r Round) error {
	data, err := marshalRound(r)
	if err != nil {
		return err
	}

	ctx := context.Background()
	key := s.roundsKey(sessionID)
	pipe := s.rdb.Pipeline()
	pipe.LPush(ctx, key, data)
	pipe.LTrim(ctx, key, 0, int64(s.maxRounds-1))
	pipe.Expire(ctx, key, s.ttl)
	_, err = pipe.Exec(ctx)
	return err
}

// RecentMessages 把指定会话的最近 N 轮对话展开成扁平的 schema.Message 列表，
// 便于直接拼接到 agent 输入消息前作为历史上下文。
func (s *SessionManager) RecentMessages(sessionID string) []*schema.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.loadOrCreateLocked(sessionID)
	msgs := make([]*schema.Message, 0, len(sess.RecentRounds)*2) // 依赖本身message的信息去做展开
	for _, r := range sess.RecentRounds {
		if r.UserMessage != nil {
			msgs = append(msgs, r.UserMessage)
		}
		if r.AssistantMessage != nil {
			msgs = append(msgs, r.AssistantMessage)
		}
	}
	return msgs
}

// WorkingMemory 返回指定会话的工作记忆。会话不存在返回 nil。
func (s *SessionManager) WorkingMemory(sessionID string) *ResourceWorkingMemory {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.loadOrCreateLocked(sessionID)
	return sess.WorkingMemory
}

// UpdateWorkingMemory 更新指定会话的工作记忆。
// 更新后同步写入 Redis 和本地缓存。
func (s *SessionManager) UpdateWorkingMemory(sessionID string, wm *ResourceWorkingMemory) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.loadOrCreateLocked(sessionID)
	sess.WorkingMemory = wm
	sess.WorkingMemory.UpdatedAt = time.Now()

	if s.rdb != nil {
		if err := s.writeMemoryToRedis(sessionID, wm); err != nil {
			log.Printf("[session] write memory to redis failed, degraded: session=%s err=%v", sessionID, err)
		}
	}
}

// MutateWorkingMemory 在锁保护下对工作记忆执行 read-modify-write。
// 供管理员介入等需要原子更新工作记忆的场景使用，避免并发对话流程覆盖修改。
// 会话不存在时返回 ErrSessionNotFound，不自动创建空会话。
func (s *SessionManager) MutateWorkingMemory(sessionID string, fn func(*ResourceWorkingMemory)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	sess, ok := s.localCache[sessionID]
	if !ok && s.rdb != nil {
		if sess = s.loadFromRedis(sessionID); sess != nil {
			s.localCache[sessionID] = sess
		}
	}
	if sess == nil {
		return ErrSessionNotFound
	}

	fn(sess.WorkingMemory)
	sess.WorkingMemory.UpdatedAt = time.Now()

	if s.rdb != nil {
		if err := s.writeMemoryToRedis(sessionID, sess.WorkingMemory); err != nil {
			log.Printf("[session] write memory to redis failed, degraded: session=%s err=%v", sessionID, err)
		}
	}
	return nil
}

// writeMemoryToRedis 将 WorkingMemory 序列化后写入 Redis String。
func (s *SessionManager) writeMemoryToRedis(sessionID string, wm *ResourceWorkingMemory) error {
	data, err := json.Marshal(wm)
	if err != nil {
		return fmt.Errorf("marshal working memory: %w", err)
	}
	return s.rdb.Set(context.Background(), s.memoryKey(sessionID), data, s.ttl).Err()
}

// DeleteSession 删除指定会话的本地缓存和 Redis 数据。
func (s *SessionManager) DeleteSession(sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.localCache, sessionID)
	if s.rdb != nil {
		ctx := context.Background()
		s.rdb.Del(ctx, s.roundsKey(sessionID), s.memoryKey(sessionID))
	}
}

// =============================
// 全局实例
// =============================
//
// 仿照 internal/infra/redis 的模式：bootstrap 初始化时调用 Init 注入 Redis 客户端，
// 运行时（如 admin 接口）通过 Manager() 取全局单例，避免在各 handler 间显式传递依赖。
// REPL / 测试等需要独立实例的场景仍可直接用 NewSessionManager 自建。

var manager *SessionManager

// Init 初始化全局 SessionManager 单例。
// rdb 为 nil 时降级为纯内存模式。重复调用以最后一次为准。
func Init(rdb *redis.Client) {
	manager = NewSessionManager(defaultMaxRounds, rdb, defaultTTL)
}

// Manager 返回全局 SessionManager 单例，未初始化返回 nil。
func Manager() *SessionManager {
	return manager
}
