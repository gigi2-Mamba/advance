package llm

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/components/model"

	"rag-agent/internal/config"
)

// NewDefaultChatModel 读取全局配置中的 default provider，构建对应的 ToolCallingChatModel。
//
// 为什么需要它：agent 构造层不希望感知 provider 协议归一与工厂注册细节，
// 只想要一个"可用的 chat model"。此函数对齐 mianshiba 的 llm.CreatOpenAiChatModel，
// 但底层走 advance 已有的 ModelFactory 注册表，保持协议路由集中可控。
//
// 前置条件：调用前 config.GlobalConfig 必须已由 config.Load 初始化，
// 否则返回明确错误，不做隐式兜底。
func NewDefaultChatModel(ctx context.Context) (model.ToolCallingChatModel, error) {
	cfg := config.GlobalConfig
	if cfg == nil {
		return nil, fmt.Errorf("llm: config not loaded, call config.Load first")
	}

	providerCfg, err := pickDefaultProvider(cfg.LLM)
	if err != nil {
		return nil, err
	}

	factory := newDefaultFactory()
	return factory.CreateModel(ctx, ModelConfig{
		Provider: providerCfg.Name,
		APIKey:   providerCfg.APIKey,
		BaseURL:  providerCfg.BaseURL,
		Model:    providerCfg.Model,
	})
}

// pickDefaultProvider 按 LLMConfig.Default 名从 providers 列表中选出对应配置。
// 未命中时返回明确错误，避免误用到非预期的 provider。
func pickDefaultProvider(llmCfg config.LLMConfig) (config.ProviderConfig, error) {
	for _, p := range llmCfg.Providers {
		if p.Name == llmCfg.Default {
			return p, nil
		}
	}
	return config.ProviderConfig{}, fmt.Errorf("llm: default provider %q not found in providers list", llmCfg.Default)
}

// newDefaultFactory 构造一个预注册了 openai/ark/gemini 三类协议的工厂。
// 集中注册避免每个调用方重复写注册逻辑，后续新增协议只改这一处。
func newDefaultFactory() *ModelFactory {
	f := NewModelFactory()
	f.RegisterProvider("openai", func(ctx context.Context, cfg ModelConfig) (model.ToolCallingChatModel, error) {
		return createOpenAIModel(ctx, cfg)
	})
	f.RegisterProvider("ark", func(ctx context.Context, cfg ModelConfig) (model.ToolCallingChatModel, error) {
		return createArkModel(ctx, cfg)
	})
	f.RegisterProvider("gemini", func(ctx context.Context, cfg ModelConfig) (model.ToolCallingChatModel, error) {
		return createGeminiModel(ctx, cfg)
	})
	return f
}
