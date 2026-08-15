package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/schema"
	"github.com/redis/go-redis/v9"

	"rag-agent/internal/agent/domain"
	"rag-agent/internal/config"
	"rag-agent/internal/infra/mcp"
	"rag-agent/internal/session"
	"rag-agent/pkg/logx"
)

func main() {
	sessionFlag := flag.String("session", "", "复用已有会话 id；留空则新建")
	flag.Parse()

	ctx := context.Background()

	// 加载配置，尝试多个路径以适应不同工作目录。
	// 失败时尚未初始化 logx，ensureInitialized 会兜底输出到 stderr。
	cfgPath := resolveConfigPath()
	if err := config.LoadFrom(cfgPath); err != nil {
		//  打印fatal 日志并且手动退出，这种只是为了简单适用这种简单的main的启动
		fatal("load config failed: %v", err)
	}
	// 配置就绪后尽早初始化日志系统，后续日志统一走 logx。
	logx.Init(logx.Config{
		LogDir:     config.GlobalConfig.Log.Dir,
		MaxSize:    config.GlobalConfig.Log.MaxSize,
		MaxBackups: config.GlobalConfig.Log.MaxBackups,
		MaxAge:     config.GlobalConfig.Log.MaxAge,
		Compress:   config.GlobalConfig.Log.Compress,
		Debug:      config.GlobalConfig.Log.Debug,
	})
	defer logx.Close()

	if reason := skipReasonIfPlaceholder(config.GlobalConfig); reason != "" {
		fatal("config invalid: %s", reason)
	}

	if err := mcp.InitRegistry(ctx, config.GlobalConfig.MCP.Servers); err != nil {
		logx.Warn("repl", "mcp init failed: %v", err)
	}
	defer mcp.CloseAll()

	rdb := connectRedisStandalone()
	if rdb != nil {
		defer rdb.Close()
	}

	agent, err := domain.NewAppAssistantAgent(ctx)
	if err != nil {
		fatal("create app assistant agent failed: %v", err)
	}
	//  这个初始化的位置可以看看后续是不是要改动
	sessMgr := session.NewSessionManager(5, rdb, 30*time.Minute)

	// session 复用：传入 -session 则加载旧会话（wm+rounds），否则新建。
	var sessionID string
	if *sessionFlag != "" {
		sessionID = *sessionFlag
		logx.Info("repl", "resuming session=%s", sessionID)
	} else {
		sessionID = session.NewUUID()
		logx.Info("repl", "new session=%s", sessionID)
	}
	sess := sessMgr.NewSession(sessionID) // session_id可能是新建的或者传递的
	if sess.WorkingMemory != nil {        //  pending  && sess.WorkingMemory.Task.Goal != ""
		logx.Info("repl", "loaded working memory: goal=%s intent=%s", sess.WorkingMemory.Task.Goal, sess.WorkingMemory.Input.Intent)
	}

	runner := adk.NewRunner(ctx, adk.RunnerConfig{
		Agent:           agent,
		EnableStreaming: true,
	})

	fmt.Println("=== Interactive Agent REPL ===")
	fmt.Println("Type your message and press Enter. Input /exit or /quit to leave.")
	fmt.Printf("session=%s\n\n", sessionID)

	scanner := bufio.NewScanner(os.Stdin) //  得到输入扫描器,也就是输入扫描流
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for {
		fmt.Print("you> ")
		if !scanner.Scan() {
			break
		}
		// strings.TrimSpace 去掉首尾空格
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if line == "/exit" || line == "/quit" {
			fmt.Printf("bye. session_id is: %s\n", sessionID)
			break
		}

		userMsg := schema.UserMessage(line)
		wm := sessMgr.WorkingMemory(sessionID)
		sysMsg := buildSystemPrompt(wm)

		history := sessMgr.RecentMessages(sessionID)
		input := append(history, userMsg)
		if sysMsg != nil {
			input = append([]*schema.Message{sysMsg}, input...)
		}

		fmt.Print("assistant> ")
		iter := runner.Run(ctx, input)
		assistantContent := consumeAgentStream(iter)
		fmt.Println()

		// 解析 agent 回复中的执行计划 JSON 并回写工作记忆，实现 plan 跨轮推进。
		// 组合任务每轮只推进一步，agent 会重新输出完整 plan，这里取其最新状态覆盖旧值。
		if plan, ok := extractPlanPayload(assistantContent); ok {
			_ = sessMgr.MutateWorkingMemory(sessionID, func(wm *session.ResourceWorkingMemory) {
				wm.Task.Goal = plan.Goal
				wm.Task.Plan = plan.Plan
				wm.Task.CurrentIdx = plan.CurrentIdx
			})
		}

		sessMgr.AppendRound(sessionID, session.Round{
			UserMessage:      userMsg,
			AssistantMessage: schema.AssistantMessage(assistantContent, nil),
		})
	}

	if err := scanner.Err(); err != nil {
		logx.Warn("repl", "scanner error: %v", err)
	}
}

// fatal 记录致命错误后退出进程，用于启动阶段不可恢复的失败。
// 依赖 logx 的兜底初始化：即使 logx.Init 未执行也能输出到 stderr。
func fatal(format string, args ...interface{}) {
	logx.Error("repl", format, args...)
	os.Exit(1)
}

// resolveConfigPath 按优先级尝试多个路径，返回第一个存在的配置文件路径。
func resolveConfigPath() string {
	candidates := []string{
		"conf/config.dev.yaml",
		"../../conf/config.dev.yaml",
		"../conf/config.dev.yaml",
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return candidates[0] // 返回首选，让 config.LoadFrom 报明确错误
}

func skipReasonIfPlaceholder(cfg *config.Config) string {
	if cfg == nil {
		return "config not loaded"
	}
	for _, p := range cfg.LLM.Providers {
		if p.Name == cfg.LLM.Default {
			if strings.Contains(p.APIKey, "your-") {
				return "apiKey is placeholder, replace with real key in conf/config.dev.yaml"
			}
			return ""
		}
	}
	return "default provider " + cfg.LLM.Default + " not found in providers list"
}

func connectRedisStandalone() *redis.Client {
	cfg := config.GlobalConfig.Redis
	if cfg.Addr == "" {
		logx.Warn("repl", "redis addr not configured, using in-memory session")
		return nil
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		logx.Warn("repl", "redis not available (%v), using in-memory session", err)
		return nil
	}
	logx.Info("repl", "redis connected: %s", cfg.Addr)
	return rdb
}

// buildSystemPrompt 根据工作记忆状态构建系统提示词。
// 通过 Task.Goal 是否为空判断是否为 agent 首次调用：
//   - 非首次：从工作记忆拼凑任务上下文，作为动态补充注入。
//   - 首次：工作记忆尚未注册，agent 自带的 BaseInstruction 已覆盖引导逻辑，无需额外注入。
//
// wm == nil 仅为空指针防御。
func buildSystemPrompt(wm *session.ResourceWorkingMemory) *schema.Message {
	if wm != nil && wm.Task.Goal != "" {
		// 非首次调用：从工作记忆拼凑任务上下文
		var b strings.Builder
		b.WriteString("【当前任务上下文】\n")
		b.WriteString(fmt.Sprintf("目标: %s\n", wm.Task.Goal))
		if wm.Task.Status != "" {
			b.WriteString(fmt.Sprintf("状态: %s\n", wm.Task.Status))
		}
		if len(wm.Task.Plan) > 0 {
			b.WriteString("当前计划:\n")
			for _, step := range wm.Task.Plan {
				b.WriteString(fmt.Sprintf("  [%d] %s %s\n", step.ID, step.Status, step.Action))
			}
		}
		slots := wm.Input.Slots
		kvs := []struct{ key, val string }{
			{"AppID", slots.AppID},
			{"VersionID", slots.VersionID},
			{"Language", slots.Language},
			{"Region", slots.Region},
		}

		var parts []string
		for _, kv := range kvs {
			if kv.val != "" {
				parts = append(parts, kv.key+"="+kv.val)
			}
		}
		if len(parts) > 0 {
			b.WriteString("已知参数: " + strings.Join(parts, ", ") + "\n")
		}
		return schema.SystemMessage(b.String())
	}
	// 首次调用：工作记忆尚未注册，agent 的 BaseInstruction 已覆盖引导逻辑
	return nil
}

// consumeAgentStream 消费 adk Runner 的事件流，逐块打印助手回复并返回累积文本。
func consumeAgentStream(iter *adk.AsyncIterator[*adk.AgentEvent]) string {
	var content strings.Builder
	for {
		event, ok := iter.Next()
		if !ok {
			break
		}
		if event.Err != nil {
			fmt.Println()
			logx.Error("repl", "agent stream error: %v", event.Err)
			break
		}
		if event.Output == nil || event.Output.MessageOutput == nil {
			continue
		}
		mv := event.Output.MessageOutput
		if mv.Role != schema.Assistant {
			if mv.IsStreaming && mv.MessageStream != nil {
				mv.MessageStream.Close()
			}
			continue
		}
		if mv.IsStreaming {
			stream := mv.MessageStream
			for {
				chunk, err := stream.Recv()
				if err != nil {
					break
				}
				if chunk != nil && chunk.Content != "" {
					fmt.Print(chunk.Content)
					content.WriteString(chunk.Content)
				}
			}
			stream.Close()
			continue
		}
		if mv.Message != nil && mv.Message.Content != "" {
			fmt.Print(mv.Message.Content)
			content.WriteString(mv.Message.Content)
		}
	}
	return content.String()
}

// planPayload 与提示词"执行计划协议"对齐的解析结构。
type planPayload struct {
	Goal       string             `json:"goal"`
	Plan       []session.PlanStep `json:"plan"`
	CurrentIdx int                `json:"current_idx"`
}

// intentMarker 仅用于校验回复开头的第一个 JSON 对象是意图识别 JSON（携带非空 intent 字段）。
type intentMarker struct {
	Intent string `json:"intent"`
}

// extractPlanPayload 从 agent 回复开头按顺序锚定提取执行计划 JSON。
// 协议约定回复开头紧邻输出意图识别 JSON 和执行计划 JSON，因此这里只扫描开头：
// 第一个完整对象必须是意图识别 JSON（校验 intent 字段非空），其后跳过空白即为执行计划 JSON。
// 正文中的花括号不参与解析，从根本上避免把回复正文误判为 JSON。
// 解析失败（如 knowledge_qa 纯答疑不输出 JSON、或 LLM 未严格按协议输出）返回 false，
// 调用方本次不回写即可，下一轮 agent 会依据 system 消息中的"当前计划"继续推进，不会丢上下文。
func extractPlanPayload(content string) (planPayload, bool) {
	// 1. 定位回复开头的意图识别 JSON（第一个完整对象），校验其确实携带 intent 字段
	intentStart := skipJSONWhitespace(content, 0)
	intentEnd := matchJSONObject(content, intentStart)
	if intentEnd < 0 {
		return planPayload{}, false
	}
	var marker intentMarker
	if err := json.Unmarshal([]byte(content[intentStart:intentEnd+1]), &marker); err != nil || marker.Intent == "" {
		return planPayload{}, false
	}
	// 2. 跳过意图 JSON 之后的空白，定位执行计划 JSON（第二个完整对象）
	planStart := skipJSONWhitespace(content, intentEnd+1)
	if planStart >= len(content) || content[planStart] != '{' {
		return planPayload{}, false
	}
	planEnd := matchJSONObject(content, planStart)
	if planEnd < 0 {
		return planPayload{}, false
	}
	// 3. 解析执行计划 JSON
	var p planPayload
	if err := json.Unmarshal([]byte(content[planStart:planEnd+1]), &p); err != nil {
		return planPayload{}, false
	}
	if p.Goal == "" || len(p.Plan) == 0 {
		return planPayload{}, false
	}
	return p, true
}

// skipJSONWhitespace 从 from 位置跳过空白字符，返回第一个非空白字符下标。
func skipJSONWhitespace(s string, from int) int {
	for i := from; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\r', '\n':
			continue
		}
		return i
	}
	return len(s)
}

// matchJSONObject 从 start 位置（'{'）开始做花括号配对，返回配对的 '}' 下标，失败返回 -1。
// 处理字符串内的花括号与转义，避免嵌套对象被截断。
func matchJSONObject(s string, start int) int {
	depth := 0
	inStr := false // 在json字符串之内？
	escaped := false
	for i := start; i < len(s); i++ { // 从花括号开始判断
		c := s[i]
		if inStr {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}
