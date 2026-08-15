package model

import (
	"strings"
	"time"
)

// NullableTime 兼容空字符串的 time.Time 包装类型。
//
// 引入原因：mock_data 中 submitted_at、approved_at、distributed_at 等时间字段
// 在记录尚未进入对应状态（如审核中、未分发）时写作空字符串，
// 直接用 time.Time 会在反序列化时报错。
// 这里统一包装：空字符串解析为零值，非空字符串按 RFC3339 解析。
// 所有时间字段统一使用本类型，避免 string 与 time.Time 混用导致类型不一致。
type NullableTime struct {
	time.Time
}

// UnmarshalJSON 兼容空字符串与合法 RFC3339 时间。
// 空字符串或 null 解析为零值，不视为错误。
func (t *NullableTime) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		return nil
	}
	return t.Time.UnmarshalJSON(b)
}

// MarshalJSON 输出 RFC3339 格式；零值输出空字符串，保持与 mock_data 原始格式一致。
func (t NullableTime) MarshalJSON() ([]byte, error) {
	if t.Time.IsZero() {
		return []byte(`""`), nil
	}
	return t.Time.MarshalJSON()
}

// IsZero 透传 time.Time.IsZero，便于调用方判空。
func (t NullableTime) IsZero() bool {
	return t.Time.IsZero()
}
