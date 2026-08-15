package tools

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"

	"rag-agent/internal/agent/model"
)

// QueryRegionLangInput 查询区域语言支持工具的入参。
type QueryRegionLangInput struct {
	RegionCode string `json:"region_code" jsonschema:"description=区域代码（如 HK/JP/DE/TW/CN），查询该区域支持发布的语言列表"`
}

// QueryRegionLangOutput 查询区域语言支持工具的返回。
type QueryRegionLangOutput struct {
	Success bool           `json:"success"`
	Message string         `json:"message"`
	Data    *RegionLangSum `json:"data,omitempty"`
}

// RegionLangSum 区域语言支持的摘要信息，用于工具返回。
type RegionLangSum struct {
	RegionCode         string             `json:"region_code"`
	RegionLabel        string             `json:"region_label"`
	DefaultLanguage    string             `json:"default_language"`
	SupportedLanguages []model.RegionLang `json:"supported_languages"`
}

// QueryRegionLangSupport 查询单个区域支持发布的语言列表。
func QueryRegionLangSupport(_ context.Context, req *QueryRegionLangInput) (*QueryRegionLangOutput, error) {
	if req == nil || req.RegionCode == "" {
		return &QueryRegionLangOutput{Success: false, Message: "region_code 不能为空"}, nil
	}

	store := model.NewDefaultMockDataStore()
	region, err := store.FindValidRegion(req.RegionCode)
	if err != nil {
		return &QueryRegionLangOutput{Success: false, Message: fmt.Sprintf("查询失败: %v", err)}, nil
	}
	if region == nil {
		return &QueryRegionLangOutput{
			Success: false,
			Message: fmt.Sprintf("区域 %s 不在有效区域列表中", req.RegionCode),
		}, nil
	}

	return &QueryRegionLangOutput{
		Success: true,
		Message: fmt.Sprintf("区域 %s（%s）支持 %d 种语言", req.RegionCode, region.RegionLabel, len(region.SupportedLanguages)),
		Data: &RegionLangSum{
			RegionCode:         region.RegionCode,
			RegionLabel:        region.RegionLabel,
			DefaultLanguage:    region.DefaultLanguage,
			SupportedLanguages: region.SupportedLanguages,
		},
	}, nil
}

// NewQueryRegionLangTool 创建区域语言支持查询工具。
func NewQueryRegionLangTool() (tool.InvokableTool, error) {
	return utils.InferTool(
		"query_region_lang_support",
		"查询单个区域支持发布的语言列表。传入 region_code（如 HK/JP/DE），返回该区域支持的所有语言。用于新增语言资源前判断目标区域是否支持该语言。",
		QueryRegionLangSupport,
	)
}
