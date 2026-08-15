package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLoadFrom 验证正常加载流程：多 provider yaml 解析。
func TestLoadFrom(t *testing.T) {
	dir := t.TempDir()
	yamlPath := filepath.Join(dir, "config.dev.yaml")
	yamlContent := []byte(`
server:
  host: "127.0.0.1"
  port: 9090
log:
  dir: "/tmp/rag-agent-logs"
  maxSize: 10
  maxBackups: 7
  maxAge: 14
  compress: true
  debug: true
llm:
  default: "deepseek"
  providers:
    - name: "deepseek"
      model: "deepseek-chat"
      apiKey: "sk-deepseek-key"
      baseURL: "https://api.deepseek.com"
    - name: "openai"
      model: "gpt-4o-mini"
      apiKey: "sk-openai-key"
      baseURL: "https://api.openai.com/v1"
`)
	if err := os.WriteFile(yamlPath, yamlContent, 0644); err != nil {
		t.Fatalf("write temp yaml failed: %v", err)
	}

	if err := LoadFrom(yamlPath); err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}

	if GlobalConfig == nil {
		t.Fatal("GlobalConfig is nil after LoadFrom")
	}
	if GlobalConfig.Server.Host != "127.0.0.1" {
		t.Fatalf("Server.Host = %q, want %q", GlobalConfig.Server.Host, "127.0.0.1")
	}
	if GlobalConfig.Server.Port != 9090 {
		t.Fatalf("Server.Port = %d, want 9090", GlobalConfig.Server.Port)
	}
	if GlobalConfig.Log.Dir != "/tmp/rag-agent-logs" {
		t.Fatalf("Log.Dir = %q, want %q", GlobalConfig.Log.Dir, "/tmp/rag-agent-logs")
	}
	if GlobalConfig.Log.MaxSize != 10 {
		t.Fatalf("Log.MaxSize = %d, want 10", GlobalConfig.Log.MaxSize)
	}
	if GlobalConfig.Log.MaxBackups != 7 {
		t.Fatalf("Log.MaxBackups = %d, want 7", GlobalConfig.Log.MaxBackups)
	}
	if GlobalConfig.Log.MaxAge != 14 {
		t.Fatalf("Log.MaxAge = %d, want 14", GlobalConfig.Log.MaxAge)
	}
	if !GlobalConfig.Log.Compress {
		t.Fatal("Log.Compress = false, want true")
	}
	if !GlobalConfig.Log.Debug {
		t.Fatal("Log.Debug = false, want true")
	}
	if GlobalConfig.LLM.Default != "deepseek" {
		t.Fatalf("LLM.Default = %q, want %q", GlobalConfig.LLM.Default, "deepseek")
	}
	if len(GlobalConfig.LLM.Providers) != 2 {
		t.Fatalf("LLM.Providers count = %d, want 2", len(GlobalConfig.LLM.Providers))
	}

	// 校验第一个 provider
	p0 := GlobalConfig.LLM.Providers[0]
	if p0.Name != "deepseek" || p0.Model != "deepseek-chat" || p0.APIKey != "sk-deepseek-key" {
		t.Fatalf("provider[0] = %+v, want deepseek/deepseek-chat/sk-deepseek-key", p0)
	}

	// 校验第二个 provider
	p1 := GlobalConfig.LLM.Providers[1]
	if p1.Name != "openai" || p1.Model != "gpt-4o-mini" || p1.APIKey != "sk-openai-key" {
		t.Fatalf("provider[1] = %+v, want openai/gpt-4o-mini/sk-openai-key", p1)
	}
}

// TestLoadFrom_FileNotFound 验证文件不存在时返回带上下文的错误。
func TestLoadFrom_FileNotFound(t *testing.T) {
	err := LoadFrom("/nonexistent/path/config.yaml")
	if err == nil {
		t.Fatal("LoadFrom with nonexistent path should return error")
	}
}

// TestLoadFrom_InvalidYAML 验证 yaml 格式错误时的错误传播。
func TestLoadFrom_InvalidYAML(t *testing.T) {
	dir := t.TempDir()
	yamlPath := filepath.Join(dir, "bad.yaml")
	// 故意写一段非法 yaml：tab 缩进 + 未闭合引号
	if err := os.WriteFile(yamlPath, []byte("server:\n\thost: \"unclosed"), 0644); err != nil {
		t.Fatalf("write temp yaml failed: %v", err)
	}

	if err := LoadFrom(yamlPath); err == nil {
		t.Fatal("LoadFrom with invalid yaml should return error")
	}
}

// TestLoadFrom_EmptyProviders 验证无 provider 时不崩溃，结构体零值安全。
func TestLoadFrom_EmptyProviders(t *testing.T) {
	dir := t.TempDir()
	yamlPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(yamlPath, []byte("server:\n  port: 8080\n"), 0644); err != nil {
		t.Fatalf("write temp yaml failed: %v", err)
	}

	if err := LoadFrom(yamlPath); err != nil {
		t.Fatalf("LoadFrom failed: %v", err)
	}
	if GlobalConfig.LLM.Default != "" {
		t.Fatalf("LLM.Default = %q, want empty", GlobalConfig.LLM.Default)
	}
	if len(GlobalConfig.LLM.Providers) != 0 {
		t.Fatalf("LLM.Providers count = %d, want 0", len(GlobalConfig.LLM.Providers))
	}
}

// TestLoad_DefaultEnv 验证 ENV 未设置时兜底到 dev，拼接出正确路径。
func TestLoad_DefaultEnv(t *testing.T) {
	// ENV 未设置时 Load 会尝试读 conf/config.dev.yaml，
	// 测试环境下该路径不存在，应返回文件读取错误（验证路径拼接正确即可）
	t.Setenv("ENV", "")

	err := Load()
	if err == nil {
		t.Fatal("Load with default env should fail on missing conf/config.dev.yaml in test env")
	}
	// 错误信息里应包含按 dev 拼接的路径
	if !strings.Contains(err.Error(), "config.dev.yaml") {
		t.Fatalf("error should mention config.dev.yaml, got: %v", err)
	}
}

// TestLoad_ExplicitEnv 验证 ENV=prod 时拼接出 config.prod.yaml 路径。
func TestLoad_ExplicitEnv(t *testing.T) {
	t.Setenv("ENV", "prod")

	err := Load()
	if err == nil {
		t.Fatal("Load with ENV=prod should fail on missing conf/config.prod.yaml in test env")
	}
	if !strings.Contains(err.Error(), "config.prod.yaml") {
		t.Fatalf("error should mention config.prod.yaml, got: %v", err)
	}
}
