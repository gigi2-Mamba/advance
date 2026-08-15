package model

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// defaultMockDataDir 默认 mock_data 目录，相对于运行目录（通常为 backend/）。
// 可通过环境变量 MOCK_DATA_DIR 覆盖，便于测试与部署时定位数据目录。
const defaultMockDataDir = "internal/agent/mock_data"

// DefaultMockDataDir 返回 mock_data 目录路径，优先读取环境变量 MOCK_DATA_DIR。
func DefaultMockDataDir() string {
	if d := os.Getenv("MOCK_DATA_DIR"); d != "" {
		return d
	}
	return defaultMockDataDir
}

// MockDataStore 封装 mock_data 目录的读写访问。
//
// 设计说明：
//   - 读操作直接走 loadJSONL，每次调用都从磁盘加载最新数据，
//     避免多 agent 并发写导致内存缓存失效。
//   - 写操作通过文件追加（O_APPEND）实现，适配 JSONL 每行一条记录的格式，
//     无需读改写整个文件。
//   - mu 保护写操作互斥，防止并发追加产生交错行。
type MockDataStore struct {
	dir string
	mu  sync.Mutex
}

// NewMockDataStore 创建一个指向指定数据目录的 MockDataStore。
func NewMockDataStore(dir string) *MockDataStore {
	return &MockDataStore{dir: dir}
}

// NewDefaultMockDataStore 使用 DefaultMockDataDir() 指向的数据目录创建 Store。
func NewDefaultMockDataStore() *MockDataStore {
	return NewMockDataStore(DefaultMockDataDir())
}

// ListApps 加载全部应用基础信息。
func (s *MockDataStore) ListApps() ([]AppProfile, error) {
	return LoadAppProfiles(s.dir)
}

// ListVersions 加载全部版本记录。
func (s *MockDataStore) ListVersions() ([]IntlVersion, error) {
	return LoadIntlVersions(s.dir)
}

// ListRegionVersions 加载全部区域版本配置。
func (s *MockDataStore) ListRegionVersions() ([]RegionVersion, error) {
	return LoadRegionVersions(s.dir)
}

// FindApp 按 app_id 查找应用，未找到返回 (nil, nil)。
func (s *MockDataStore) FindApp(appID string) (*AppProfile, error) {
	apps, err := s.ListApps()
	if err != nil {
		return nil, err
	}
	app, ok := FindAppByID(apps, appID)
	if !ok {
		return nil, nil
	}
	return app, nil
}

// FindVersion 按 version_id 查找版本，未找到返回 (nil, nil)。
func (s *MockDataStore) FindVersion(versionID string) (*IntlVersion, error) {
	vs, err := s.ListVersions()
	if err != nil {
		return nil, err
	}
	v, ok := FindVersionByID(vs, versionID)
	if !ok {
		return nil, nil
	}
	return v, nil
}

// FindRegionVersion 按 version_id + region 查找区域版本，未找到返回 (nil, nil)。
func (s *MockDataStore) FindRegionVersion(versionID, region string) (*RegionVersion, error) {
	rvs, err := s.ListRegionVersions()
	if err != nil {
		return nil, err
	}
	rv, ok := FindRegionVersion(rvs, versionID, region)
	if !ok {
		return nil, nil
	}
	return rv, nil
}

// ListValidRegions 加载全部有效区域记录。
func (s *MockDataStore) ListValidRegions() ([]ValidRegion, error) {
	return LoadValidRegions(s.dir)
}

// FindValidRegion 按 region_code 查找有效区域，未找到返回 (nil, nil)。
func (s *MockDataStore) FindValidRegion(regionCode string) (*ValidRegion, error) {
	regions, err := s.ListValidRegions()
	if err != nil {
		return nil, err
	}
	r, ok := FindValidRegionByCode(regions, regionCode)
	if !ok {
		return nil, nil
	}
	return r, nil
}

// FindRegionsSupportingLang 查找支持指定语言的有效区域列表。
func (s *MockDataStore) FindRegionsSupportingLang(lang string) ([]ValidRegion, error) {
	regions, err := s.ListValidRegions()
	if err != nil {
		return nil, err
	}
	return FindRegionsSupportingLang(regions, lang), nil
}

// AppendVersion 追加一条版本记录。
// 写入前校验 version_id 唯一性，重复时返回错误。
func (s *MockDataStore) AppendVersion(v IntlVersion) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	existing, err := s.FindVersion(v.VersionID)
	if err != nil {
		return fmt.Errorf("校验 version_id 唯一性失败: %w", err)
	}
	if existing != nil {
		return fmt.Errorf("version_id %s 已存在", v.VersionID)
	}
	return appendJSONL(filepath.Join(s.dir, IntlVersionFile), v)
}

// AppendRegionVersion 追加一条区域版本配置。
// 写入前校验 version_id + region 唯一性，重复时返回错误。
func (s *MockDataStore) AppendRegionVersion(rv RegionVersion) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	existing, err := s.FindRegionVersion(rv.VersionID, rv.Region)
	if err != nil {
		return fmt.Errorf("校验区域版本唯一性失败: %w", err)
	}
	if existing != nil {
		return fmt.Errorf("region_version version_id=%s region=%s 已存在", rv.VersionID, rv.Region)
	}
	return appendJSONL(filepath.Join(s.dir, RegionVersionFile), rv)
}

// AppendLangResource 往指定 (version_id, region) 的区域版本配置追加一门语言资源。
//
// 与 AppendRegionVersion 不同，本操作是 read-modify-write：
// lang_resources 是 RegionVersion 的嵌套数组，无法通过文件追加直接修改，
// 必须读全量、修改目标记录、再整体写回。
// 写入前校验同 lang 不重复（对应 instruction 中"同一 version_id 下同一 lang 不能重复录入"约束）。
func (s *MockDataStore) AppendLangResource(versionID, region string, lr LangResource) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	rvs, err := s.ListRegionVersions()
	if err != nil {
		return fmt.Errorf("加载区域版本数据失败: %w", err)
	}

	idx := -1
	for i := range rvs {
		if rvs[i].VersionID == versionID && rvs[i].Region == region {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("region_version version_id=%s region=%s 不存在", versionID, region)
	}

	// 校验 lang 唯一
	for _, l := range rvs[idx].LangResources {
		if l.Lang == lr.Lang {
			return fmt.Errorf("lang=%s 在 version_id=%s region=%s 下已存在", lr.Lang, versionID, region)
		}
	}

	rvs[idx].LangResources = append(rvs[idx].LangResources, lr)
	rvs[idx].UpdatedAt = NullableTime{Time: time.Now()}

	return rewriteJSONL(filepath.Join(s.dir, RegionVersionFile), rvs)
}

// appendJSONL 以追加模式写入一条 JSONL 记录。
// json.Encoder.Encode 默认在末尾追加换行，天然符合 JSONL 格式。
func appendJSONL[T any](path string, item T) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return fmt.Errorf("打开文件 %s 失败: %w", path, err)
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	// 关闭 HTML 转义，避免 URL 中的 &、<、> 被转义成 \u00XX，保持 mock_data 可读性。
	enc.SetEscapeHTML(false)
	if err := enc.Encode(item); err != nil {
		return fmt.Errorf("写入 %s 失败: %w", path, err)
	}
	return nil
}

// rewriteJSONL 全量覆写 JSONL 文件。
//
// 采用"写临时文件 + rename"的原子写策略，避免中途失败导致原文件被截断、数据丢失。
// 仅用于 read-modify-write 场景（如 AppendLangResource），纯追加场景走 appendJSONL。
func rewriteJSONL[T any](path string, items []T) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("创建临时文件 %s 失败: %w", tmp, err)
	}

	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)
	for i, item := range items {
		if err := enc.Encode(item); err != nil {
			f.Close()
			os.Remove(tmp)
			return fmt.Errorf("写入 %s 第 %d 条失败: %w", path, i+1, err)
		}
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("关闭临时文件 %s 失败: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("替换 %s 失败: %w", path, err)
	}
	return nil
}
