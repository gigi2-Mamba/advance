package domain

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/adk"
	componenttool "github.com/cloudwego/eino/components/tool"

	"rag-agent/internal/agent/builder"
	"rag-agent/internal/agent/tools"
)

// NewAppAssistantAgent 创建应用管理助手智能体。
// 覆盖应用创建、版本发布、区域更新、上下架全生命周期管理，挂载知识检索与平台操作两类工具。
func NewAppAssistantAgent(ctx context.Context) (adk.Agent, error) {
	agentTools, err := buildAppAssistantTools()
	if err != nil {
		return nil, err
	}
	// 封装的一个agent spec，包含agent的名称、显示名称、描述、基础指令、最大迭代次数、工具集
	return builder.NewAgent(ctx, builder.AgentSpec{
		Name:            "resource_assistant",
		DisplayName:     "ResourceAssistantAgent",
		Description:     "应用资源管理助手，负责应用资源创建、版本发布、区域更新、上架和下架等全生命周期操作",
		BaseInstruction: AppHelperAgentBaseInstruction,
		MaxIterations:   15,
		Tools:           agentTools,
	})
}

// buildAppAssistantTools 组装应用管理助手需要的工具集。
// 挂载四类工具：知识检索、区域语言查询、新增语言资源、新增区域分发配置。
func buildAppAssistantTools() ([]componenttool.BaseTool, error) {
	knowledgeTool, err := tools.NewKnowledgeSearchTool()
	if err != nil {
		return nil, fmt.Errorf("app assistant: build knowledge_search tool failed: %w", err)
	}

	regionLangTool, err := tools.NewQueryRegionLangTool()
	if err != nil {
		return nil, fmt.Errorf("app assistant: build query_region_lang_support tool failed: %w", err)
	}

	newLangTool, err := tools.NewNewLangTool()
	if err != nil {
		return nil, fmt.Errorf("app assistant: build new_lang tool failed: %w", err)
	}

	newRegionTool, err := tools.NewNewRegionTool()
	if err != nil {
		return nil, fmt.Errorf("app assistant: build new_region tool failed: %w", err)
	}

	return []componenttool.BaseTool{knowledgeTool, regionLangTool, newLangTool, newRegionTool}, nil
}
