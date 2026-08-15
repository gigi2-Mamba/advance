package model

// IntlVersion 版本表记录，对应 mock_data/intl_version.jsonl 中的单条记录。
type IntlVersion struct {
	VersionID       string            `json:"version_id"`
	AppID           string            `json:"app_id"`
	VersionCode     int               `json:"version_code"`
	VersionName     string            `json:"version_name"`
	Lang            string            `json:"lang"`
	VersionStatus   string            `json:"version_status"`
	PackageStatus   string            `json:"package_status"`
	PackageURL      string            `json:"package_url"`
	PackageSize     int64             `json:"package_size"`
	PackageMD5      string            `json:"package_md5"`
	Changelog       map[string]string `json:"changelog"`
	ReviewRequestID string            `json:"review_request_id"`
	// SubmittedAt/ApprovedAt 在版本尚未提交/审核通过时为空字符串，故用 NullableTime 兼容。
	SubmittedAt NullableTime `json:"submitted_at"`
	ApprovedAt  NullableTime `json:"approved_at"`
	CreatedAt   NullableTime `json:"created_at"`
	CreatedBy   string       `json:"created_by"`
}
