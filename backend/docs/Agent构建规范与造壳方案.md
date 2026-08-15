# Agent 构建规范与造壳方案

> 本文档是 [ARCHITECTURE.md](./ARCHITECTURE.md) 第 13 节"落核心 interface"的细化，
> 聚焦 `internal/agent` 与 `internal/tool` 两个领域的构建标准。
> 当前阶段只造壳（contract + registry + spec），不实现具体业务 agent。

***

## 1. 背景与目标

### 1.1 要解决的问题

ARCHITECTURE.md 已规划 `1 个 L3 Host + N 个 L1/L2 专家子 Agent` 的谱系，但 `internal/agent/domain/` 目前只有一段裸 `DevHelperAgentBaseInstruction` 字符串常量，没有构建骨架。如果直接按 mianshiba 的 specialized agent 模式落地，会引入四项技术债：

| 技术债               | mianshiba 现状                        | 违反的规范条款         |
| ----------------- | ----------------------------------- | --------------- |
| 散参数               | `newSpecializedAgent` 有 7 个参数       | 参数超过 6 个必须整合结构体 |
| 薄构造重复             | 6 个 `NewXxxSpecializedAgent` 结构完全相同 | 连续 3 次以上相似逻辑应抽取 |
| instruction 巨型字符串 | 5 段 30+ 行高度相似字符串复制粘贴                | 不允许大段复制粘贴       |
| tool 构建硬编码分支      | `if agentName == AgentNamePHPRAG`   | 互斥分支应优先策略路由     |

### 1.2 本期目标

* 落地 agent / tool 的核心 contract（interface + 参数结构体），不实现业务逻辑。

* 建立表驱动注册机制，新增 agent 只需注册一条 `AgentSpec`，不改构造代码。

* 预留 MCP client adapter 作为 RAG 工具的接入位，补上 `ragop MCP server → agent tool` 的桥接层。

* 对齐 LLM 层已有的 `ModelFactory` / `ModelConfig` 风格，保持代码一致性。

***

## 2. 设计原则（从全局代码规范推导）

| 原则              | 落地方式                                          | 对应规范条款              |
| --------------- | --------------------------------------------- | ------------------- |
| 参数结构体化          | agent 身份描述整合为 `AgentSpec`，工具入参整合为 `ToolInput` | 参数超 6 个整合；有关联字段优先整合 |
| 表驱动注册           | `AgentRegistry` map 取代薄构造函数簇                  | 连续相似逻辑抽取            |
| 策略对象化           | `ToolBuilder` 函数字段取代 if-else 分支               | 互斥分支优先策略路由          |
| instruction 模板化 | 公共段落 + 领域 profile 填充                          | 禁止大段复制粘贴            |
| 单一装配点           | `bootstrap` 集中串依赖，contract 在使用方定义             | 函数职责单一              |
| 注释解释为什么         | 标注设计取舍，不复述代码                                  | 注释规范                |

***

## 3. 核心抽象

### 3.1 AgentSpec —— agent 身份描述结构体

取代 mianshiba 的 7 个散参数。把"agent 是什么"和"agent 怎么跑"分离：

```go
// AgentSpec 描述一个 agent 的静态身份信息，不承载运行时状态。
// 注册时一次性声明，运行期只读。
type AgentSpec struct {
    Name           string        // 枚举标识，如 "dev_helper"、"faq"
    DisplayName    string        // 对外展示名，如 "DevHelperAgent"
    Description    string        // 一句话职责描述，供 Host 路由判断
    BaseInstruction string       // 领域专属指令（不含 RAG 策略、输出格式等公共段）
    MaxIterations  int           // 工具调用最大轮次
    ToolBuilder    ToolBuilder   // 工具构建策略，按身份决定挂哪些 tool
    Level          AgentLevel    // L1 / L2 / L3，决定底层用 ChatModelAgent 还是 Graph
}
```

字段数 7 个，其中 5 个基础类型（Name/DisplayName/Description/BaseInstruction/MaxIterations）+ 1 个函数字段 + 1 个枚举字段，未超 12 基础类型限制。

### 3.2 AgentRegistry —— 表驱动注册

取代 6 个薄构造函数。对齐 LLM 层 `ModelFactory` 的注册表模式：

```go
// AgentRegistry 以 agent 名为 key 的注册表，新增 agent 只需 Register 一条 spec。
// 起步阶段用内存 map，后续接 MySQL 注册中心时换实现即可。
type AgentRegistry struct {
    mu    sync.RWMutex
    specs map[string]AgentSpec
}

func NewAgentRegistry() *AgentRegistry { ... }

func (r *AgentRegistry) Register(spec AgentSpec) error { ... }

func (r *AgentRegistry) Get(name string) (AgentSpec, error) { ... }
```

### 3.3 ToolBuilder —— 工具构建策略

取代 mianshiba `buildSpecializedTools` 里的 `if agentName == AgentNamePHPRAG` 硬编码分支。每个 agent 在 spec 里自带自己的 ToolBuilder：

```go
// ToolBuilder 按 agent 身份和会话上下文构建工具集。
// 返回 eino 的 BaseTool 切片，由 agent 组装时消费。
type ToolBuilder func(ctx ToolBuildContext) ([]componenttool.BaseTool, error)

// ToolBuildContext 承载构建工具时需要的运行期上下文，避免参数膨胀。
type ToolBuildContext struct {
    UserID      uint64
    NeedResume  bool
    AuthContext AuthContext // 身份信息，决定 toolset 权限边界
}
```

### 3.4 InstructionBuilder —— 指令拼装

取代 mianshiba 5 段 30 行重复字符串。公共段（RAG 策略、输出格式）提取为常量，领域段由 profile 填充：

```go
// InstructionBuilder 把 base 指令、RAG 策略指令、输出格式三段拼装成最终 instruction。
// 公共段抽取到常量，领域段从 AgentSpec.BaseInstruction 取，消除复制粘贴。
type InstructionBuilder struct {
    ragPolicy RAGPolicy // auto / force / off
}

func (b *InstructionBuilder) Build(spec AgentSpec) string { ... }
```

### 3.5 MCPToolAdapter —— RAG 工具桥接层

这是 advance 当前缺失的一环：把 ragop 的 MCP server 暴露的 `retrieve_knowledge` tool 适配成 eino 的 `tool.InvokableTool`，让 agent 通过 MCP 协议（而非直连 HTTP）调 RAG。

```go
// MCPToolAdapter 把远端 MCP server 的 tool 适配成本地 eino InvokableTool。
// 补上 ragop MCP server 的消费方，让 agent 走标准 MCP 协议检索。
type MCPToolAdapter struct {
    mcpClient MCPClient   // 连 ragop 的 MCP server（stdio 或 http transport）
    toolName  string      // 如 "retrieve_knowledge"
}

// 实现 eino 的 tool.InvokableTool 接口
func (a *MCPToolAdapter) Info(ctx context.Context) (*schema.ToolInfo, error) { ... }
func (a *MCPToolAdapter) InvokableRun(ctx context.Context, args string, opts ...tool.Option) (string, error) { ... }
```

依赖项：需在 `go.mod` 引入 `github.com/modelcontextprotocol/go-sdk/mcp`（当前未引入）。

***

## 4. 接口签名草稿（contract，不实现）

### 4.1 internal/agent/contract/agent.go

```go
package contract

import (
    "context"
    "github.com/cloudwego/eino/adk"
    "github.com/cloudwego/eino/components/tool"
)

// AgentLevel 标识 agent 在谱系中的层级，决定底层组装方式。
type AgentLevel int

const (
    LevelL1 AgentLevel = iota // ChatModelAgent + 工具
    LevelL2                   // Graph 工作流
    LevelL3                   // Host，Agent-as-Tool 路由
)

// Agent 是所有层级 agent 的统一契约，使用方（internal/app）只依赖此接口。
type Agent interface {
    // Run 同步执行，返回最终结果。
    Run(ctx context.Context, input AgentInput) (AgentOutput, error)
    // Stream 流式执行，通过 channel 逐块返回。
    Stream(ctx context.Context, input AgentInput) (<-chan AgentChunk, error)
    // Metadata 返回 agent 身份信息，供 Host 路由和注册中心查询。
    Metadata() AgentMetadata
}

type AgentInput struct {
    SessionID string
    UserID    uint64
    Query     string
    History   []Message // 短期记忆，由 memory 模块注入
}

type AgentOutput struct {
    Answer     string
    Citations  []Citation // 引用溯源
    ToolTraces []ToolTrace
}
```

### 4.2 internal/agent/registry/registry.go

```go
package registry

import (
    "fmt"
    "sync"
    "interview-agents/internal/agent/contract"
)

// AgentRegistry 以 name 为 key 的 agent spec 注册表。
// 设计取舍：起步用内存 map，后续接 MySQL 时换 RegistryBackend 实现。
type AgentRegistry struct {
    mu    sync.RWMutex
    specs map[string]contract.AgentSpec
}

func NewAgentRegistry() *AgentRegistry { ... }

// Register 注册一条 agent spec，重复 name 直接覆盖（方便测试替换）。
func (r *AgentRegistry) Register(spec contract.AgentSpec) error { ... }

// Get 按 name 查询 spec，未命中返回明确错误，不做隐式 fallback。
func (r *AgentRegistry) Get(name string) (contract.AgentSpec, error) { ... }

// List 返回所有已注册 agent 的 metadata，供 Host 路由决策。
func (r *AgentRegistry) List() []contract.AgentMetadata { ... }
```

### 4.3 internal/tool/contract/tool.go

```go
package contract

import "context"

// Tool 是所有工具的统一契约，对齐 ARCHITECTURE.md 的"可同步可异步、可本地可远程"要求。
// eino 的 InvokableTool 是其中一个实现，远端 RPC tool 是另一个实现。
type Tool interface {
    Invoke(ctx context.Context, input ToolInput) (ToolOutput, error)
    Metadata() ToolMetadata
}

type ToolInput struct {
    Operation string                 // 操作类型，如 "retrieve"、"query_package"
    Params    map[string]interface{} // 操作参数
}

type ToolOutput struct {
    Result  interface{}
    Trace   string // 供审计的调用轨迹
    Success bool
}

type ToolMetadata struct {
    Name        string
    Description string
    Category    string // "rag" / "platform" / "info"
}
```

### 4.4 internal/tool/ragmcp/adapter.go

```go
package ragmcp

import (
    "context"
    "encoding/json"
    "fmt"

    "interview-agents/internal/tool/contract"

    mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
    "github.com/cloudwego/eino/components/tool"
    "github.com/cloudwego/eino/schema"
)

// MCPToolAdapter 把 ragop MCP server 的 retrieve_knowledge tool
// 适配成 advance 内部的 contract.Tool 和 eino 的 InvokableTool。
//
// 为什么需要这层：ragop 只做了 MCP server，没有消费方；
// mianshiba 的 agent 直连 ragsdk HTTP 绕过了 MCP。
// 这层适配器让 advance 的 agent 真正走 MCP 协议消费 ragop 的检索能力。
type MCPToolAdapter struct {
    mcpClient *mcpsdk.Client
    toolName  string // 默认 "retrieve_knowledge"
}

func NewMCPToolAdapter(client *mcpsdk.Client, toolName string) *MCPToolAdapter { ... }

// 实现 eino InvokableTool
func (a *MCPToolAdapter) Info(ctx context.Context) (*schema.ToolInfo, error) { ... }
func (a *MCPToolAdapter) InvokableRun(ctx context.Context, args string, opts ...tool.Option) (string, error) {
    // 1. 解析 args 为 MCP CallToolRequest
    // 2. 通过 mcpClient.CallTool 调远端 ragop server
    // 3. 把 CallToolResult 转成 eino 期望的 string 返回
}
```

***

## 5. 造壳范围（M1 阶段）

本期只落骨架，不实现业务逻辑。具体边界：

| 落地项                                       | 不做项                      |
| ----------------------------------------- | ------------------------ |
| `agent/contract/` 全部 interface + 结构体      | Agent.Run / Stream 的真正实现 |
| `agent/registry/` 内存版注册表                  | MySQL 注册中心               |
| `tool/contract/` Tool interface           | 具体业务 tool 实现             |
| `tool/ragmcp/` adapter 骨架 + MCP client 接线 | 真实检索调用联调（留 M1 后期）        |
| `AgentSpec` 定义 + 注册 1 条 `dev_helper` 壳    | Host 路由、L2 Graph         |
| `InstructionBuilder` 三段拼装骨架               | RAG policy 配置中心对接        |

### 造壳后的目录状态

```
internal/agent/
├── contract/
│   └── agent.go          # Agent / AgentSpec / AgentInput / AgentOutput
├── registry/
│   └── registry.go       # AgentRegistry（内存 map）
├── builder/
│   └── builder.go        # InstructionBuilder + 通用组装函数
└── domain/
    └── consts.go         # 保留现有 DevHelperAgentBaseInstruction，后续迁入 spec

internal/tool/
├── contract/
│   └── tool.go           # Tool / ToolInput / ToolOutput / ToolMetadata
├── ragmcp/
│   └── adapter.go        # MCPToolAdapter 骨架
└── registry/
    └── registry.go       # ToolRegistry（对齐 AgentRegistry）
```

***

## 6. 代码标准检查清单

造壳编码时按此清单逐项检查，对齐全局代码规范：

### 函数

* [ ] 单函数不超过 80 行有效代码

* [ ] 圈复杂度不超过 10

* [ ] 参数不超过 6 个；超限已整合为结构体（AgentSpec / ToolInput / ToolBuildContext）

* [ ] 布尔参数不超过 2 个；模式切换用枚举（AgentLevel / RAGPolicy）

* [ ] 职责单一，校验/转换/装配不混在一个函数里

### 结构体

* [ ] 基础类型字段不超过 12 个

* [ ] 有关联字段已整合子结构体（AgentInput / AgentOutput / ToolInput / ToolOutput）

* [ ] 输入参数、运行时状态、响应展示字段不混放

### 文件

* [ ] 单文件不超过 500 行

* [ ] 一个文件只承载同一类职责（contract / registry / builder 不混放）

### 错误处理

* [ ] 错误带上下文（如 `fmt.Errorf("agent: spec %q not registered: %w", name, err)`）

* [ ] 不吞错；降级处理时记录原因

* [ ] 外部依赖（MCP / LLM）有超时与错误边界

### 注释

* [ ] 注释用中文

* [ ] 解释"为什么这样做"，不复述代码

* [ ] 设计取舍、妥协、保留的例外有注释说明

***

## 7. 与 ARCHITECTURE.md 的衔接

| ARCHITECTURE.md 条目                | 本文档对应                                                   |
| --------------------------------- | ------------------------------------------------------- |
| 第 4 节 Agent 谱系 L0-L3              | `AgentLevel` 枚举 + `AgentSpec.Level` 字段                  |
| 第 6 节目录 `internal/agent/contract` | 第 4.1 节 agent.go contract 草稿                            |
| 第 6 节目录 `internal/tool/ragmcp`    | 第 4.4 节 MCPToolAdapter                                  |
| 第 7 节装配策略"构造函数纯净"                 | AgentRegistry / MCPToolAdapter 均为 `NewXxx(deps...)` 纯构造 |
| 第 7 节"接口在使用方定义"                   | Agent 接口在 `agent/contract`，使用方在 `internal/app`          |
| 第 13 节"落核心 interface"             | 本文档即此任务的产出                                              |

### 不引入的依赖

* **不引入 wire**：手写 bootstrap 装配（ARCHITECTURE.md 第 7 节已定）。

* **不引入 MCP SDK 之外的 agent 框架**：底层用 eino adk / compose，不混用其他 agent 框架。

* **MCP SDK 待引入**：`go.mod` 需加 `github.com/modelcontextprotocol/go-sdk/mcp`，仅 `tool/ragmcp` 包依赖。

***

## 8. 待确认项

1. **MCP transport 选型**：ragop 的 MCP server 支持 stdio 和 http，advance 作为同机/跨机消费方，走哪种？影响 adapter 的 client 初始化方式。
2. **dev\_helper agent 的 ToolBuilder**：当前 instruction 里声明了 `knowledge_search` 和 `execute_platform_operation` 两个工具，M1 造壳时是否都建 adapter，还是只建 RAG 的？
3. **AgentSpec 是否需要 Version 字段**：后续 agent 指令迭代时是否需要版本管理，还是靠 git 即可？

