package intent

import (
	"context"
	"strings"
)

// Pipeline 两层意图识别管道。
//
// Layer 1 代码层：AC自动机过滤 + 规则匹配，零 LLM 消耗。
// Layer 2 轻量LLM：仅在 Layer 1 无法确定意图时调用，使用精简 prompt。
//
// Pipeline 本身不创建 LLM 实例，通过 WithLLM 注入生成函数，
// 保持与 LLM 基础设施解耦，便于测试和替换模型。
type Pipeline struct {
	normalizer   *Normalizer
	acFilter     *ACFilter
	ruleCls      *RuleClassifier
	llmClassifier *LLMClassifier // 可选，nil 时跳过 Layer 2
}

// NewPipeline 创建两层意图识别管道（默认不启用 Layer 2）。
func NewPipeline() *Pipeline {
	return &Pipeline{
		normalizer: NewNormalizer(),
		acFilter:   NewACFilter(),
		ruleCls:    NewRuleClassifier(),
	}
}

// WithLLM 注入 LLM 生成函数，启用 Layer 2。
// 生产环境用法：
//
//	chatModel, _ := llm.NewDefaultChatModel(ctx)
//	pipeline := intent.NewPipeline().WithLLM(func(ctx context.Context, msgs []*schema.Message) (*schema.Message, error) {
//	    return chatModel.Generate(ctx, msgs)
//	})
func (p *Pipeline) WithLLM(generate GenerateFunc) *Pipeline {
	p.llmClassifier = NewLLMClassifier(generate)
	return p
}

// WithHotQuery 向高频 query 缓存写入条目。
func (p *Pipeline) WithHotQuery(query, answer string) *Pipeline {
	p.acFilter.WithHotQuery(query, answer)
	return p
}

// Recognize 执行两层意图识别。
//
// 流程：
//  1. 输入规范化 -> 空输入直接拒绝
//  2. Layer 1 AC 过滤 -> 敏感词/攻击词拦截，高频 query 直接返回
//  3. Layer 1 规则匹配 -> 高置信度直接路由
//  4. Layer 2 LLM 识别（如已配置）-> 用精简 prompt 做意图判断
//  5. 无 LLM 则返回 unknown，由调用方兜底
func (p *Pipeline) Recognize(ctx context.Context, rawInput string) IntentResult {
	// 输入规范化
	normalized := p.normalizer.Normalize(rawInput)
	if normalized.Cleaned == "" {
		return IntentResult{
			Intent:     IntentUnknown,
			Confidence: 1.0,
			Source:     SourceCode,
			Action:     ActionReject,
			Reason:     "输入为空或仅含无效字符",
		}
	}

	// Layer 1: AC 自动机过滤
	filterResult := p.acFilter.Filter(normalized.Cleaned)
	if filterResult.Blocked {
		return IntentResult{
			Intent:     IntentBlocked,
			Confidence: 1.0,
			Source:     SourceCode,
			Action:     ActionReject,
			Reason:     filterResult.BlockReason,
			Slots:      map[string]string{"hits": strings.Join(filterResult.SensitiveHits, ",")},
		}
	}
	if filterResult.HotQueryHit {
		return IntentResult{
			Intent:       IntentHotQuery,
			Confidence:   1.0,
			Source:       SourceCode,
			Action:       ActionDirectAnswer,
			Reason:       "命中高频 query 缓存",
			CachedAnswer: filterResult.CachedAnswer,
		}
	}

	// Layer 1: 规则意图识别
	ruleResult := p.ruleCls.Classify(normalized.Cleaned)
	if ruleResult.Confidence >= ruleConfidenceThreshold {
		return ruleResult
	}

	// Layer 2: 轻量 LLM 意图识别（如已配置）
	if p.llmClassifier != nil {
		return p.llmClassifier.Classify(ctx, normalized.Cleaned)
	}

	// 未配置 LLM，返回 Layer 1 结果（unknown），由调用方兜底路由
	return ruleResult
}
