package llm

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"gopkg.in/yaml.v3"
)

// TestResolveProtocol 覆盖协议归一规则。
// 关注点：主流别名（deepseek/doubao/qwen/grok 等）能落到正确的协议家族；未知 provider 兜底到 openai。
func TestResolveProtocol(t *testing.T) {
	cases := []struct {
		provider string
		want     string
	}{
		{"openai", "openai"},
		{"OpenAI", "openai"},
		{"deepseek", "openai"},
		{"qwen", "openai"},
		{"groq", "openai"},
		{"ollama", "openai"},
		{"", "openai"},
		{"unknown", "openai"},
		{"ark", "ark"},
		{"volcengine", "ark"},
		{"doubao", "ark"},
		{"gemini", "gemini"},
	}
	for _, tc := range cases {
		if got := resolveProtocol(tc.provider); got != tc.want {
			t.Fatalf("resolveProtocol(%q) = %q, want %q", tc.provider, got, tc.want)
		}
	}
}

// TestFactoryCreateModelDispatch 验证工厂按协议派发到已注册的 creator。
// 关注点：注册 openai 协议后，传入 deepseek / qwen 等别名同样命中；未注册协议直接报错。
func TestFactoryCreateModelDispatch(t *testing.T) {
	factory := NewModelFactory()
	factory.RegisterProvider("openai", func(_ context.Context, cfg ModelConfig) (model.ToolCallingChatModel, error) {
		return &stubModel{tag: "openai:" + cfg.Model}, nil
	})

	ctx := context.Background()
	got, err := factory.CreateModel(ctx, ModelConfig{Provider: "deepseek", Model: "v3"})
	if err != nil {
		t.Fatalf("CreateModel(deepseek) returned error: %v", err)
	}
	if stub, _ := got.(*stubModel); stub == nil || stub.tag != "openai:v3" {
		t.Fatalf("CreateModel returned unexpected model: %+v", got)
	}

	if _, err := factory.CreateModel(ctx, ModelConfig{Provider: "gemini"}); err == nil {
		t.Fatal("CreateModel(gemini) returned nil error, want unsupported provider error")
	}
}

// TestWrapModelErrCategorize 覆盖裸错误到语义错误的映射。
func TestWrapModelErrCategorize(t *testing.T) {
	cases := []struct {
		raw  error
		want error
	}{
		{errors.New("insufficient_quota: no credits"), ErrInsufficientTokens},
		{errors.New("HTTP 429 rate_limit_exceeded"), ErrRateLimitExceeded},
		{errors.New("context_length_exceeded: 200k"), ErrContextLengthExceed},
		{errors.New("some other failure"), ErrProviderUnexpected},
	}
	for _, tc := range cases {
		if got := wrapModelErr(tc.raw, "test"); !errors.Is(got, tc.want) {
			t.Fatalf("wrapModelErr(%v) = %v, want errors.Is == %v", tc.raw, got, tc.want)
		}
	}
	if wrapModelErr(nil, "test") != nil {
		t.Fatal("wrapModelErr(nil) should be nil")
	}
}

// stubModel 是最小化的 eino ChatModel 假实现，仅用于工厂派发测试。
type stubModel struct {
	tag string
}

func (s *stubModel) Generate(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
	return schema.AssistantMessage(s.tag, nil), nil
}

func (s *stubModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	reader, writer := schema.Pipe[*schema.Message](1)
	writer.Send(schema.AssistantMessage(s.tag, nil), nil)
	writer.Close()
	return reader, nil
}

func (s *stubModel) WithTools([]*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	clone := *s
	return &clone, nil
}

// TestIntegrationDeepSeekGenerate 接入真实 deepseek API，验证 工厂派发 → provider 创建 → API 调用 完整链路。
//
// 前置条件：conf/config.dev.yaml 中 default provider 的 apiKey 已替换为真实密钥。
// 运行方式：go test -v -run TestIntegrationDeepSeekGenerate ./internal/llm/...
// apiKey 仍为占位符时自动 skip，不影响常规 go test。
func TestIntegrationDeepSeekGenerate(t *testing.T) {
	// 直接读 config.dev.yaml，不 import config 包，避免测试层面的包耦合
	data, err := os.ReadFile("../../conf/config.dev.yaml")
	if err != nil {
		t.Skipf("skip: config.dev.yaml not found: %v", err)
	}

	var raw struct {
		LLM struct {
			Default   string `yaml:"default"`
			Providers []struct {
				Name    string `yaml:"name"`
				Model   string `yaml:"model"`
				APIKey  string `yaml:"apiKey"`
				BaseURL string `yaml:"baseURL"`
			} `yaml:"providers"`
		} `yaml:"llm"`
	}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		t.Fatalf("unmarshal config.dev.yaml failed: %v", err)
	}

	// 找到 default provider 的配置
	var picked *struct {
		Name    string `yaml:"name"`
		Model   string `yaml:"model"`
		APIKey  string `yaml:"apiKey"`
		BaseURL string `yaml:"baseURL"`
	}
	for i := range raw.LLM.Providers {
		if raw.LLM.Providers[i].Name == raw.LLM.Default {
			picked = &raw.LLM.Providers[i]
			break
		}
	}
	if picked == nil {
		t.Skipf("skip: default provider %q not found in config", raw.LLM.Default)
	}

	// apiKey 仍是占位符时跳过，避免无意义的失败
	if strings.Contains(picked.APIKey, "your-") {
		t.Skipf("skip: apiKey is placeholder, replace with real key in conf/config.dev.yaml to run integration test")
	}

	// 通过工厂创建模型，验证 工厂派发 → provider 创建 完整链路
	factory := NewModelFactory()
	factory.RegisterProvider("openai", func(ctx context.Context, cfg ModelConfig) (model.ToolCallingChatModel, error) {
		return createOpenAIModel(ctx, cfg)
	})

	ctx := context.Background()
	chatModel, err := factory.CreateModel(ctx, ModelConfig{
		Provider: picked.Name,
		APIKey:   picked.APIKey,
		BaseURL:  picked.BaseURL,
		Model:    picked.Model,
	})
	if err != nil {
		t.Fatalf("factory.CreateModel failed: %v", err)
	}

	// 发一个最简请求，验证端到端连通
	resp, err := chatModel.Generate(ctx, []*schema.Message{
		schema.UserMessage("只回复两个字：你好"),
	})
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if resp.Content == "" {
		t.Fatal("response content is empty")
	}
	t.Logf("deepseek response: %s", resp.Content)
}
