package config

// Config 是应用全局配置的根结构体。
// 子配置按外部依赖和运行域分组。
type Config struct {
	Server ServerConfig `yaml:"server"`
	Log    LogConfig    `yaml:"log"`
	LLM    LLMConfig    `yaml:"llm"`
	MCP    MCPConfig    `yaml:"mcp"`
	MySQL  MySQLConfig  `yaml:"mysql"`
	Redis  RedisConfig  `yaml:"redis"`
}

// ServerConfig 承载 HTTP 服务相关配置。
type ServerConfig struct {
	Host string `yaml:"host"` // 监听地址，容器内通常用 0.0.0.0
	Port int    `yaml:"port"` // 监听端口
}

// LogConfig 承载应用日志相关配置。
type LogConfig struct {
	Dir        string `yaml:"dir"`        // 日志目录，本地默认 ./logs，容器内可配置为 /app/logs
	MaxSize    int    `yaml:"maxSize"`    // 单个日志文件最大大小（MB）
	MaxBackups int    `yaml:"maxBackups"` // 最多保留的历史日志文件份数
	MaxAge     int    `yaml:"maxAge"`     // 历史日志文件最长保留天数
	Compress   bool   `yaml:"compress"`   // 是否 gzip 压缩历史日志文件
	Debug      bool   `yaml:"debug"`      // 是否开启 Debug 级别输出
}

// LLMConfig 承载大模型多 provider 配置。
// 起步阶段用列表承载，按 name 索引；后续接入配置中心或多租户时再演进。
type LLMConfig struct {
	Default   string           `yaml:"default"`   // 默认 provider 名，对应 Providers 中某项的 name
	Providers []ProviderConfig `yaml:"providers"` // 多 provider 列表，支持 deepseek/openai/doubao/gemini 等
}

// ProviderConfig 描述单个大模型 provider 的连接信息。
// APIKey 直接放 yaml，便于多 provider 各自独立配置；
// 生产环境通过 ConfigMap 挂载覆盖对应环境的 yaml 文件，避免明文密钥进 git。
type ProviderConfig struct {
	Name    string `yaml:"name"`    // provider 别名，同时用于协议归一：deepseek/openai/doubao/gemini
	Model   string `yaml:"model"`   // 具体模型名，如 deepseek-chat / gpt-4o-mini
	APIKey  string `yaml:"apiKey"`  // 上游 API 密钥
	BaseURL string `yaml:"baseURL"` // 上游 API 地址，空串走 SDK 默认地址
}

// MCPConfig 承载远端 MCP server 的消费方配置。
// 支持多个 MCP server，通过 name 字段区分。
type MCPConfig struct {
	Servers []MCPServerConfig `yaml:"servers"`
}

// MCPServerConfig 描述单个 MCP server 的连接信息。
// 一个 MCPServerConfig 对应一个远端 MCP server 进程，tool 层通过 name 获取对应的 session。
type MCPServerConfig struct {
	// 都是依赖配置文件？
	Name           string `yaml:"name"`           // server 标识名，如 "rag" / "platform"
	Endpoint       string `yaml:"endpoint"`       // MCP endpoint，如 http://127.0.0.1:8898/mcp
	Token          string `yaml:"token"`          // MCP server 鉴权 token；用户透传时可留空，由 authRoundTripper 从请求上下文注入
	TimeoutSeconds int    `yaml:"timeoutSeconds"` // 单次 MCP 请求超时时间，默认 10 秒
}

// GlobalConfig 是全局配置实例，main 启动早期由 Load 初始化。
// 起步阶段不加锁；接入运行时热更新后，再用 sync.RWMutex 保护读写。
var GlobalConfig *Config

// MySQLConfig 承载 MySQL 连接池配置。
type MySQLConfig struct {
	DSN            string `yaml:"dsn"`            // 连接串，如 user:pass@tcp(127.0.0.1:3306)/dbname?charset=utf8mb4&parseTime=True
	MaxOpenConns   int    `yaml:"maxOpenConns"`   // 最大打开连接数
	MaxIdleConns   int    `yaml:"maxIdleConns"`   // 最大空闲连接数
	ConnMaxSeconds int    `yaml:"connMaxSeconds"` // 连接最大存活秒数
}

// RedisConfig 承载 Redis 连接配置。
type RedisConfig struct {
	Addr         string `yaml:"addr"`         // 连接地址，如 127.0.0.1:6379
	Username     string `yaml:"username"`     // ACL 用户名；留空则用 default 用户（仅密码认证）
	Password     string `yaml:"password"`     // 密码
	DB           int    `yaml:"db"`           // 数据库编号
	PoolSize     int    `yaml:"poolSize"`     // 连接池大小
	DialSeconds  int    `yaml:"dialSeconds"`  // 连接超时秒数
	ReadSeconds  int    `yaml:"readSeconds"`  // 读超时秒数
	WriteSeconds int    `yaml:"writeSeconds"` // 写超时秒数
}
