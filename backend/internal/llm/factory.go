package llm

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/cloudwego/eino/components/model"
)

// ProviderCreator 是 provider 的构造函数签名。
// 保留函数式工厂是为了让业务方在 bootstrap 层按需注册，
// 路由核心永远只依赖 map[string]ProviderCreator，而非具体 SDK。
type ProviderCreator func(ctx context.Context, cfg ModelConfig) (model.ToolCallingChatModel, error)

// ModelFactory 用一张注册表把 “协议名 → 构造函数” 解耦。
// 起步阶段只做协议归一 + 构造分发，不做多实例缓存、路由、熔断等能力，
// 后续再按真实业务需求逐步演进。
type ModelFactory struct {
	mu       sync.RWMutex
	creators map[string]ProviderCreator //  llm provider creator
}

// 函数式工厂的妙用
func NewModelFactory() *ModelFactory {
	return &ModelFactory{
		creators: make(map[string]ProviderCreator),
	}
}

// RegisterProvider 以协议名（openai / ark / gemini …）为 key 注册构造函数。
// 相同 key 重复注册直接覆盖，方便测试替换。
func (f *ModelFactory) RegisterProvider(protocol string, creator ProviderCreator) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.creators[strings.ToLower(strings.TrimSpace(protocol))] = creator
}

// CreateModel 按 cfg.Provider 归一到协议，再委派给对应 ProviderCreator。
// 命中不到时直接返回错误，不做隐式 fallback，避免调试期误判 provider。
func (f *ModelFactory) CreateModel(ctx context.Context, cfg ModelConfig) (model.ToolCallingChatModel, error) {
	protocol := resolveProtocol(cfg.Provider)

	f.mu.RLock()
	creator, ok := f.creators[protocol]
	f.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("llm: unsupported provider %q (protocol %q not registered)", cfg.Provider, protocol)
	}
	return creator(ctx, cfg)
}

// resolveProtocol 把上游 provider 名归并到实际协议家族。
// openai 协议家族：官方 OpenAI 及一批 OpenAI 兼容服务商（DeepSeek/Qwen/Groq 等）。
// ark 协议家族：火山 ark（豆包 Doubao 走同协议）。
// gemini 协议家族：Google Gemini 独立协议。
func resolveProtocol(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "gemini":
		return "gemini"
	case "ark", "volcengine", "doubao":
		return "ark"
	case "openai", "deepseek", "ollama", "qwen", "groq", "grok", "":
		return "openai"
	default:
		return "openai"
	}
}
