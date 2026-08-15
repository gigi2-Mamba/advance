package llm

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino-ext/components/model/openai"
)

// createOpenAIModel 构造 OpenAI 协议家族的 ChatModel。
// 复用 buildHTTPClient 以命中全局连接池；cacheKey 用协议+模型+baseURL 区分。
func createOpenAIModel(ctx context.Context, cfg ModelConfig) (*openai.ChatModel, error) {
	cacheKey := fmt.Sprintf("openai:%s:%s", cfg.Model, cfg.BaseURL)
	httpClient := buildHTTPClient(cacheKey)

	chatModel, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
		APIKey:     cfg.APIKey,
		Model:      cfg.Model,
		BaseURL:    cfg.BaseURL,
		HTTPClient: httpClient,
	})
	if err != nil {
		return nil, wrapModelErr(err, "create openai chat model failed")
	}
	return chatModel, nil
}
