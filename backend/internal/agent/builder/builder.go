package builder

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/adk"
	componenttool "github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"

	"rag-agent/internal/llm"
)

// AgentSpec 描述一个 assistant agent 的静态身份与组装参数。
//
// 为什么用结构体：mianshiba 的 newSpecializedAgent 有 7 个散参数，违反"参数超 6 必须整合"规范。
// 这里把"agent 是什么"集中声明，调用方只填语义字段，组装逻辑收敛到 NewAgent。
type AgentSpec struct {
	Name            string                       // 枚举标识，如 "app_assistant"
	DisplayName     string                       // 对外展示名，如 "AppAssistantAgent"
	Description     string                       // 一句话职责描述，供 Host 路由判断
	BaseInstruction string                       // 领域专属指令
	MaxIterations   int                          // 工具调用最大轮次，0 走 adk 默认值
	Tools           []componenttool.BaseTool     // 挂载的工具集
}

// NewAgent 按 spec 组装一个 eino adk ChatModelAgent。
//
// 这是所有 assistant agent 的公共装配点：创建 chat model -> 填充 ToolsConfig -> 构造 agent。
// 调用方无需感知 adk 细节，新增 agent 只需构造 AgentSpec 后调用本函数。
func NewAgent(ctx context.Context, spec AgentSpec) (adk.Agent, error) {
	chatModel, err := llm.NewDefaultChatModel(ctx)
	if err != nil {
		return nil, fmt.Errorf("builder: create chat model for %s failed: %w", spec.Name, err)
	}

	agentCfg := &adk.ChatModelAgentConfig{
		Name:          spec.DisplayName,
		Description:   spec.Description,
		Instruction:   spec.BaseInstruction,
		Model:         chatModel,
		MaxIterations: spec.MaxIterations,
		ToolsConfig: adk.ToolsConfig{
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools: spec.Tools,
			},
		},
	}

	agent, err := adk.NewChatModelAgent(ctx, agentCfg)
	if err != nil {
		return nil, fmt.Errorf("builder: create agent %s failed: %w", spec.Name, err)
	}
	return agent, nil
}
