// Package admin 提供管理员介入会话状态的能力。
//
// 当前定位：让人工客服直接查看与修正 agent 的工作记忆。agent 本身无状态，
// 所有"认知状态"（意图/槽位/任务上下文/资源就绪状态）都挂在 session.WorkingMemory 上，
// 修正它即等于纠正 agent 对当前会话的判断。这是 M4 规划中"人工接管"的最小子集--
// 只改工作记忆，不涉及执行过程中的 pause/resume。
package admin

import "rag-agent/internal/session"

// UpdateMemoryRequest 管理员修改工作记忆请求。
// 采用子结构级部分更新：仅当对应指针非 nil 时替换该维度，nil 表示不改动。
// 这样管理员可定向修正某个维度（如只改 Task 状态），无需发送完整工作记忆，
// 也避免全量替换误清空其它维度。
type UpdateMemoryRequest struct {
	Task     *session.TaskContext   `json:"task,omitempty"`
	Input    *session.InputContext  `json:"input,omitempty"`
	Resource *session.ResourceState `json:"resource,omitempty"`
}

// SessionView 会话只读视图，供管理员查看当前会话状态。
// 不直接返回原始 Session，避免泄露短期记忆全文，只暴露轮次数与工作记忆。
type SessionView struct {
	SessionID     string                         `json:"session_id"`
	RoundCount    int                            `json:"round_count"`
	WorkingMemory *session.ResourceWorkingMemory `json:"working_memory"`
}

// GetSession 返回指定会话的只读视图。
// 会话不存在返回 session.ErrSessionNotFound，由调用方映射为 404。
func GetSession(sessionID string) (*SessionView, error) {
	sess := session.Manager().Get(sessionID)
	if sess == nil {
		return nil, session.ErrSessionNotFound
	}
	return &SessionView{
		SessionID:     sess.SessionID,
		RoundCount:    len(sess.RecentRounds),
		WorkingMemory: sess.WorkingMemory,
	}, nil
}

// UpdateMemory 按请求部分更新指定会话的工作记忆。
// 在 SessionManager 锁内执行 read-modify-write，避免与对话流程的并发写入互相覆盖。
// 会话不存在返回 session.ErrSessionNotFound。
func UpdateMemory(sessionID string, req UpdateMemoryRequest) (*session.ResourceWorkingMemory, error) {
	var updated *session.ResourceWorkingMemory
	err := session.Manager().MutateWorkingMemory(sessionID, func(wm *session.ResourceWorkingMemory) {
		if req.Task != nil {
			wm.Task = *req.Task
		}
		if req.Input != nil {
			wm.Input = *req.Input
		}
		if req.Resource != nil {
			wm.Resource = *req.Resource
		}
		updated = wm
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// DeleteSession 删除指定会话的本地缓存与 Redis 数据。
// 幂等：会话不存在不报错，供管理员重置会话使用。
func DeleteSession(sessionID string) {
	session.Manager().DeleteSession(sessionID)
}
