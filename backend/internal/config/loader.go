package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

const (
	// defaultEnv 是 ENV 环境变量未设置时的兜底值，保证本地开发开箱即用。
	defaultEnv = "dev"
	// configPathPattern 是配置文件路径模板，按 ENV 拼接为 conf/config.{env}.yaml。
	// k8s 环境下由 ConfigMap 挂载覆盖对应文件，代码无需感知环境差异。
	configPathPattern = "conf/config.%s.yaml"
)

// Load 按 ENV 环境变量加载对应的 yaml 配置文件。
// ENV 未设置时兜底到 dev。初始化成功后写入 GlobalConfig，重复调用以最后一次为准。
func Load() error {
	env := os.Getenv("ENV")
	if env == "" {
		env = defaultEnv
	}
	path := fmt.Sprintf(configPathPattern, env)
	return LoadFrom(path)
}

// LoadFrom 从指定路径加载配置，便于测试传入自定义路径。
// 加载流程：读取 yaml → 解析结构体 → 发布到 GlobalConfig。
func LoadFrom(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("config: read %s failed: %w", path, err)
	}

	cfg := &Config{}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return fmt.Errorf("config: unmarshal %s failed: %w", path, err)
	}

	GlobalConfig = cfg
	return nil
}
