package llm

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino-ext/components/model/ark"
)

// createArkModel 构造火山 Ark 协议家族的 ChatModel（豆包 Doubao 也走 ark 协议）。
func createArkModel(ctx context.Context, cfg ModelConfig) (*ark.ChatModel, error) {
	cacheKey := fmt.Sprintf("ark:%s:%s", cfg.Model, cfg.BaseURL)
	httpClient := buildHTTPClient(cacheKey)

	chatModel, err := ark.NewChatModel(ctx, &ark.ChatModelConfig{
		APIKey:     cfg.APIKey,
		Model:      cfg.Model,
		BaseURL:    cfg.BaseURL,
		HTTPClient: httpClient,
	})
	if err != nil {
		return nil, wrapModelErr(err, "create ark chat model failed")
	}
	return chatModel, nil
}
