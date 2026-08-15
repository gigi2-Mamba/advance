package session

import "time"

// ResourceWorkingMemory
// 应用资源管理 Agent 工作记忆
type ResourceWorkingMemory struct {

	// 当前任务上下文
	Task TaskContext `json:"task"`

	// 用户输入理解结果
	// 包含 intent + slot filling
	Input InputContext `json:"input"`

	// 应用资源业务状态
	Resource ResourceState `json:"resource"`

	// 更新时间
	UpdatedAt time.Time `json:"updated_at"`
}

// =============================
// Task Context
// =============================

// TaskContext 描述 Agent 当前正在推进的目标
type TaskContext struct {

	// 用户最终目标
	// 例如：
	// "给App10001的1.2.0版本新增日语资源"
	Goal string `json:"goal"`

	// 当前任务状态
	Status TaskStatus `json:"status"`

	// 动态执行计划
	// agent 按提示词中的"执行计划协议"自行拆解的步骤序列，不预设固定流程。
	Plan []PlanStep `json:"plan"`

	// 当前执行到的步骤下标（从0开始）
	CurrentIdx int `json:"current_idx"`
}

// PlanStep plan 中的单个执行步骤。
// Action 用"动作动词+宾语"描述，不限于任何预设动作名，由 agent 按任务自行拆解。
type PlanStep struct {

	// 步骤序号，从1开始
	ID int `json:"id"`

	// 动作描述，如 "查询JP支持的语言"、"为版本20001配置JP区域分发"
	Action string `json:"action"`

	// 该步目的说明
	Desc string `json:"desc"`

	// 步骤状态
	Status StepStatus `json:"status"`

	// 执行结果或失败原因
	Result string `json:"result,omitempty"`
}

// =============================
// Input Context
// =============================

// InputContext
// 对应 Prompt 中的 intent + slots
type InputContext struct {

	// 用户意图
	Intent IntentType `json:"intent"` // 聚合了意图类型

	// 意图置信度
	Confidence float64 `json:"confidence"` // 统一的结果槽

	// 参数抽取结果
	Slots ResourceSlots `json:"slots"`
}

// =============================
// Slot Filling
// =============================

// ResourceSlots
// 当前资源管理 Agent 支持的业务参数
type ResourceSlots struct {

	// 应用ID
	AppID string `json:"app_id"`

	// 应用版本ID
	VersionID string `json:"version_id"`

	// 新增语言
	// 例如:
	// ja
	Language string `json:"language"`

	// 新增区域
	// 例如:
	// JP
	Region string `json:"region"`
}

// =============================
// Resource State
// =============================

// ResourceState
// 当前业务资源状态
type ResourceState struct {

	// 当前语言资源状态
	LanguageResource *LanguageResource `json:"language_resource,omitempty"`

	// 当前区域配置状态
	RegionConfig *RegionConfig `json:"region_config,omitempty"`
}

// LanguageResource
// new_lang流程状态，各字段通过是否为空判断就绪状态。
type LanguageResource struct {

	// 当前语言
	// ja/en/ko
	Language string `json:"language"`

	// 应用名称（空表示未准备）
	AppName string `json:"app_name"`

	// 应用描述（空表示未准备）
	Description string `json:"description"`

	// 副标题（空表示未准备）
	Subtitle string `json:"subtitle"`

	// 横图URL（空表示未准备）
	LandscapePic string `json:"landscape_pic"`

	// 竖图URL（空表示未准备）
	PortraitPic string `json:"portrait_pic"`

	// 视频URL列表（空表示未准备）
	Videos []string `json:"videos"`

	// 当前资源状态
	Status ResourceStatus `json:"status"`
}

type RegionConfig struct {

	// 国家区域
	// JP/USA/CN
	Region string `json:"region"`

	Status ResourceStatus `json:"status"`
}
