package tools

import (
	"context"
	"fmt"
	"log"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"

	"rag-agent/internal/agent/model"
)

// NewLangInput 新增语言资源工具的入参。
type NewLangInput struct {
	AppID          string   `json:"app_id" jsonschema:"description=应用ID,required"`
	VersionID      string   `json:"version_id" jsonschema:"description=版本ID,required"`
	Region         string   `json:"region" jsonschema:"description=区域代码（如 JP/HK/DE）,required"`
	Lang           string   `json:"lang" jsonschema:"description=语言代码（如 ja/en/zh/zh-Hant）,required"`
	AppName        string   `json:"app_name" jsonschema:"description=该语言下的应用名称,required"`
	Description    string   `json:"description" jsonschema:"description=该语言下的应用描述,required"`
	Subtitle       string   `json:"subtitle,omitempty" jsonschema:"description=副标题（可选）"`
	LandscapeImage string   `json:"landscape_image,omitempty" jsonschema:"description=横图URL（可选）"`
	PortraitImage  string   `json:"portrait_image,omitempty" jsonschema:"description=竖图URL（可选）"`
	VideoURLs      []string `json:"video_urls,omitempty" jsonschema:"description=视频URL列表（可选）"`
}

// ExecuteNewLang 往指定区域版本的 lang_resources 追加一门语言资源。
func ExecuteNewLang(_ context.Context, req *NewLangInput) (*OperationOutput, error) {
	if req == nil {
		return &OperationOutput{Success: false, Message: "request is nil"}, nil
	}

	store := model.NewDefaultMockDataStore()

	if msg := validateAppAndVersion(store, req.AppID, req.VersionID); msg != "" {
		return &OperationOutput{Success: false, Message: msg}, nil
	}

	lr := model.LangResource{
		Lang:         req.Lang,
		AppName:      req.AppName,
		Subtitle:     req.Subtitle,
		Description:  req.Description,
		LandscapePic: req.LandscapeImage,
		PortraitPic:  req.PortraitImage,
		Videos:       req.VideoURLs,
	}

	if err := store.AppendLangResource(req.VersionID, req.Region, lr); err != nil {
		return &OperationOutput{Success: false, Message: fmt.Sprintf("追加语言资源失败: %v", err)}, nil
	}
	log.Printf("[new_lang] app=%s version=%s region=%s lang=%s", req.AppID, req.VersionID, req.Region, req.Lang)
	return &OperationOutput{
		Success: true,
		Message: fmt.Sprintf("已为版本 %s 区域 %s 新增语言 %s 资源", req.VersionID, req.Region, req.Lang),
		Data:    lr,
	}, nil
}

// NewNewLangTool 创建新增语言资源工具。
func NewNewLangTool() (tool.InvokableTool, error) {
	return utils.InferTool(
		"new_lang",
		"往指定版本的指定区域追加一门语言资源（含应用名称、描述、副标题、横竖图、视频）。执行前应先通过 query_region_lang_support 确认该区域支持目标语言。",
		ExecuteNewLang,
	)
}
