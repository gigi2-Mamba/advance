package session

// =============================
// Task Status
// =============================

// TaskStatus 描述任务生命周期的状态枚举。
// 使用独立字符串类型而非裸 string，避免调用方传入任意字符串导致状态机失配。
type TaskStatus string

const ( // 这个任务状态怎么说尼？
	TaskRunning   TaskStatus = "running"
	TaskWaiting   TaskStatus = "waiting"
	TaskCompleted TaskStatus = "completed"
	TaskFailed    TaskStatus = "failed"
)

// =============================
// Plan Step Status
// =============================

// StepStatus 描述 plan 中单个执行步骤的状态。
type StepStatus string

const (
	// StepPending 未执行
	StepPending StepStatus = "pending"

	// StepRunning 当前执行中
	StepRunning StepStatus = "running"

	// StepDone 已完成
	StepDone StepStatus = "done"

	// StepFailed 执行失败
	StepFailed StepStatus = "failed"

	// StepSkipped 前置步骤失败导致跳过
	StepSkipped StepStatus = "skipped"
)

// =============================
// Intent Type
// =============================

// IntentType 描述用户意图分类枚举，对应 NLU 解析出的 intent 标签。
type IntentType string

const (
	IntentNewLanguage IntentType = "new_lang"

	IntentNewRegion IntentType = "new_region"

	IntentKnowledgeQA IntentType = "knowledge_qa"

	IntentUnknown IntentType = "unknown"
)

// =============================
// Resource Status
// =============================

// ResourceStatus 描述单个业务资源在流程中的就绪状态枚举。
type ResourceStatus string

const (
	ResourceIncomplete ResourceStatus = "incomplete"

	ResourceReady ResourceStatus = "ready"

	ResourceCreated ResourceStatus = "created"

	ResourceFailed ResourceStatus = "failed"
)
