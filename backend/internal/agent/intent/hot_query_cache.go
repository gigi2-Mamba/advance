package intent

import (
	"strings"
	"sync"
)

const defaultHotQueryCapacity = 1000

// HotQueryCache 高频 query 缓存。
// 对高频简单 query 直接返回预设回答，跳过 LLM 调用以节省 token。
type HotQueryCache struct {
	mu       sync.RWMutex
	entries  map[string]string
	capacity int
}

// NewHotQueryCache 创建高频 query 缓存。
func NewHotQueryCache(capacity int) *HotQueryCache {
	if capacity <= 0 {
		capacity = defaultHotQueryCapacity
	}
	return &HotQueryCache{
		entries:  make(map[string]string),
		capacity: capacity,
	}
}

// Get 查询高频 query 缓存。key 做小写 + 去空白归一化。
func (c *HotQueryCache) Get(query string) (string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	answer, ok := c.entries[normalizeKey(query)]
	return answer, ok
}

// Put 写入高频 query 缓存。
func (c *HotQueryCache) Put(query, answer string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= c.capacity {
		return
	}
	c.entries[normalizeKey(query)] = answer
}

func normalizeKey(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
