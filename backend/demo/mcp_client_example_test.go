package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ragOp MCP server 暴露的 input/output 定义见：
// rag-retrievalOps/backend/internal/mcp/handler/retrieve.go（RetrieveKnowledgeInput / RetrieveKnowledgeOutput）
// rag-retrievalOps/backend/internal/mcp/client/rag_client.go（RetrieveItem / Citation / Source）
// client 侧按相同 schema 构造入参、解析出参，保持与 server 协议对齐。

// retrieveKnowledgeInput 与 ragOp RetrieveKnowledgeInput 对齐，用于构造 CallTool Arguments。
type retrieveKnowledgeInput struct {
	Query           string         `json:"query"`
	KBIDs           []uint64       `json:"kb_ids,omitempty"`
	KBID            uint64         `json:"kb_id,omitempty"`
	TopK            int            `json:"top_k,omitempty"`
	StrategyProfile string         `json:"strategy_profile,omitempty"` //  应该给个示例阿
	MetadataFilter  map[string]any `json:"metadata_filter,omitempty"`
}

// retrieveKnowledgeOutput 与 ragOp RetrieveKnowledgeOutput 对齐，用于解析 StructuredContent。
type retrieveKnowledgeOutput struct {
	RequestID          string         `json:"request_id"`
	Items              []retrieveItem `json:"items"`
	StrategyVersion    string         `json:"strategy_version,omitempty"` //  这个什么策略版本真的扯淡
	RequestCost        any            `json:"request_cost,omitempty"`
	CitationCheck      any            `json:"citation_check,omitempty"`
	Refusal            any            `json:"refusal,omitempty"`
	EvidenceGateResult string         `json:"evidence_gate_result,omitempty"`
}

// retrieveItem 与 ragOp RetrieveItem 对齐。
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

// 引用信息的源头
type source struct {
	Route            string `json:"route"`
	Collection       string `json:"collection"`
	RetrieverVersion string `json:"retriever_version"`
}

// authRoundTripper 给每个请求注入 Bearer token。
// 该 token 同时用于：MCP server 鉴权（passThroughTokenVerifier 只要非空就放行）
// 和透传给 RAG server 的 /v1/retrieve（见 ragOp handler/retrieve.go resolveAuthorization）。
// 不带 Origin：本地 MCP_ALLOWED_ORIGINS 为空且 RequireOriginHeader=false 时 ragOp 不校验 Origin。
type authRoundTripper struct {
	base  http.RoundTripper // 只要包装这个就行了
	token string
}

// 就是实现了这一个垃圾东西，实现了roundtripper的方法就充当了client
func (r *authRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	req.Header.Set("Authorization", "Bearer "+r.token)
	return r.base.RoundTrip(req)
}

// newRagOpTransport 构造直连 ragOp MCP server 的 HTTP transport。
func newRagOpTransport(endpoint, token string) *mcp.StreamableClientTransport {
	return &mcp.StreamableClientTransport{
		Endpoint: endpoint,
		HTTPClient: &http.Client{
			Timeout:   10 * time.Second,
			Transport: &authRoundTripper{base: http.DefaultTransport, token: token},
		},
	}
}

// TestMCPClientExample 演示 MCP client 直连真实 ragOp MCP server：
// 1. StreamableClientTransport 连 http://127.0.0.1:8898/mcp
// 2. ListTools 拿到 ragOp 暴露的 retrieve_knowledge
// 3. 按 RetrieveKnowledgeInput schema 传参调用 CallTool
// 4. 按 RetrieveKnowledgeOutput schema 解析 StructuredContent
func TestMCPClientExample(t *testing.T) {
	token := os.Getenv("RAG_MCP_TOKEN")
	if token == "" {
		t.Skip("未设置 RAG_MCP_TOKEN，跳过真实 MCP 集成测试")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	client := mcp.NewClient(&mcp.Implementation{Name: "advance-mcp-client", Version: "0.1.0"}, nil)
	// mcp 的 一个connect 抽象作为 client.Connect的参数
	session, err := client.Connect(ctx, newRagOpTransport("http://127.0.0.1:8898/mcp", token), nil)
	if err != nil {
		t.Fatalf("client.Connect() error = %v", err)
	}
	defer session.Close()

	listResult, err := session.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	for _, tool := range listResult.Tools {
		t.Logf("tool: %s - %s", tool.Name, tool.Description)
	}

	// kb_id=1 是本地 DB kb_knowledge_base 表里真实存在的知识库（tenant_id=1）
	in := retrieveKnowledgeInput{
		Query: "如何配置鉴权",
		KBIDs: []uint64{1},
		TopK:  5,
	}
	callResult, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "retrieve_knowledge",
		Arguments: toMap(t, in),
	})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	logCallResult(t, callResult)
}

// logCallResult 解析并打印 CallTool 结果：先打 readable text，再按 output schema 解析 StructuredContent。
func logCallResult(t *testing.T, result *mcp.CallToolResult) {
	t.Helper()
	if len(result.Content) > 0 {
		if text, ok := result.Content[0].(*mcp.TextContent); ok {
			t.Logf("text content:\n%s", text.Text)
		}
	}
	raw, _ := json.Marshal(result.StructuredContent)
	if result.IsError {
		t.Logf("tool error payload: %s", string(raw))
		return
	}
	var out retrieveKnowledgeOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal StructuredContent: %v raw=%s", err, string(raw))
	}
	t.Logf("structured: request_id=%s items=%d evidence=%s strategy=%s",
		out.RequestID, len(out.Items), out.EvidenceGateResult, out.StrategyVersion)
	for i, item := range out.Items {
		t.Logf("  [%d] score=%.4f route=%s file=%s\n      %s",
			i+1, item.Score, item.Source.Route, item.Citation.FileName, truncate(item.Content, 200))
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// toMap 把 input 结构体转成 CallTool 需要的 map[string]any，字段名与 server schema 对齐。
func toMap(t *testing.T, v any) map[string]any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal input: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("unmarshal input: %v", err)
	}
	return m
}
