package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"rag-agent/internal/infra/mcp"
	"strconv"
	"strings"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

// KnowledgeSearchInput 知识库检索工具的入参。
type KnowledgeSearchInput struct {
	Query string   `json:"query" jsonschema:"description=要检索的关键词或问题，聚焦核心概念"`
	KBIDs []uint64 `json:"kb_ids,omitempty" jsonschema:"description=限定检索的知识库 ID 列表；为空时使用系统默认知识库"`
	TopK  int      `json:"top_k,omitempty" jsonschema:"description=最多返回的文档数量；为空时使用系统默认值"`
}

// KnowledgeSearchOutput 知识库检索工具的返回。
type KnowledgeSearchOutput struct {
	Documents []DocumentInfo `json:"documents" jsonschema:"description=检索到的相关文档列表"`
	Count     int            `json:"count" jsonschema:"description=检索到的文档数量"`
}

// DocumentInfo 单条检索结果的精简结构，避免把 ragop 原始响应直接透传给 agent。
type DocumentInfo struct {
	Content    string  `json:"content"`
	Score      float32 `json:"score"`
	KBID       uint64  `json:"kb_id,omitempty"`
	DocumentID uint64  `json:"document_id,omitempty"`
	ChunkID    string  `json:"chunk_id,omitempty"`
	FileName   string  `json:"file_name,omitempty"`
}

// KnowledgeSearch 执行知识库检索。
// 重点抓一下
func KnowledgeSearch(ctx context.Context, req *KnowledgeSearchInput) (*KnowledgeSearchOutput, error) {
	if req == nil || req.Query == "" {
		// 提前返回
		return &KnowledgeSearchOutput{Documents: []DocumentInfo{}, Count: 0}, nil
	}

	toolName, defaults := resolveKnowledgeSearchConfig()
	mcpInput := retrieveKnowledgeInput{
		Query: req.Query,
		KBIDs: req.KBIDs,
		TopK:  req.TopK,
	}
	if len(mcpInput.KBIDs) == 0 {
		mcpInput.KBIDs = defaults.KBIDs
	}
	if mcpInput.TopK <= 0 {
		mcpInput.TopK = defaults.TopK
	}

	session := mcp.Get("rag")
	if session == nil {
		return nil, fmt.Errorf("mcp session 'rag' not registered")
	}
	result, err := session.CallTool(ctx, toolName, mcpInput)
	if err != nil {
		return nil, err
	}
	if result.IsError {
		raw, _ := json.Marshal(result.StructuredContent)
		return nil, fmt.Errorf("rag mcp: tool %s returned error: %s", toolName, string(raw))
	}

	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return nil, fmt.Errorf("rag mcp: marshal structured content failed: %w", err)
	}
	var out retrieveKnowledgeOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("rag mcp: unmarshal retrieve output failed: %w raw=%s", err, string(raw))
	}

	documents := make([]DocumentInfo, 0, len(out.Items))
	for _, item := range out.Items {
		documents = append(documents, DocumentInfo{
			Content:    item.Content,
			Score:      float32(item.Score),
			KBID:       item.Citation.KBID,
			DocumentID: item.Citation.DocumentID,
			ChunkID:    item.Citation.ChunkID,
			FileName:   item.Citation.FileName,
		})
	}
	return &KnowledgeSearchOutput{
		Documents: documents,
		Count:     len(documents),
	}, nil
}

// NewKnowledgeSearchTool 创建知识库检索工具。
// 工具名固定为 knowledge_search，与 AppHelperAgentBaseInstruction 中声明的工具名保持一致。
func NewKnowledgeSearchTool() (tool.InvokableTool, error) {
	return utils.InferTool(
		"knowledge_search",
		"从内部知识库检索信息，回答流程、规范或如何操作类的问题",
		KnowledgeSearch,
	)
}

const defaultRAGMCPToolName = "retrieve_knowledge"

// defaultRAGMCPKBID 兜底检索的知识库 ID。
// rag server 要求请求必须携带 kb_id/kb_ids，缺省时检索该知识库；
// 与 demo/mcp_client_example_test.go 中验证过的本地真实知识库（tenant_id=1）保持一致。
const defaultRAGMCPKBID uint64 = 1

type knowledgeSearchDefaults struct {
	KBIDs []uint64
	TopK  int
}

// resolveKnowledgeSearchConfig 返回 knowledge_search 使用的远端 MCP tool 名与默认参数。
// KBIDs/TopK 提供内置兜底默认值（kb_id=1、top_k=5），
// 环境变量 RAG_MCP_TOOL_NAME / RAG_MCP_TOP_K / RAG_MCP_KB_IDS 存在时优先生效覆盖。
func resolveKnowledgeSearchConfig() (string, knowledgeSearchDefaults) {
	toolName := defaultRAGMCPToolName
	// 兜底默认值：不带 kb_id 时 rag server 会拒绝请求，故默认检索真实存在的知识库 1。
	defaults := knowledgeSearchDefaults{KBIDs: []uint64{defaultRAGMCPKBID}, TopK: 5}

	if envToolName := os.Getenv("RAG_MCP_TOOL_NAME"); envToolName != "" {
		toolName = envToolName
	}
	if envTopK := os.Getenv("RAG_MCP_TOP_K"); envTopK != "" {
		if v, err := strconv.Atoi(envTopK); err == nil && v > 0 {
			defaults.TopK = v
		}
	}
	if envKBIDs := os.Getenv("RAG_MCP_KB_IDS"); envKBIDs != "" {
		for _, s := range strings.Split(envKBIDs, ",") {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			if id, err := strconv.ParseUint(s, 10, 64); err == nil {
				defaults.KBIDs = append(defaults.KBIDs, id)
			}
		}
	}

	return toolName, defaults
}

// retrieveKnowledgeInput 与 ragop RetrieveKnowledgeInput 对齐，用于构造 CallTool Arguments。
type retrieveKnowledgeInput struct {
	Query           string         `json:"query"`
	KBIDs           []uint64       `json:"kb_ids,omitempty"`
	KBID            uint64         `json:"kb_id,omitempty"`
	TopK            int            `json:"top_k,omitempty"`
	StrategyProfile string         `json:"strategy_profile,omitempty"`
	MetadataFilter  map[string]any `json:"metadata_filter,omitempty"`
}

// retrieveKnowledgeOutput 与 ragop RetrieveKnowledgeOutput 对齐，用于解析 StructuredContent。
type retrieveKnowledgeOutput struct {
	RequestID          string         `json:"request_id"`
	Items              []retrieveItem `json:"items"`
	StrategyVersion    string         `json:"strategy_version,omitempty"`
	RequestCost        any            `json:"request_cost,omitempty"`
	CitationCheck      any            `json:"citation_check,omitempty"`
	Refusal            any            `json:"refusal,omitempty"`
	EvidenceGateResult string         `json:"evidence_gate_result,omitempty"`
}

type retrieveItem struct {
	Content  string   `json:"content"`
	Score    float64  `json:"score"`
	Citation citation `json:"citation"`
	Source   source   `json:"source"`
}

type citation struct {
	KBID       uint64 `json:"kb_id"`
	DocumentID uint64 `json:"document_id"`
	ChunkID    string `json:"chunk_id"`
	FileName   string `json:"file_name"`
	ChunkIndex int    `json:"chunk_index"`
}

type source struct {
	Route            string `json:"route"`
	Collection       string `json:"collection"`
	RetrieverVersion string `json:"retriever_version"`
}
