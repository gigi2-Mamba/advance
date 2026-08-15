package tools

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"

	"rag-agent/internal/agent/model"
)

// NewRegionInput 新增区域分发配置工具的入参。
type NewRegionInput struct {
	AppID           string `json:"app_id" jsonschema:"description=应用ID,required"`
	VersionID       string `json:"version_id" jsonschema:"description=版本ID,required"`
	Region          string `json:"region" jsonschema:"description=区域代码（如 JP/HK/DE）,required"`
	ReleaseStrategy string `json:"release_strategy" jsonschema:"description=发布策略（如 full_release/phased_rollout）,required"`
}

// ExecuteNewRegion 往 region_version.jsonl 追加一条区域分发配置。
//
// 新建区域配置默认未上线、发布开关关闭，需人工审核后再开启。
func ExecuteNewRegion(_ context.Context, req *NewRegionInput) (*OperationOutput, error) {
	if req == nil {
		return &OperationOutput{Success: false, Message: "request is nil"}, nil
	}

	store := model.NewDefaultMockDataStore()

	if msg := validateAppAndVersion(store, req.AppID, req.VersionID); msg != "" {
		return &OperationOutput{Success: false, Message: msg}, nil
	}

	rv := model.RegionVersion{
		RegionVersionID: fmt.Sprintf("30000%07d", time.Now().Unix()%10000000),
		AppID:           req.AppID,
		VersionID:       req.VersionID,
		Region:          req.Region,
		// 新建区域配置默认未上线、发布开关关闭，需人工审核后再开启。
		OnlineStatus:    "pending",
		PublishSwitch:   false,
		ReleaseStrategy: req.ReleaseStrategy,
		ConfigVersion:   "cfg_v1",
		Visibility:      "hidden",
		LangResources:  []model.LangResource{},
		UpdatedAt:       model.NullableTime{Time: time.Now()},
	}

	if err := store.AppendRegionVersion(rv); err != nil {
		return &OperationOutput{Success: false, Message: fmt.Sprintf("写入区域版本失败: %v", err)}, nil
	}
	log.Printf("[new_region] app=%s version=%s region=%s", req.AppID, req.VersionID, req.Region)
	return &OperationOutput{
		Success: true,
		Message: fmt.Sprintf("已为版本 %s 新增区域 %s 的分发配置", req.VersionID, req.Region),
		Data:    rv,
	}, nil
}

// NewNewRegionTool 创建新增区域分发配置工具。
func NewNewRegionTool() (tool.InvokableTool, error) {
	return utils.InferTool(
		"new_region",
		"为指定版本新增一个区域分发配置。区域配置依赖已存在的 version_id。",
		ExecuteNewRegion,
	)
}
