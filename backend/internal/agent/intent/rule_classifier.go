package intent

import (
	"regexp"
	"strings"
)

// ruleConfidenceThreshold Layer 1 规则识别的置信度阈值。
// 达到此阈值则直接路由，低于此值降级到 Layer 2 LLM。
const ruleConfidenceThreshold = 0.7

// RuleClassifier Layer 1 的规则意图分类组件。
// 基于正则和关键词模式做快速意图识别，高置信度结果可直接路由，
// 避免对所有 query 都调用 LLM 消耗 token。
type RuleClassifier struct {
	rules []intentRule
}

// intentRule 单条意图匹配规则。
type intentRule struct {
	intent     IntentType
	confidence float64
	patterns   []*regexp.Regexp // 正则列表，任一命中即匹配
}

// NewRuleClassifier 创建规则分类器。
func NewRuleClassifier() *RuleClassifier {
	return &RuleClassifier{rules: defaultRules()}
}

// Classify 对规范化后的输入做规则意图识别。
func (c *RuleClassifier) Classify(input string) IntentResult {
	lower := strings.ToLower(input)

	for _, rule := range c.rules {
		if rule.match(lower) {
			slots := extractSlots(lower, rule.intent)
			return IntentResult{
				Intent:     rule.intent,
				Confidence: rule.confidence,
				Source:     SourceCode,
				Action:     ActionRouteAgent,
				Slots:      slots,
				Reason:     "规则匹配命中",
			}
		}
	}

	// 规则未命中，返回 unknown 让 pipeline 决定是否降级到 Layer 2
	return IntentResult{
		Intent:     IntentUnknown,
		Confidence: 0.0,
		Source:     SourceCode,
		Action:     ActionRouteAgent,
		Reason:     "规则未命中",
	}
}

// match 检查输入是否匹配当前规则。
func (r *intentRule) match(lower string) bool {
	for _, p := range r.patterns {
		if p.MatchString(lower) {
			return true
		}
	}
	return false
}

// slotPatterns 预编译的槽位抽取正则。
var (
	appIDPattern     = regexp.MustCompile(`app[_\s-]?id[：:=\s]*([a-zA-Z0-9_-]+)`)
	versionIDPattern = regexp.MustCompile(`version[_\s-]?id[：:=\s]*([a-zA-Z0-9_.-]+)`)
	langPattern      = regexp.MustCompile(`(日语|英语|韩语|中文|法语|德语|西班牙语|葡萄牙语|俄语|阿拉伯语|ja|en|ko|zh|fr|de|es|pt|ru|ar)`)
	regionPattern    = regexp.MustCompile(`\b(cn|jp|us|uk|kr|eu|br|in|ru)\b`)
)

// extractSlots 从输入中抽取业务槽位。
func extractSlots(input string, intent IntentType) map[string]string {
	slots := make(map[string]string)

	if m := appIDPattern.FindStringSubmatch(input); m != nil {
		slots["app_id"] = m[1]
	}
	if m := versionIDPattern.FindStringSubmatch(input); m != nil {
		slots["version_id"] = m[1]
	}

	switch intent {
	case IntentNewLanguage:
		if m := langPattern.FindStringSubmatch(input); m != nil {
			slots["lang"] = m[1]
		}
	case IntentNewRegion:
		if m := regionPattern.FindStringSubmatch(input); m != nil {
			slots["region"] = m[1]
		}
	case IntentKnowledgeQA:
		slots["query"] = input
	}

	return slots
}

// defaultRules 默认规则集，按优先级从高到低排列。
// knowledge_qa 优先于 new_lang/new_region，
// 因为"新增语言版本的流程是什么"同时包含"新增语言"和疑问词，
// 应识别为答疑而非操作请求。
func defaultRules() []intentRule {
	return []intentRule{
		{
			intent:     IntentKnowledgeQA,
			confidence: 0.8,
			patterns: []*regexp.Regexp{
				regexp.MustCompile(`(怎么|如何|什么|为什么|是不是|能不能|可以吗|吗).*(版本|区域|语言|发布|流程|规范|审核|状态|参数|要求|限制)`),
				regexp.MustCompile(`(版本|区域|语言|发布|流程|规范|审核|状态|参数|要求|限制).*(怎么|如何|什么|为什么|是不是|能不能|可以吗|是什么|有哪些)`),
			},
		},
		{
			intent:     IntentNewLanguage,
			confidence: 0.85,
			patterns: []*regexp.Regexp{
				regexp.MustCompile(`(新增|加|补充|发布).*(日语|英语|韩语|中文|法语|德语|西班牙语|葡萄牙语|俄语|阿拉伯语|语言版本|语言资源)`),
				regexp.MustCompile(`new.*lang|add.*lang`),
			},
		},
		{
			intent:     IntentNewRegion,
			confidence: 0.85,
			patterns: []*regexp.Regexp{
				regexp.MustCompile(`(新增|配置|上线到|分发).*(区域|国家|地区)`),
				regexp.MustCompile(`new.*region|add.*region`),
			},
		},
	}
}
