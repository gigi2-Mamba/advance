package domain

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/adk"
	componenttool "github.com/cloudwego/eino/components/tool"

	"rag-agent/internal/agent/builder"
	"rag-agent/internal/agent/tools"
)

// NewAuditAssistantAgent 创建审核诊断助手智能体。
// 聚焦审核流程咨询与状态诊断引导，仅挂载知识检索工具，不执行写操作。
func NewAuditAssistantAgent(ctx context.Context) (adk.Agent, error) {
	agentTools, err := buildAuditAssistantTools()
	if err != nil {
		return nil, err
	}

	return builder.NewAgent(ctx, builder.AgentSpec{
		Name:            "audit_assistant",
		DisplayName:     "AuditAssistantAgent",
		Description:     "审核诊断助手，负责审核流程咨询、状态诊断引导和审核规范答疑",
		BaseInstruction: AuditAssistantBaseInstruction,
		MaxIterations:   15,
		Tools:           agentTools,
	})
}

// buildAuditAssistantTools 组装审核诊断助手需要的工具集。
// 审核助手定位为知识问答与诊断引导，仅挂载知识检索工具，不挂载写操作工具。
func buildAuditAssistantTools() ([]componenttool.BaseTool, error) {
	knowledgeTool, err := tools.NewKnowledgeSearchTool()
	if err != nil {
		return nil, fmt.Errorf("audit assistant: build knowledge_search tool failed: %w", err)
	}
	return []componenttool.BaseTool{knowledgeTool}, nil
}
