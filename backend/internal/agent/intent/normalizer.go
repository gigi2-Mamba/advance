package intent

import (
	"strings"
	"unicode"
)

// MaxInputLength 输入最大长度（rune 计数），超过则截断。
const MaxInputLength = 2000

// Normalizer 用户输入规范化器。
// 负责在意图识别前对原始输入做清洗，消除全半角差异、控制字符等噪声干扰，
// 提升后续 AC 匹配和规则识别的准确率。
type Normalizer struct {
	maxLength int
}

// NewNormalizer 创建输入规范化器。
func NewNormalizer() *Normalizer {
	return &Normalizer{maxLength: MaxInputLength}
}

// Normalize 执行输入规范化。
// 步骤：去首尾空白 -> 全角转半角并去控制字符 -> 合并多余空格 -> 长度检查。
func (n *Normalizer) Normalize(raw string) NormalizedInput {
	s := strings.TrimSpace(raw)
	s = normalizeRunes(s)
	s = collapseSpaces(s)

	truncated := false
	runeLen := len([]rune(s))
	if runeLen > n.maxLength {
		s = string([]rune(s)[:n.maxLength])
		truncated = true
		runeLen = n.maxLength
	}

	return NormalizedInput{
		Raw:       raw,
		Cleaned:   s,
		Truncated: truncated,
		Length:    runeLen,
	}
}

// normalizeRunes 遍历 rune，执行全角转半角并过滤控制字符。
func normalizeRunes(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			continue
		}
		b.WriteRune(toHalfWidth(r))
	}
	return b.String()
}

// toHalfWidth 将全角字符转换为半角。
func toHalfWidth(r rune) rune {
	switch {
	case r == '\u3000':
		return ' '
	case r >= '\uFF01' && r <= '\uFF5E':
		return r - 0xFEE0
	default:
		return r
	}
}

// collapseSpaces 将连续多个空格/制表符合并为单个空格。
func collapseSpaces(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	for _, r := range s {
		if r == ' ' || r == '\t' {
			if !prevSpace {
				b.WriteRune(' ')
				prevSpace = true
			}
			continue
		}
		prevSpace = false
		b.WriteRune(r)
	}
	return b.String()
}
