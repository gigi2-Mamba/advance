package intent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
)

// GenerateFunc 是 LLM 单轮生成的函数签名。
// 解耦对 eino model.ChatModel 完整接口的依赖，便于测试 mock。
// 生产环境传入 chatModel.Generate 的包装，测试环境传入 mock 函数。
type GenerateFunc func(ctx context.Context, messages []*schema.Message) (*schema.Message, error)

// intentPromptTemplate Layer 2 意图识别 prompt。
// 相比完整 Agent instruction（~100行），此模板仅 ~10 行，大幅减少 token 消耗。
const intentPromptTemplate = `你是意图识别助手，只判断用户意图，不回答问题。

意图分类：
- new_lang: 新增语言版本资源
- new_region: 新增区域分发配置
- knowledge_qa: 流程规范答疑
- unknown: 超出能力范围

仅返回JSON：
{"intent":"new_lang","confidence":0.9,"slots":{"app_id":"","version_id":"","lang":"","region":"","query":""}}

用户输入：%s`

// LLMClassifier Layer 2: 轻量 LLM 意图识别。
// 仅在 Layer 1（代码层）无法确定意图时调用，使用精简 prompt 消耗少量 token。
type LLMClassifier struct {
	generate GenerateFunc
}

// NewLLMClassifier 创建 LLM 分类器。
// generate 参数是 LLM 单轮生成的函数，生产环境包装 chatModel.Generate。
func NewLLMClassifier(generate GenerateFunc) *LLMClassifier {
	return &LLMClassifier{generate: generate}
}

// Classify 调用轻量 LLM 做意图识别。
// LLM 调用失败时降级返回 unknown，不中断管道流程。
func (c *LLMClassifier) Classify(ctx context.Context, input string) IntentResult {
	prompt := fmt.Sprintf(intentPromptTemplate, input)

	resp, err := c.generate(ctx, []*schema.Message{
		schema.UserMessage(prompt),
	})
	if err != nil {
		return IntentResult{
			Intent:     IntentUnknown,
			Confidence: 0.0,
			Source:     SourceLLM,
			Action:     ActionRouteAgent,
			Reason:     fmt.Sprintf("LLM调用失败: %v", err),
		}
	}

	return parseIntentResponse(resp.Content)
}

// llmIntentResponse LLM 返回的 JSON 结构。
type llmIntentResponse struct {
	Intent     string            `json:"intent"`
	Confidence float64           `json:"confidence"`
	Slots      map[string]string `json:"slots"`
}

// parseIntentResponse 解析 LLM 返回的意图识别 JSON。
// 容错处理：LLM 可能返回 markdown 包裹的 JSON 或附带多余文本。
func parseIntentResponse(content string) IntentResult {
	jsonStr := extractJSON(content)
	if jsonStr == "" {
		return IntentResult{
			Intent:     IntentUnknown,
			Confidence: 0.0,
			Source:     SourceLLM,
			Action:     ActionRouteAgent,
			Reason:     "LLM返回非JSON格式",
		}
	}

	var resp llmIntentResponse
	if err := json.Unmarshal([]byte(jsonStr), &resp); err != nil {
		return IntentResult{
			Intent:     IntentUnknown,
			Confidence: 0.0,
			Source:     SourceLLM,
			Action:     ActionRouteAgent,
			Reason:     fmt.Sprintf("JSON解析失败: %v", err),
		}
	}

	if resp.Slots == nil {
		resp.Slots = make(map[string]string)
	}

	return IntentResult{
		Intent:     IntentType(resp.Intent),
		Confidence: resp.Confidence,
		Source:     SourceLLM,
		Action:     ActionRouteAgent,
		Slots:      resp.Slots,
		Reason:     "LLM意图识别",
	}
}

// extractJSON 从可能包含多余文本的字符串中提取 JSON 对象。
// 策略：找第一个 { 到最后一个 } 之间的内容。
func extractJSON(s string) string {
	start := strings.Index(s, "{")
	if start == -1 {
		return ""
	}
	end := strings.LastIndex(s, "}")
	if end == -1 || end <= start {
		return ""
	}
	return s[start : end+1]
}
