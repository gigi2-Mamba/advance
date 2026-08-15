package intent

// ACAutomaton AC自动机（Aho-Corasick），用于多模式串高效匹配。
//
// 一次构建后可在 O(n+m) 时间内同时在文本中查找多个关键词，
// 其中 n 为文本长度，m 为匹配结果数。
// 相比逐个关键词 Contains 扫描，在词表较大时性能优势显著。
type ACAutomaton struct {
	root *acNode
}

// acNode AC自动机的 trie 节点。
type acNode struct {
	children map[rune]*acNode
	fail     *acNode  // 失败指针，指向最长真后缀对应的节点
	output   []string // 命中的模式串列表（含 fail 链继承的 output）
	isEnd    bool     // 是否为某个模式串的结束节点
}

// NewACAutomaton 创建空AC自动机。
func NewACAutomaton() *ACAutomaton {
	return &ACAutomaton{root: newACNode()}
}

func newACNode() *acNode {
	return &acNode{children: make(map[rune]*acNode)}
}

// Insert 向自动机中添加一个模式串。必须在 Build 之前调用。
func (a *ACAutomaton) Insert(pattern string) {
	if pattern == "" {
		return
	}
	node := a.root
	for _, ch := range pattern {
		child, ok := node.children[ch]
		if !ok {
			child = newACNode()
			node.children[ch] = child
		}
		node = child
	}
	node.isEnd = true
	node.output = append(node.output, pattern)
}

// Build 构建失败指针。所有模式串插入完毕后必须调用一次。
// 失败指针指向当前路径的最长真后缀所对应的节点，
// 使得在主串中失配时能沿 fail 链快速跳转，无需回溯。
func (a *ACAutomaton) Build() {
	queue := make([]*acNode, 0, 128)
	// 根的直接子节点，fail 统一指向根
	for _, child := range a.root.children {
		child.fail = a.root
		queue = append(queue, child)
	}
	// BFS 逐层构建 fail 指针
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for ch, child := range current.children {
			failNode := current.fail
			for failNode != nil {
				if failChild, ok := failNode.children[ch]; ok {
					child.fail = failChild
					// 继承 fail 节点的 output，实现后缀匹配
					child.output = append(child.output, failChild.output...)
					break
				}
				failNode = failNode.fail
			}
			if child.fail == nil {
				child.fail = a.root
			}
			queue = append(queue, child)
		}
	}
}

// Match 描述一次匹配结果。
type Match struct {
	Pattern string // 命中的模式串
	Start   int    // 在文本中的起始位置（rune 索引）
	End     int    // 结束位置（rune 索引，不包含）
}

// Search 在文本中查找所有命中的模式串。
func (a *ACAutomaton) Search(text string) []Match {
	var matches []Match
	node := a.root
	runes := []rune(text)
	for i, ch := range runes {
		for node != a.root {
			if _, ok := node.children[ch]; ok {
				break
			}
			node = node.fail
		}
		if child, ok := node.children[ch]; ok {
			node = child
		}
		if len(node.output) > 0 {
			for _, pattern := range node.output {
				patternRunes := []rune(pattern)
				start := i - len(patternRunes) + 1
				matches = append(matches, Match{
					Pattern: pattern,
					Start:   start,
					End:     i + 1,
				})
			}
		}
	}
	return matches
}

// Contains 判断文本中是否包含任一模式串。命中即返回，比 Search 更快。
func (a *ACAutomaton) Contains(text string) bool {
	node := a.root
	for _, ch := range text {
		for node != a.root {
			if _, ok := node.children[ch]; ok {
				break
			}
			node = node.fail
		}
		if child, ok := node.children[ch]; ok {
			node = child
		}
		if len(node.output) > 0 {
			return true
		}
	}
	return false
}
