package llm

// ModelConfig 保留最小起点所需字段，仅承载 provider 创建入参。
// 未来接入配置中心、多租户、多场景时再按需扩展，避免在起步阶段过度设计。
type ModelConfig struct {
	Provider string // 上层原始 provider 名称，如 openai / deepseek / doubao / gemini
	APIKey   string // 明文密钥，序列化时需要自行脱敏
	BaseURL  string // 上游 API 地址；空串表示走 SDK 默认地址
	Model    string // 具体模型名，如 gpt-4o-mini / doubao-1.5-pro
}
