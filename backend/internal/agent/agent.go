package agent

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/adk"

	"rag-agent/internal/agent/domain"
)

// AgentType 标识子 agent 的枚举，供 Host 路由和外部调用方使用。
type AgentType string

const (
	// AppAssistant 应用管理助手，覆盖应用全生命周期操作。
	AppAssistant AgentType = "resource_assistant"
	// AuditAssistant 审核诊断助手，聚焦审核流程咨询与状态诊断。
	AuditAssistant AgentType = "audit_assistant"
)

// NewAgent 按类型创建对应的子 agent。
//
// 这是 agent 域的唯一入口：Host agent 在此枚举所有子 agent 并包装为 tool；
// 外部调用方（internal/app）也只依赖此函数，不直接 import domain。
// 新增子 agent 只需在 switch 增加一个 case。
func NewAgent(ctx context.Context, agentType AgentType) (adk.Agent, error) {
	switch agentType {
	case AppAssistant:
		return domain.NewAppAssistantAgent(ctx)
	case AuditAssistant:
		return domain.NewAuditAssistantAgent(ctx)
	default:
		return nil, fmt.Errorf("agent: unknown agent type: %s", agentType)
	}
}
