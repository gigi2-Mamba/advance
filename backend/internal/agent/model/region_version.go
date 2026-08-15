package model

// RegionVersion 区域版本配置，对应 mock_data/region_version.jsonl 中的单条记录。
type RegionVersion struct {
	RegionVersionID string           `json:"region_version_id"`
	AppID           string           `json:"app_id"`
	VersionID       string           `json:"version_id"`
	Region          string           `json:"region"`
	OnlineStatus    string           `json:"online_status"`
	PublishSwitch   bool             `json:"publish_switch"`
	ReleaseStrategy string           `json:"release_strategy"`
	ConfigVersion   string           `json:"config_version"`
	BlockReason     string           `json:"block_reason"`
	Visibility      string           `json:"visibility"`
	LangResources   []LangResource   `json:"lang_resources"`
	Compliance      RegionCompliance `json:"compliance"`
	// DistributedAt 在区域尚未分发时为空字符串，故用 NullableTime 兼容。
	DistributedAt NullableTime `json:"distributed_at"`
	UpdatedAt     NullableTime `json:"updated_at"`
}

// LangResource 一门语言的本地化资源，由 new_lang 产生，
// 挂在 RegionVersion.LangResources 下，包含文案和媒体材料。
type LangResource struct {
	Lang         string   `json:"lang"`          // 语言代码，如 zh / ja / en
	AppName      string   `json:"app_name"`      // 该语言下的应用名称
	Subtitle     string   `json:"subtitle"`      // 副标题
	Description  string   `json:"description"`   // 该语言下的应用描述
	LandscapePic string   `json:"landscape_pic"` // 横图URL
	PortraitPic  string   `json:"portrait_pic"`  // 竖图URL
	Videos       []string `json:"videos"`        // 视频URL列表
}

// RegionCompliance 区域合规信息。
type RegionCompliance struct {
	GDPRCompliant  bool   `json:"gdpr_compliant"`
	COPPACompliant bool   `json:"coppa_compliant"`
	AgeRating      string `json:"age_rating"`
}
