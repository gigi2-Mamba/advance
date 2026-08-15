package model

// ValidRegion 有效区域记录，对应 mock_data/valid_region.jsonl 中的单条记录。
//
// 区域代表国家或非国家的独立行政单位（如 HK 是特别行政区、TW 是地区），
// 是应用分发配置的最小可发布单元。
type ValidRegion struct {
	// RegionCode 区域唯一代码，遵循 ISO 3166-1 alpha-2 标准（如 HK/JP/DE）
	RegionCode string `json:"region_code"`

	// RegionLabel 区域中文名称
	RegionLabel string `json:"region_label"`

	// RegionType 区域类型，区分主权国家与非国家行政单位
	// 取值：country / special_administrative_region / territory
	RegionType string `json:"region_type"`

	// Status 区域发布状态，suspended 表示当前不可发布
	// 取值：active / suspended
	Status string `json:"status"`

	// DefaultLanguage 该区域默认语言代码
	DefaultLanguage string `json:"default_language"`

	// SupportedLanguages 该区域支持发布的语言列表
	SupportedLanguages []RegionLang `json:"supported_languages"`

	UpdatedAt NullableTime `json:"updated_at"`
}

// RegionLang 区域支持的单门语言描述。
type RegionLang struct {
	// Lang 语言代码，如 zh / zh-Hant / ja / en
	Lang string `json:"lang"`

	// Label 语言的本地化展示名称
	Label string `json:"label"`

	// IsPrimary 是否为该区域的主要语言
	// 主要语言是区域默认语言，非主要语言为可选补充语言
	IsPrimary bool `json:"is_primary"`
}

// 区域类型枚举
const (
	RegionTypeCountry                 = "country"
	RegionTypeSpecialAdminRegion      = "special_administrative_region"
	RegionTypeTerritory               = "territory"
)

// 区域状态枚举
const (
	RegionStatusActive    = "active"
	RegionStatusSuspended = "suspended"
)
