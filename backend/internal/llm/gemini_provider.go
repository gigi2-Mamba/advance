package llm

import (
	"context"

	"github.com/cloudwego/eino-ext/components/model/gemini"
	"google.golang.org/genai"
)

// createGeminiModel 构造 Gemini 协议的 ChatModel。
// Gemini SDK 自带 genai.Client 管理鉴权与地址，不共享 buildHTTPClient 的连接池；
// 后续若要接入统一日志/熔断，再改成注入自定义 HTTP Client。
func createGeminiModel(ctx context.Context, cfg ModelConfig) (*gemini.ChatModel, error) {
	clientConfig := &genai.ClientConfig{APIKey: cfg.APIKey}
	if cfg.BaseURL != "" {
		clientConfig.HTTPOptions = genai.HTTPOptions{BaseURL: cfg.BaseURL}
	}

	client, err := genai.NewClient(ctx, clientConfig)
	if err != nil {
		return nil, wrapModelErr(err, "create gemini client failed")
	}

	chatModel, err := gemini.NewChatModel(ctx, &gemini.Config{
		Client: client,
		Model:  cfg.Model,
	})
	if err != nil {
		return nil, wrapModelErr(err, "create gemini chat model failed")
	}
	return chatModel, nil
}
