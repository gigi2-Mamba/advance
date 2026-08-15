package session

import "github.com/google/uuid"

// NewUUID 生成一个新的 UUID v4 字符串。
// 主要用于生成 session_id 等需要全局唯一性的标识符。
func NewUUID() string {
	return uuid.NewString()
}
