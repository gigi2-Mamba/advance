package agenttest

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/schema"

	"rag-agent/internal/agent/domain"
	"rag-agent/internal/agent/model"
	"rag-agent/internal/agent/tools"
	"rag-agent/internal/config"
	"rag-agent/internal/infra/mcp"
	"rag-agent/internal/session"
)

// sandboxMockData 把内部 mock_data 复制到独立沙箱目录并返回该目录。
// 长任务评测的写操作（new_region/new_lang）落在沙箱上，避免污染原始数据集。
func sandboxMockData(t *testing.T) string {
	t.Helper()
	src := "../../internal/agent/mock_data"
	dst := t.TempDir()
	for _, name := range []string{"app_profile.jsonl", "intl_version.jsonl", "region_version.jsonl", "valid_region.jsonl"} {
		b, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			t.Fatalf("read mock data %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dst, name), b, 0o644); err != nil {
			t.Fatalf("write sandbox %s: %v", name, err)
		}
	}
	return dst
}

// TestLongTaskPublishFrance 端到端驱动"应用资源管理助手"执行 T1 长任务：
// SuperChat 2.5.0 发布到法国 + 补法语资源。
//
// 数据基线（来自 mock_data）：
//   - SuperChat = app_id 10000001，2.5.0 = version_id 20000001（approved/ready）
//   - 法国 = FR，supported_languages 含 fr/en
//
// 多轮脚本推进：首轮带齐 app_id/version_id，后续轮次补齐 release_strategy 并逐次确认写操作。
func TestLongTaskPublishFrance(t *testing.T) {
	ctx := context.Background()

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

	// 写操作落到沙箱副本，原始 mock_data 不被污染。
	sandbox := sandboxMockData(t)
	os.Setenv("MOCK_DATA_DIR", sandbox)
	t.Logf("sandbox mock data: %s", sandbox)

	agent, err := domain.NewAppAssistantAgent(ctx)
	if err != nil {
		t.Fatalf("create app assistant agent failed: %v", err)
	}

	rdb := connectRedis(t)
	if rdb != nil {
		defer rdb.Close()
	}

	sessMgr := session.NewSessionManager(5, rdb, 30*time.Minute)
	sessionID := session.NewUUID()
	sessMgr.NewSession(sessionID)

	runner := adk.NewRunner(ctx, adk.RunnerConfig{Agent: agent})

	// 首轮把用户原话 + 从 mock 数据查到的 app_id/version_id 一起喂入；
	// 后续轮次按"澄清缺失参数 -> 逐次确认写操作"的脚本推进。
	rounds := []string{
		`帮我把 SuperChat 的 2.5.0 版本发布到法国，顺便把法语资源补上，描述写"法国用户的快速安全消息应用"。app_id=10000001，version_id=20000001`,
		"发布策略用 full_release，法语版应用名保持 SuperChat",
		"确认，执行吧",
		"确认，执行吧",
		"确认，执行吧",
		"确认，执行吧",
	}

	for i, query := range rounds {
		userMsg := schema.UserMessage(query)

		wm := sessMgr.WorkingMemory(sessionID)
		sysMsg := buildSystemPrompt(wm)
		history := sessMgr.RecentMessages(sessionID)
		input := append(history, userMsg)
		if sysMsg != nil {
			input = append([]*schema.Message{sysMsg}, input...)
		}

		t.Logf("\n===== ROUND %d =====\n[user] %s", i+1, query)
		iter := runner.Run(ctx, input)
		reply := collectAssistantReply(t, iter)
		if reply == "" {
			t.Logf("[round %d] assistant reply is empty", i+1)
		}
		t.Logf("[assistant]\n%s\n===== END ROUND %d =====\n", reply, i+1)

		sessMgr.AppendRound(sessionID, session.Round{
			UserMessage:      userMsg,
			AssistantMessage: schema.AssistantMessage(reply, nil),
		})
	}
}

// TestWritePipelineFrance 不依赖 LLM，直接调用工具层验证写链路：
// new_region(FR) 成功建区域配置后，new_lang(fr) 能把法语资源挂入，
// 且沙箱 region_version.jsonl 落库可查。用于确认 app_profile.jsonl 修复后写操作真正可用。
func TestWritePipelineFrance(t *testing.T) {
	ctx := context.Background()
	sandbox := sandboxMockData(t)
	os.Setenv("MOCK_DATA_DIR", sandbox)
	t.Logf("sandbox mock data: %s", sandbox)

	// 步骤 1：新增 FR 区域分发配置（对应 agent 的 new_region 写操作）。
	regionOut, err := tools.ExecuteNewRegion(ctx, &tools.NewRegionInput{
		AppID:           "10000001",
		VersionID:       "20000001",
		Region:          "FR",
		ReleaseStrategy: "full_release",
	})
	if err != nil {
		t.Fatalf("ExecuteNewRegion failed: %v", err)
	}
	if !regionOut.Success {
		t.Fatalf("new_region failed: %s", regionOut.Message)
	}
	t.Logf("new_region: %s", regionOut.Message)

	// 步骤 2：追加 fr 语言资源（对应 agent 的 new_lang 写操作）。
	langOut, err := tools.ExecuteNewLang(ctx, &tools.NewLangInput{
		AppID:       "10000001",
		VersionID:   "20000001",
		Region:      "FR",
		Lang:        "fr",
		AppName:     "SuperChat",
		Description: "法国用户的快速安全消息应用",
	})
	if err != nil {
		t.Fatalf("ExecuteNewLang failed: %v", err)
	}
	if !langOut.Success {
		t.Fatalf("new_lang failed: %s", langOut.Message)
	}
	t.Logf("new_lang: %s", langOut.Message)

	// 步骤 3：从沙箱重新加载，断言 FR 记录存在且包含 fr 资源。
	store := model.NewMockDataStore(sandbox)
	rv, err := store.FindRegionVersion("20000001", "FR")
	if err != nil {
		t.Fatalf("load region_version failed: %v", err)
	}
	if rv == nil {
		t.Fatal("FR region config not found after write")
	}
	found := false
	for _, lr := range rv.LangResources {
		if lr.Lang == "fr" && lr.Description == "法国用户的快速安全消息应用" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("fr lang resource not found in FR region config: %+v", rv.LangResources)
	}
	t.Logf("验证通过：FR 区域配置(%s, %s) + fr 语言资源已落库", rv.RegionVersionID, rv.ReleaseStrategy)
}
