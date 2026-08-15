package tools

import (
	"fmt"

	"rag-agent/internal/agent/model"
)

// OperationOutput 平台写操作的通用返回结构。
type OperationOutput struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// validateAppAndVersion 校验 app_id 与 version_id 均已存在，返回空串表示通过。
func validateAppAndVersion(store *model.MockDataStore, appID, versionID string) string {
	app, err := store.FindApp(appID)
	if err != nil {
		return fmt.Sprintf("查询 app 失败: %v", err)
	}
	if app == nil {
		return fmt.Sprintf("app_id %s 不存在", appID)
	}
	ver, err := store.FindVersion(versionID)
	if err != nil {
		return fmt.Sprintf("查询 version 失败: %v", err)
	}
	if ver == nil {
		return fmt.Sprintf("version_id %s 不存在", versionID)
	}
	return ""
}
