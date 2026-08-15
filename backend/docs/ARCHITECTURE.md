# RAG 上游 Agent 平台 - 后端方案（采纳版）

> 本文档记录经过 brainstorming 后已经确认采纳的方案，作为后续 plan / 编码的基线。
> 任何重大方向调整必须先回到本文档更新，再进入实现。

---

## 1. 目标与定位

- 在已建成的 **RAG 中台 + MCP Server** 之上，构建"上游 Agent 平台"，承接两类用户：
  - **外部开发者**（OPPO 软件商店开发者生态）：把当前散落的 FAQ / 政策 / 工单 / 审核咨询统一收口到一个能"先答 → 再分发"的智能客服。
  - **内部员工**（产品、审核、运营、安全、商务）：解决"想看某个 App 的关键信息得拉群 @ 多个部门"的跨部门沟通成本问题。
- **价值主张**
  - 通性问题：直接回答 / 给指引，降低人工坐席与群里互相 @ 的次数。
  - 专业问题：分发到具备工具调用与 RAG 能力的专家子 Agent，回答附带可追溯引用。
  - 平台化：Host + 子 Agent + 工具，注册即接入，避免业务方各自造轮子。

## 2. 范围与非目标

### 本期范围
- 单 Hertz HTTP 服务起步，先把"通性 + 专业"两条链路打通。
- 优先做：FAQ 客服（通性）、应用信息查询（专业、内部场景）。
- 复用既有 RAG MCP 的 `retrieve_knowledge` 作为通用知识工具。

### 非目标（明确不做）
- 不做写操作（不直接驳回审核 / 不直接改包体 / 不直接发工单）。Agent 只读 + 给建议。
- 不引入 `wire` 等自动 DI 框架。依赖通过手写构造函数显式装配。
- 本期不做跨会话长期画像；先把短期 + 中期记忆做扎实。
- 不做前端，前端复用既有平台壳。

## 3. 方案选型回顾

经过 brainstorming，候选方案与采纳结论：

| 路线 | 描述 | 结论 |
|---|---|---|
| A1：开发者侧统一客服 Host + 专家子 Agent | 外部减负 | **采纳** |
| A2：内部"应用全景" Agent | 解决跨部门沟通成本 | **采纳** |
| A3：开发者 ↔ 审核员双向协同 | 案件级双侧打通 | 二期延伸 |

**采纳方案：A1 + A2 双线并进**，复用同一 Host 内核（同一套 Agent / Tool / Memory 抽象，靠身份 + toolset 切换语义）。

理由：
1. Host Agent 的代码骨架在两个场景下完全复用，只是注册的 toolset 不同。
2. "跨部门沟通成本"在内部更易拿到对比数据，短期见效。
3. 避免一上来强依赖审核系统 API，外部审核子 Agent 作为后续接入项。
4. 平台化叙事自然成立，而不是为了平台而平台。

## 4. Agent 谱系（参考面试吧）

复用面试吧（Eino + adk + compose）沉淀的四层 Agent 原子能力：

| 层 | 名称 | 用途 | 本期是否使用 |
|---|---|---|---|
| L0 | ChatModelAgent | 纯 LLM + instruction | 仅作内部组件，不单独对外 |
| L1 | RAG-Tool Agent | L0 + `retrieve_knowledge` 等工具 | ✅ FAQ Agent / 应用信息子工具调用 |
| L2 | Graph 工作流 Agent | 显式状态机，多步骤 + 分支 + 循环 | ✅ 应用全景 Agent（多源融合 + 证据门禁） |
| L3 | Multiagent / Host-Agent | Agent-as-Tool，由 Host 动态路由到专家 | ✅ 顶层 Host |

本期组合：**1 个 L3 Host + N 个 L1/L2 专家子 Agent**。

## 5. 第一阶段地基（最小可用路径）

按"先单 Agent 跑通 → 再加 Host 分发 → 再加专家子 Agent"的节奏：

### M1：单 Agent 直答（最小闭环）
- 一个 L1 FAQ Agent：HTTP 入口 → LLM + `retrieve_knowledge` → SSE 流式回响应。
- 目的：把 Hertz + Eino + MCP 调用 + 流式 + 落库 + 可观测全链路打通。

### M2：引入 Host 分发
- 顶层 L3 Host Agent：意图识别 + Agent-as-Tool 路由。
- 此时除 FAQ Agent 外，再上一个最简版"应用信息" Agent（先只接 1 ~ 2 个内部 Tool）。

### M3：完善专业链路
- 应用全景 Agent 升级为 L2 Graph 工作流：实体解析 → 并行多 Tool → 差异分析 → 证据门禁 → 引用回写。
- 引入中期记忆（会话内意图历史 / 工具调用质量历史）用于回退或升级人工。

### M4：HITL + 注册中心
- 人工接管协议；Agent / Tool 元数据注册中心；按身份切换 toolset。

> **不在第一阶段做**：长期画像、复杂多 Agent 协作、跨会话推理、写操作。

## 6. 代码分层与目录规划

**强制原则**：业务逻辑必须独立于 Hertz，handler 只做协议转换；后续可零成本切换为 Kitex RPC 入口。

```
advance/backend/
├── main.go                     # 进程入口：读取配置 → 手动装配 → 启动 Hertz
├── conf/                       # 配置文件
├── biz/                        # ↙ Hertz 协议层（hz 生成 + 薄 handler）
│   ├── router/                 # hz 生成的路由
│   ├── handler/                # 仅做：协议解析、调 internal/app、写响应/SSE
│   └── model/                  # 请求/响应 DTO（仅协议层使用）
├── internal/                   # ↙ 业务核心，handler 不可越过此线访问下层
│   ├── app/                    # 应用服务（用例编排）
│   │   ├── chat/               # 聊天用例：组装 Host Agent、流式输出、落库
│   │   └── admin/              # 管理用例：Agent/Tool 注册查询
│   ├── agent/                  # Agent 领域
│   │   ├── host/               # L3 Host：意图路由 + Agent-as-Tool 装配
│   │   ├── experts/            # 专家子 Agent
│   │   │   ├── faq/            # L1 FAQ
│   │   │   └── appinfo/        # L1/L2 应用全景（先 L1，M3 升 L2）
│   │   ├── contract/           # Agent 接口定义（Run / Stream / Metadata）
│   │   └── registry/           # Agent 注册中心（内存表起步，后接 MySQL）
│   ├── tool/                   # 工具领域（外部系统/MCP 的封装）
│   │   ├── contract/           # Tool 接口定义
│   │   ├── ragmcp/             # 调 RAG MCP 的 retrieve_knowledge
│   │   ├── packageinfo/        # 包体服务 Tool（先 mock）
│   │   ├── localeinfo/         # 多语言/多区域 Tool（先 mock）
│   │   └── registry/           # Tool 注册中心
│   ├── memory/                 # 记忆模块
│   │   ├── shortterm/          # 滑动窗口
│   │   ├── midterm/            # 会话内质量/意图历史
│   │   └── store/              # Redis / MySQL 存储适配
│   ├── llm/                    # 模型客户端封装（GLM / 豆包）+ Failover
│   ├── graph/                  # Eino compose 节点 / 公共节点工具
│   ├── observability/          # Trace、Metrics、节点级埋点
│   ├── auth/                   # 身份识别 + RBAC（外部 vs 内部 toolset）
│   └── persistence/            # 会话/审计落库
├── pkg/                        # 通用基础库（无业务语义，可被 internal 任意层引用）
│   ├── sse/                    # SSE 写入封装
│   ├── errs/                   # 错误码
│   └── log/                    # 日志
└── docs/
    └── ARCHITECTURE.md         # 本文件
```

### 依赖方向（编译期保证）
```
biz/handler  →  internal/app  →  internal/agent
                              →  internal/tool
                              →  internal/memory
                              →  internal/llm
                              →  internal/persistence
所有 internal/* 可依赖 pkg/*
```
- `internal/agent` 不可依赖 `biz/*`、`internal/app/*`。
- `internal/tool` 不可依赖 `internal/agent/*`。
- `pkg/*` 不可依赖 `internal/*`。

## 7. 装配策略（不引入 wire）

显式手写装配，集中在 `main.go` 与 `internal/app/*/factory.go`，原则如下：

1. **构造函数纯净**：所有组件提供 `NewXxx(deps...) *Xxx`，不读全局变量、不做 init 副作用。
2. **接口在使用方定义**：例如 `internal/app/chat` 依赖 `agent.HostAgent` 接口，由 `internal/agent/host` 实现。
3. **单一装配点**：`main.go` 调一个 `bootstrap.Build(cfg) (*App, error)` 函数，所有依赖一次性显式串起来。`bootstrap` 仅做"new 起来"，不含业务逻辑。
4. **替换性**：每个外部依赖（LLM、MCP、Redis、MySQL、Prometheus）都有 contract 接口，便于本地用 fake 替换、便于将来 Tool 改为 RPC 客户端。

> 不使用 wire 的取舍：放弃自动生成，换取显式可读 + 改动可控 + 无生成代码包袱。代价是手写装配代码量稍多，但本期模块数可控，收益更高。

## 8. 面向未来 RPC 迁移的设计点

为后续把 Hertz HTTP 换成 Kitex RPC（或与其他后端 RPC 互通）预留：

- 所有业务入口在 `internal/app/*`，参数为纯 Go 结构体（非 `*app.RequestContext`）。
- handler 与 RPC handler 都只做"协议 ↔ app 入参出参"的转换，业务逻辑不在协议层。
- Tool 接口设计成可同步可异步、可本地可远程：`Invoke(ctx, ToolInput) (ToolOutput, error)`，远端实现只是换一个实现类。
- 流式输出抽象成 `Stream[T any]`（channel + close 语义），不绑定 SSE；SSE 仅是 `pkg/sse` 中的一种 sink。

## 9. 记忆模块要点（对齐面试吧三层）

| 层 | 数据 | 存储 | 用途 |
|---|---|---|---|
| 短期 | 最近 N 条 user/assistant | Redis（按 session_id） | 拼 prompt，保持对话连贯 |
| 中期 | 会话内意图历史 / 工具调用成功率 / 证据门禁是否触发 | Redis | 决策：是否升级人工、是否切换 Agent |
| 持久化 | 完整对话 + Agent/Tool 调用轨迹 + 引用 | MySQL | 审计 / 复盘 / 离线评测 |

长期画像本期不做。

## 10. 可观测性要点

- 每次会话生成 trace_id，贯穿 handler → app → agent → tool → llm。
- 关键指标（Prometheus）：
  - 入口 QPS / P95 / 错误率
  - 每个 Agent / Tool 的调用次数、耗时、失败率
  - LLM token 用量、Failover 次数
  - RAG 召回数量、缓存命中率、证据门禁拒答率
- 节点级耗时通过 Eino Callbacks 上报。

## 11. 接入与依赖清单（首批）

| 依赖 | 用途 | 本期处理 |
|---|---|---|
| RAG MCP `retrieve_knowledge` | 通用知识检索 | 真接 |
| LLM（GLM / 豆包） | 推理 | 真接，带 Failover |
| Redis | 会话 / 短期 + 中期记忆 / 缓存 | 真接 |
| MySQL | 审计 / 注册中心 | 真接 |
| 包体服务 / 多语言服务 / 审核系统 | 内部专家工具 | 先 mock，逐步替换 |

## 12. 风险与缓解

| 风险 | 缓解 |
|---|---|
| 内部系统接入排期不可控 | 全部走 Tool contract，先 mock；接入与 Agent 解耦 |
| LLM 路由错误导致专家 Agent 误触发 | Host 路由加置信度阈值 + 兜底走 FAQ + 中期记忆累积错误升级人工 |
| 跨身份权限越权 | toolset 在 auth 层装配时确定，Agent 不感知身份，避免泄露 |
| 数据新鲜度滞后 | Tool 调用层显式标注数据时间戳，回答中带"截至 xxx 时间" |
| 不用 wire 导致装配代码冗长 | 集中在 `bootstrap` 包，按子域拆 builder；模块数量受控 |

## 13. 下一步

- [ ] 基于本文档产出更细的 Plan（M1 任务拆分 + 接口签名草稿）。
- [ ] 在 `internal/agent/contract`、`internal/tool/contract` 先落核心 interface（不实现）。
- [ ] 用最小 FAQ Agent 跑通 M1。
