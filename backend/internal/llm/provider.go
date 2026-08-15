package llm

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// baseTransport 全局共享的底层 http.Transport，用于所有 provider 的 HTTP 客户端。
// 抽出来的目的：连接池指标复用，避免每个 provider 各自建一份 Transport 造成连接泄露。
var (
	baseTransport *http.Transport
	transportOnce sync.Once
)

// clientCacheEntry 缓存一个 http.Client 并附带创建时间，用于按 TTL 淘汰。
type clientCacheEntry struct {
	client    *http.Client
	createdAt time.Time
}

// clientCacheTTL 是 provider HTTP Client 的软失效时间。
// 起步阶段选 10 分钟纯粹是经验值：既能承受一次 KEY 轮换，也不会长期持有过期客户端。
const clientCacheTTL = 10 * time.Minute

var (
	clientCache   = make(map[string]*clientCacheEntry)
	clientCacheMu sync.RWMutex
)

// getBaseTransport 返回全局唯一的底层 Transport，参数经验值直接沿用生产常用配置。
// 未来接监控/自定义连接数时，再改成从配置读取。
func getBaseTransport() *http.Transport {
	transportOnce.Do(func() {
		baseTransport = &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			MaxIdleConns:          100,
			MaxIdleConnsPerHost:   20,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
			DisableKeepAlives:     false,
			ForceAttemptHTTP2:     false,
		}
	})
	return baseTransport
}

// getCachedClient 命中即返回，未命中或过期返回 nil，交给调用方重建。
// 用读写锁分离热点：读多写少场景下 RLock 足够廉价。
func getCachedClient(cacheKey string) *http.Client {
	clientCacheMu.RLock()
	entry := clientCache[cacheKey]
	clientCacheMu.RUnlock()
	if entry == nil {
		return nil
	}
	if time.Since(entry.createdAt) > clientCacheTTL {
		clientCacheMu.Lock()
		delete(clientCache, cacheKey)
		clientCacheMu.Unlock()
		return nil
	}
	return entry.client
}

func setCachedClient(cacheKey string, client *http.Client) {
	clientCacheMu.Lock()
	defer clientCacheMu.Unlock()
	clientCache[cacheKey] = &clientCacheEntry{client: client, createdAt: time.Now()}
}

// buildHTTPClient 是所有 provider 复用的入口：优先取缓存，缺失再构建。
// Timeout=0 表示不设整体超时，具体超时留给 SDK/context 控制，避免和 stream 长连接冲突。
func buildHTTPClient(cacheKey string) *http.Client {
	if client := getCachedClient(cacheKey); client != nil {
		return client
	}
	client := &http.Client{
		Timeout: 0,
		Transport: &loggingTransport{
			Transport: getBaseTransport(),
		},
	}
	setCachedClient(cacheKey, client)
	return client
}

// loggingTransport 仅在首次 RoundTrip 时打一条日志，验证连通性；后续请求静默。
// 保留这层是为了后续插入熔断/tracing 时不用改 provider。
type loggingTransport struct {
	Transport http.RoundTripper
	once      sync.Once
}

func (t *loggingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.Transport.RoundTrip(req)
	t.once.Do(func() {
		if err != nil {
			fmt.Printf("[LLM Debug] First request failed: %s %s, err: %v\n", req.Method, req.URL.String(), err)
		} else {
			fmt.Printf("[LLM Debug] First request: %s %s, status: %s\n", req.Method, req.URL.String(), resp.Status)
		}
	})
	return resp, err
}

// 以下是几类需要业务上单独识别的模型错误。
// 起步阶段不引入项目级 errors 包，直接用 errors.New/fmt.Errorf 组合；
// 后续接入统一错误码时再收拢到 internal/errors。
var (
	ErrInsufficientTokens  = errors.New("llm: insufficient tokens or quota exceeded")
	ErrRateLimitExceeded   = errors.New("llm: rate limit exceeded")
	ErrContextLengthExceed = errors.New("llm: context length exceeded")
	ErrProviderUnexpected  = errors.New("llm: provider returned unexpected error")
)

// wrapModelErr 把 provider 返回的裸错误映射到语义错误。
// 依赖字符串匹配是妥协：eino/openai SDK 不导出错误类型，只能靠关键词识别。
func wrapModelErr(err error, msg string) error {
	if err == nil {
		return nil
	}
	lower := strings.ToLower(err.Error())
	switch {
	case containsAny(lower, "insufficient_quota", "billing_not_active", "quota_exceeded", "insufficient tokens"):
		return fmt.Errorf("%w: %s: %v", ErrInsufficientTokens, msg, err)
	case containsAny(lower, "rate_limit_exceeded", "too_many_requests", "rate limit"):
		return fmt.Errorf("%w: %s: %v", ErrRateLimitExceeded, msg, err)
	case containsAny(lower, "context_length_exceeded", "maximum context length", "token limit"):
		return fmt.Errorf("%w: %s: %v", ErrContextLengthExceed, msg, err)
	default:
		return fmt.Errorf("%w: %s: %v", ErrProviderUnexpected, msg, err)
	}
}

func containsAny(text string, keywords ...string) bool {
	for _, kw := range keywords {
		if strings.Contains(text, kw) {
			return true
		}
	}
	return false
}
