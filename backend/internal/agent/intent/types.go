// Package intent 实现两层意图识别管道。
//
// 设计目标：在调用完整 Agent LLM 之前尽可能确定用户意图，减少不必要的 token 消耗。
// 两层结构：
//   - Layer 1 代码层：AC自动机过滤（敏感词/攻击词/高频query）+ 规则意图匹配（正则/槽位抽取）
//   - Layer 2 轻量LLM：处理 Layer 1 无法确定的复杂意图，使用精简 prompt 消耗少量 token
package intent

// IntentType 意图分类标签。
type IntentType string

const (
	// IntentNewLanguage 新增语言版本资源
	IntentNewLanguage IntentType = "new_lang"
	// IntentNewRegion 新增区域分发配置
	IntentNewRegion IntentType = "new_region"
	// IntentKnowledgeQA 流程规范答疑
	IntentKnowledgeQA IntentType = "knowledge_qa"
	// IntentUnknown 超出能力范围，兜底
	IntentUnknown IntentType = "unknown"
	// IntentBlocked 命中敏感词或攻击词，被拦截
	IntentBlocked IntentType = "blocked"
	// IntentHotQuery 命中高频query缓存，直接返回
	IntentHotQuery IntentType = "hot_query"
)

// IntentSource 标识意图识别结果来自哪一层。
type IntentSource string

const (
	// SourceCode Layer 1：代码层（AC自动机 + 规则匹配）
	SourceCode IntentSource = "l1_code"
	// SourceLLM Layer 2：轻量LLM意图识别
	SourceLLM IntentSource = "l2_llm"
)

// IntentAction 意图识别后的后续动作，由调用方根据此字段决定如何处理。
type IntentAction string

const (
	// ActionDirectAnswer 直接返回缓存结果，不调用LLM
	ActionDirectAnswer IntentAction = "direct_answer"
	// ActionRouteAgent 路由到子Agent执行
	ActionRouteAgent IntentAction = "route_agent"
	// ActionReject 拒绝处理（敏感/攻击内容）
	ActionReject IntentAction = "reject"
)

// IntentResult 意图识别最终结果。
type IntentResult struct {
	// Intent 意图分类
	Intent IntentType
	// Confidence 置信度 0.0~1.0
	Confidence float64
	// Source 识别来源层
	Source IntentSource
	// Action 后续动作
	Action IntentAction
	// Slots 抽取的槽位键值对
	Slots map[string]string
	// Reason 判断原因，用于可观测性
	Reason string
	// CachedAnswer 当 Action=DirectAnswer 时的缓存回答
	CachedAnswer string
}

// NormalizedInput 输入规范化后的结果。
type NormalizedInput struct {
	// Raw 原始输入
	Raw string
	// Cleaned 规范化后的输入
	Cleaned string
	// Truncated 是否因超长被截断
	Truncated bool
	// Length 规范化后的rune长度
	Length int
}

// FilterResult Layer 1 AC过滤的中间结果。
type FilterResult struct {
	// Blocked 是否被拦截
	Blocked bool
	// BlockReason 拦截原因
	BlockReason string
	// SensitiveHits 命中的敏感词列表
	SensitiveHits []string
	// AttackHits 命中的攻击/注入词列表
	AttackHits []string
	// HotQueryHit 是否命中高频query缓存
	HotQueryHit bool
	// CachedAnswer 高频query的缓存回答
	CachedAnswer string
}
