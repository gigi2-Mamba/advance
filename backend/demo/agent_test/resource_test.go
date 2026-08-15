package agenttest

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/schema"
	"github.com/redis/go-redis/v9"

	"rag-agent/internal/agent/domain"
	"rag-agent/internal/config"
	"rag-agent/internal/infra/mcp"
	"rag-agent/internal/session"
)

// connectRedis 尝试连接 Redis，失败时返回 nil 降级为纯内存模式。
// 配置文件未设置 addr 时也返回 nil。
func connectRedis(t *testing.T) *redis.Client {
	t.Helper()
	cfg := config.GlobalConfig.Redis
	if cfg.Addr == "" {
		t.Log("redis addr not configured, using in-memory session")
		return nil
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		t.Logf("redis not available (%v), using in-memory session", err)
		return nil
	}
	t.Logf("redis connected: %s", cfg.Addr)
	return rdb
}

// buildSystemPrompt 将 WorkingMemory 序列化为 system prompt 文本。
// WorkingMemory 为空或 Goal 为空时返回 nil，不注入额外上下文。
func buildSystemPrompt(wm *session.ResourceWorkingMemory) *schema.Message {
	if wm == nil || wm.Task.Goal == "" {
		return nil
	}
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
	// 表驱动:字段名与取值成对,新增 slot 字段只需加一行,避免重复判空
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

// TestResourceAgent 演示：组装一个挂载 knowledge_search 工具的 resource agent，
// 并通过 session.SessionManager 维护多会话的短期对话记忆与工作记忆。
//
// 关注点：
//   - session_id 用 session.NewUUID 生成，工作记忆与短期记忆都绑定到该 id。
//   - 短期记忆按滚动窗口保留最近 N 轮对话，作为 agent 历史上下文。
//   - 工作记忆存放会话级中间状态，与短期记忆分开放，避免边界混乱。
func TestResourceAgent(t *testing.T) {
	ctx := context.Background()

	// 加载配置；builder.NewAgent 内部依赖 config.GlobalConfig 构造 chat model。
	// 配置缺失或 apiKey 仍是占位符时跳过，避免无意义的失败。
	if err := config.LoadFrom("../../conf/config.dev.yaml"); err != nil {
		t.Skipf("skip: load config failed: %v", err)
	}
	if reason := skipReasonIfPlaceholder(config.GlobalConfig); reason != "" {
		t.Skipf("skip: %s", reason)
	}

	// 初始化 MCP：knowledge_search 工具运行时依赖 mcp.Get("rag")。
	// 本地未启 ragop 时仅打 warning，不阻断测试--agent 仍可跑，工具调用会失败。
	if err := mcp.InitRegistry(ctx, config.GlobalConfig.MCP.Servers); err != nil {
		t.Logf("warning: mcp init failed: %v", err)
	}
	defer mcp.CloseAll()

	// 直接调用生产 agent 工厂：内部挂载 4 个工具 + 完整 BaseInstruction + MaxIterations=15。
	// 这样测试覆盖的才是真实生产 agent，而非手搓的简化替身。
	agent, err := domain.NewAppAssistantAgent(ctx)
	if err != nil {
		t.Fatalf("create app assistant agent failed: %v", err)
	}

	// 连接 Redis；不可用时降级为纯内存模式。
	rdb := connectRedis(t)
	if rdb != nil {
		defer rdb.Close()
	}

	// 创建会话管理器：保留最近 5 轮对话作为短期记忆。
	sessMgr := session.NewSessionManager(5, rdb, 30*time.Minute)
	// 用 UUID 生成 session_id，工作记忆与短期记忆都绑定到这个 id。
	sessionID := session.NewUUID()
	sessMgr.NewSession(sessionID)

	// 模拟一轮用户提问
	userQuery := "我想了解如何为应用新增一门语言"
	userMsg := schema.UserMessage(userQuery)

	// 加载工作记忆，注入 system prompt 为 agent 提供任务上下文。
	wm := sessMgr.WorkingMemory(sessionID)
	sysMsg := buildSystemPrompt(wm)

	// 把短期记忆中的历史消息拼到本轮输入前，让 agent 拿得到上下文。
	history := sessMgr.RecentMessages(sessionID)
	input := append(history, userMsg)
	if sysMsg != nil {
		input = append([]*schema.Message{sysMsg}, input...)
	}

	// 用 adk.Runner 驱动 agent，非流式输出便于测试断言。
	runner := adk.NewRunner(ctx, adk.RunnerConfig{Agent: agent})
	iter := runner.Run(ctx, input)

	assistantContent := collectAssistantReply(t, iter)
	if assistantContent == "" {
		t.Fatal("assistant reply is empty")
	}
	t.Logf("session=%s user=%q", sessionID, userQuery)
	t.Logf("assistant: %s", assistantContent)

	// 把这轮对话写入短期记忆，下一轮会通过 RecentMessages 带上。
	sessMgr.AppendRound(sessionID, session.Round{
		UserMessage:      userMsg,
		AssistantMessage: schema.AssistantMessage(assistantContent, nil),
	})

	// 打印当前会话状态，便于观察短期记忆边界。
	sess := sessMgr.Get(sessionID)
	t.Logf("session state: rounds=%d", len(sess.RecentRounds))
}

// collectAssistantReply 消费 adk Runner 的事件流，提取最终助手回复内容。
// 只收 Assistant 角色消息；Tool 消息属于中间过程，测试里不打印。
func collectAssistantReply(t *testing.T, iter *adk.AsyncIterator[*adk.AgentEvent]) string {
	t.Helper()
	var content string
	for {
		event, ok := iter.Next()
		if !ok {
			break
		}
		if event.Err != nil {
			t.Fatalf("agent run error: %v", event.Err)
		}
		if event.Output == nil || event.Output.MessageOutput == nil {
			continue
		}
		if event.Output.MessageOutput.Role != schema.Assistant {
			continue
		}
		msg, err := event.Output.MessageOutput.GetMessage()
		if err != nil {
			t.Fatalf("get message failed: %v", err)
		}
		if msg.Content != "" {
			content = msg.Content
		}
	}
	return content
}

// skipReasonIfPlaceholder 在 default provider 的 apiKey 仍是占位符时返回跳过原因。
// 占位符约定与 conf/config.dev.yaml 注释保持一致，避免误用未配置的 provider。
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

// TestInteractiveAgent 演示：命令行交互式 REPL，
// 用户每输入一行就驱动 agent 流式回复一次，不限轮次直到 /exit 或 /quit。
//
// 关注点：
//   - 用 bufio.Scanner 读取 stdin，buffer 放大到 1MB 避免长输入截断。
//   - 启用 EnableStreaming，让助手回复边生成边打印到 stdout。
//   - 每轮结束后把 user+assistant 写入 SessionManager，下一轮通过 RecentMessages 自动带上历史。
//
// isTerminal 通过文件模式位检测 stdin 是否为终端。
// 终端设备文件为 ModeCharDevice，管道为 ModeNamedPipe，IDE 测试运行器两者皆非。
func isTerminal() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func TestInteractiveAgent(t *testing.T) {
	if !isTerminal() {
		t.Skip("skip: stdin is not a terminal, run from a real terminal: go test -run TestInteractiveAgent -v")
	}

	ctx := context.Background()
	// 这些可以聚拢起来的
	if err := config.LoadFrom("../../conf/config.dev.yaml"); err != nil {
		t.Skipf("skip: load config failed: %v", err)
	}
	if reason := skipReasonIfPlaceholder(config.GlobalConfig); reason != "" {
		t.Skipf("skip: %s", reason)
	}

	if err := mcp.InitRegistry(ctx, config.GlobalConfig.MCP.Servers); err != nil {
		t.Logf("warning: mcp init failed: %v", err)
	}
	defer mcp.CloseAll()

	// 连接 Redis；不可用时降级为纯内存模式。
	rdb := connectRedis(t)
	if rdb != nil {
		defer rdb.Close()
	}

	// 直接调用生产 agent 工厂，复用 4 工具 + 完整 Prompt，REPL 中可触发真实意图识别与写操作护栏。
	agent, err := domain.NewAppAssistantAgent(ctx)
	if err != nil {
		t.Fatalf("create app assistant agent failed: %v", err)
	}
	//  一个session manager 只是sessionid -> session，接入 Redis 持久化。
	sessMgr := session.NewSessionManager(5, rdb, 30*time.Minute)
	sessionID := session.NewUUID()
	sessMgr.NewSession(sessionID)

	// EnableStreaming 让 Runner 走 Stream 路径，event 内部携带 MessageStream 而非完整 Message。
	runner := adk.NewRunner(ctx, adk.RunnerConfig{ // 这个agent 抽象够不够通用
		Agent:           agent,
		EnableStreaming: true,
	})

	fmt.Println("=== Interactive Agent REPL ===")
	fmt.Println("Type your message and press Enter. Input /exit or /quit to leave.")
	fmt.Printf("session=%s\n\n", sessionID)
	//  来了经典的repl  用法必定是从缓冲区的包调用扫描器
	scanner := bufio.NewScanner(os.Stdin) //  从标准输入读取
	// 默认 64KB buffer 在长输入时会截断，放大到 1MB 兜底。
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for {
		fmt.Print("you> ")
		if !scanner.Scan() {
			break
		}
		// 上面是接收。
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if line == "/exit" || line == "/quit" {
			fmt.Println("bye.")
			break
		}

		userMsg := schema.UserMessage(line)

		// 注入工作记忆作为 system prompt，提供任务上下文。
		wm := sessMgr.WorkingMemory(sessionID) // 先获取工作记忆
		sysMsg := buildSystemPrompt(wm)

		history := sessMgr.RecentMessages(sessionID)
		input := append(history, userMsg)
		if sysMsg != nil {
			input = append([]*schema.Message{sysMsg}, input...)
		}

		fmt.Print("assistant> ")
		// 把最近历史消息(用户消息，助手消息) 作为输入，驱动 agent 回复。
		iter := runner.Run(ctx, input) //  runner 返回的是一个异步迭代器的事件流
		assistantContent := consumeAgentStream(iter)
		fmt.Println()

		// 即使助手回复为空也写入短期记忆，保持轮次完整，便于后续上下文追溯。
		sessMgr.AppendRound(sessionID, session.Round{
			UserMessage:      userMsg,
			AssistantMessage: schema.AssistantMessage(assistantContent, nil),
		})
	}

	if err := scanner.Err(); err != nil {
		t.Logf("scanner error: %v", err)
	}
}

// consumeAgentStream 消费 adk Runner 的事件流，逐块打印助手回复并返回累积文本。
//
// 设计说明：
//   - 流式 event 内部包一条 MessageStream，需要二重循环：外层取 event，内层 Recv 取 delta。
//   - Tool 角色消息属于工具调用中间过程，REPL 不展示，但仍要 Close 释放流资源。
//   - agent 出错打到 stderr 不中断测试，让用户能继续下一轮输入。
//   - 思考链（ReasoningContent）和工具调用增量（ToolCalls）不在 REPL 展示，避免干扰交互。
func consumeAgentStream(iter *adk.AsyncIterator[*adk.AgentEvent]) string {
	var content strings.Builder // 操作字符串这些东西必须是瞬时召回阿 。
	// string.Builer的好处，就是 依赖每次主动扩容2len+n还是加什么？
	for {
		event, ok := iter.Next() // 从迭代器中不断地读取事件。
		if !ok {
			break
		}
		if event.Err != nil {
			fmt.Fprintf(os.Stderr, "\n[agent error] %v\n", event.Err)
			break
		}
		if event.Output == nil || event.Output.MessageOutput == nil {
			continue
		}
		//  event的output是agent的output,有role type, meesage output和extra output
		mv := event.Output.MessageOutput //  message value?
		// Tool 角色消息属于工具调用结果，REPL 不展示，只释放流资源。
		if mv.Role != schema.Assistant {
			//  不展示也要释放流资源。  不能高兴仍然要对知识的饥渴和操纵
			if mv.IsStreaming && mv.MessageStream != nil {
				mv.MessageStream.Close()
			}
			continue
		}
		if mv.IsStreaming {
			//  既然是streaming 那么就从stream中拉取消息这个很正常
			stream := mv.MessageStream // 是流式消息那么就从流中读取内容
			for {
				chunk, err := stream.Recv() // stream里面收取去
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
		// 非流式 fallback：直接取完整 Message。   为什么？
		if mv.Message != nil && mv.Message.Content != "" {
			fmt.Print(mv.Message.Content)
			content.WriteString(mv.Message.Content)
		}
	}
	return content.String()
}
