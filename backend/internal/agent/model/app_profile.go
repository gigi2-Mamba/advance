package model

// AppProfile 应用基础信息，对应 mock_data/app_profile.jsonl 中的单条记录。
type AppProfile struct {
	AppID         string      `json:"app_id"`
	AppName       string      `json:"app_name"`
	DeveloperID   string      `json:"developer_id"`
	DeveloperName string      `json:"developer_name"`
	PackageName   string      `json:"package_name"`
	Platform      string      `json:"platform"`
	AppStatus     string      `json:"app_status"`
	Category      string      `json:"category"`
	IconURL       string      `json:"icon_url"`
	Description   string      `json:"description"`
	CreatedAt     NullableTime `json:"created_at"`
	UpdatedAt     NullableTime `json:"updated_at"`
	Metadata      AppMetadata  `json:"metadata"`
}

// AppMetadata 应用元数据，包含 SDK 版本、权限、隐私政策等配置信息。
type AppMetadata struct {
	MinSDKVersion    int      `json:"min_sdk_version,omitempty"`
	TargetSDKVersion int      `json:"target_sdk_version,omitempty"`
	MinIOSVersion    string   `json:"min_ios_version,omitempty"`
	Permissions      []string `json:"permissions"`
	PrivacyPolicyURL string   `json:"privacy_policy_url"`
}
