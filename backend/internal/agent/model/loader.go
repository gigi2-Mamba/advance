package model

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// 文件名常量集中声明，避免散落在各处字符串中难以维护。
const (
	AppProfileFile    = "app_profile.jsonl"
	IntlVersionFile   = "intl_version.jsonl"
	RegionVersionFile = "region_version.jsonl"
	ValidRegionFile   = "valid_region.jsonl"
)

// LoadAppProfiles 从 mock_data/app_profile.jsonl 加载所有应用基础信息。
func LoadAppProfiles(dir string) ([]AppProfile, error) {
	apps, err := loadJSONL[AppProfile](filepath.Join(dir, AppProfileFile))
	if err != nil {
		return nil, fmt.Errorf("加载应用档案失败: %w", err)
	}
	return apps, nil
}

// LoadIntlVersions 从 mock_data/intl_version.jsonl 加载所有版本数据。
func LoadIntlVersions(dir string) ([]IntlVersion, error) {
	versions, err := loadJSONL[IntlVersion](filepath.Join(dir, IntlVersionFile))
	if err != nil {
		return nil, fmt.Errorf("加载版本数据失败: %w", err)
	}
	return versions, nil
}

// LoadRegionVersions 从 mock_data/region_version.jsonl 加载所有区域版本配置。
func LoadRegionVersions(dir string) ([]RegionVersion, error) {
	regions, err := loadJSONL[RegionVersion](filepath.Join(dir, RegionVersionFile))
	if err != nil {
		return nil, fmt.Errorf("加载区域版本数据失败: %w", err)
	}
	return regions, nil
}

// LoadValidRegions 从 mock_data/valid_region.jsonl 加载所有有效区域记录。
func LoadValidRegions(dir string) ([]ValidRegion, error) {
	regions, err := loadJSONL[ValidRegion](filepath.Join(dir, ValidRegionFile))
	if err != nil {
		return nil, fmt.Errorf("加载有效区域数据失败: %w", err)
	}
	return regions, nil
}

// loadJSONL 逐行解析 JSONL 文件并返回目标类型的切片。
//
// 使用泛型避免为每张表重复编写几乎相同的 decode 循环；
// json.Decoder 会自动跳过空白与换行，天然适配 JSONL 每行一条记录的格式。
func loadJSONL[T any](path string) ([]T, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开文件 %s 失败: %w", path, err)
	}
	defer f.Close()

	var result []T
	dec := json.NewDecoder(f)
	for dec.More() {
		var item T
		if err := dec.Decode(&item); err != nil {
			return nil, fmt.Errorf("解析 %s 第 %d 条记录失败: %w", path, len(result)+1, err)
		}
		result = append(result, item)
	}
	return result, nil
}

// FindAppByID 按 app_id 查找应用。
func FindAppByID(apps []AppProfile, appID string) (*AppProfile, bool) {
	for i := range apps {
		if apps[i].AppID == appID {
			return &apps[i], true
		}
	}
	return nil, false
}

// FindVersionByID 按 version_id 查找版本。
func FindVersionByID(versions []IntlVersion, versionID string) (*IntlVersion, bool) {
	for i := range versions {
		if versions[i].VersionID == versionID {
			return &versions[i], true
		}
	}
	return nil, false
}

// FindRegionVersion 按 version_id + region 查找区域版本。
func FindRegionVersion(regions []RegionVersion, versionID, region string) (*RegionVersion, bool) {
	for i := range regions {
		if regions[i].VersionID == versionID && regions[i].Region == region {
			return &regions[i], true
		}
	}
	return nil, false
}

// FindValidRegionByCode 按 region_code 查找有效区域。
func FindValidRegionByCode(regions []ValidRegion, code string) (*ValidRegion, bool) {
	for i := range regions {
		if regions[i].RegionCode == code {
			return &regions[i], true
		}
	}
	return nil, false
}

// FindRegionsSupportingLang 筛选支持指定语言的有效区域列表。
func FindRegionsSupportingLang(regions []ValidRegion, lang string) []ValidRegion {
	var result []ValidRegion
	for i := range regions {
		for _, sl := range regions[i].SupportedLanguages {
			if sl.Lang == lang {
				result = append(result, regions[i])
				break
			}
		}
	}
	return result
}
