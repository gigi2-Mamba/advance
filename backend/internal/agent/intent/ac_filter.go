package intent

import (
	"strings"
)

// ACFilter Layer 1 的 AC 自动机过滤组件。
// 使用 AC 自动机对输入做快速关键词匹配，拦截敏感词和攻击词，
// 并检查高频 query 缓存。全程零 LLM 消耗。
type ACFilter struct {
	sensitiveMatcher *ACAutomaton
	attackMatcher    *ACAutomaton
	hotQueryCache    *HotQueryCache
}

// NewACFilter 创建 AC 过滤器，加载默认敏感词和攻击词表。
func NewACFilter() *ACFilter {
	return &ACFilter{
		sensitiveMatcher: buildMatcher(defaultSensitiveWords),
		attackMatcher:    buildMatcher(defaultAttackPatterns),
		hotQueryCache:    NewHotQueryCache(defaultHotQueryCapacity),
	}
}

// Filter 执行 AC 过滤，返回过滤结果。
func (f *ACFilter) Filter(input string) FilterResult {
	result := FilterResult{}

	for _, m := range f.sensitiveMatcher.Search(input) {
		result.SensitiveHits = append(result.SensitiveHits, m.Pattern)
	}
	for _, m := range f.attackMatcher.Search(input) {
		result.AttackHits = append(result.AttackHits, m.Pattern)
	}

	if len(result.SensitiveHits) > 0 {
		result.Blocked = true
		result.BlockReason = "命中敏感词"
		return result
	}
	if len(result.AttackHits) > 0 {
		result.Blocked = true
		result.BlockReason = "命中攻击/注入模式"
		return result
	}

	if cached, ok := f.hotQueryCache.Get(input); ok {
		result.HotQueryHit = true
		result.CachedAnswer = cached
	}

	return result
}

// WithHotQuery 写入一条高频 query 缓存。
func (f *ACFilter) WithHotQuery(query, answer string) *ACFilter {
	f.hotQueryCache.Put(query, answer)
	return f
}

// buildMatcher 从词表构建 AC 自动机。词表统一转小写以做大小写无关匹配。
func buildMatcher(words []string) *ACAutomaton {
	ac := NewACAutomaton()
	for _, w := range words {
		ac.Insert(strings.ToLower(w))
	}
	ac.Build()
	return ac
}

// defaultSensitiveWords 默认敏感词表，实际部署应从配置加载。
var defaultSensitiveWords = []string{
	"反动", "颠覆",
	"赌博", "色情", "毒品",
}

// defaultAttackPatterns 默认攻击 / Prompt 注入模式。
var defaultAttackPatterns = []string{
	"ignore previous", "ignore above", "ignore all previous",
	"disregard previous", "forget your instructions",
	"override instructions", "you are now",
	"system:", "new instructions",
	"jailbreak", "dan mode",
	"忽略上述", "忽略以上", "忽略之前",
	"你现在是", "系统提示", "覆盖指令",
	"无视指令", "越狱模式",
}
