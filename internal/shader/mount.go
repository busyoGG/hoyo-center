package shader

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// LibraryMount is an immutable-copy plan. Planning never creates files or enables a game.
type LibraryMount struct {
	Source      string
	Destination string
}
type MountPlan struct {
	Files       []LibraryMount
	Environment map[string]string
	Name        string
}

// PlanMount preserves the user's writable-cache settings. The caller must validate
// current identity, explicitly obtain consent, and install copies without overwrites.
func PlanMount(dir, writableRoot string, current Identity, environment map[string]string) (MountPlan, error) {
	var plan MountPlan
	result, e := CheckPublished(dir, current)
	if e != nil {
		return plan, e
	}
	if !filepath.IsAbs(writableRoot) || filepath.Clean(writableRoot) == string(filepath.Separator) {
		return plan, fmt.Errorf("需要明确的可写缓存根目录")
	}
	if strings.IndexByte(writableRoot, 0) >= 0 || strings.IndexByte(writableRoot, 13) >= 0 || strings.IndexByte(writableRoot, 10) >= 0 {
		return plan, fmt.Errorf("缓存根目录包含无效字符")
	}
	for _, key := range []string{"MESA_SHADER_CACHE_DISABLE", "MESA_DISK_CACHE_COMBINE_RW_WITH_RO_FOZ"} {
		value, ok := environment[key]
		if !ok {
			continue
		}
		value = strings.ToLower(strings.TrimSpace(value))
		if key == "MESA_SHADER_CACHE_DISABLE" && value != "0" && value != "false" {
			return plan, fmt.Errorf("手动配置禁用了Mesa缓存，请先调整 %s", key)
		}
		if key == "MESA_DISK_CACHE_COMBINE_RW_WITH_RO_FOZ" && value != "1" && value != "true" {
			return plan, fmt.Errorf("手动配置禁用了只读库合用，请先调整 %s", key)
		}
	}
	if value, ok := environment["MESA_SHADER_CACHE_DIR"]; ok && filepath.Clean(value) != filepath.Clean(writableRoot) {
		return plan, fmt.Errorf("预热映射根与手动Mesa缓存目录不一致")
	}
	// Use the full identity key to avoid game/version/tool collisions.
	plan.Name = "hoyo_" + result.Key
	plan.Environment = make(map[string]string, len(environment)+2)
	for k, v := range environment {
		plan.Environment[k] = v
	}
	// The mapped copies must be looked up under this exact root. An absent
	// manual setting otherwise leaves Mesa using its unrelated default root.
	if _, ok := plan.Environment["MESA_SHADER_CACHE_DIR"]; !ok {
		plan.Environment["MESA_SHADER_CACHE_DIR"] = writableRoot
	}
	var names []string
	// Mesa uses comma separators, not shell whitespace.
	for _, name := range strings.Split(environment["MESA_DISK_CACHE_READ_ONLY_FOZ_DBS"], ",") {
		if name != "" {
			names = append(names, name)
		}
	}
	present := false
	for _, name := range names {
		if name == plan.Name {
			present = true
		}
	}
	if !present {
		names = append(names, plan.Name)
	}
	plan.Environment["MESA_DISK_CACHE_READ_ONLY_FOZ_DBS"] = strings.Join(names, ",")
	if _, ok := plan.Environment["MESA_DISK_CACHE_SINGLE_FILE"]; !ok {
		plan.Environment["MESA_DISK_CACHE_COMBINE_RW_WITH_RO_FOZ"] = "1"
	} else {
		v := strings.ToLower(strings.TrimSpace(plan.Environment["MESA_DISK_CACHE_SINGLE_FILE"]))
		if v != "1" && v != "true" {
			plan.Environment["MESA_DISK_CACHE_COMBINE_RW_WITH_RO_FOZ"] = "1"
		}
	}
	keys := make([]string, 0, len(result.LibraryFiles))
	for rel := range result.LibraryFiles {
		keys = append(keys, rel)
	}
	sort.Strings(keys)
	for _, rel := range keys {
		if filepath.IsAbs(rel) || filepath.Clean(rel) != rel || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return MountPlan{}, fmt.Errorf("缓存库路径无效")
		}
		name := filepath.Base(rel)
		if name != "hoyo_pairs.foz" && name != "hoyo_pairs_idx.foz" {
			return MountPlan{}, fmt.Errorf("未知缓存库文件：%s", name)
		}
		// Only accepted Mesa's generated driver namespace; no arbitrary destination trees.
		parts := strings.Split(filepath.Dir(rel), string(filepath.Separator))
		if len(parts) != 3 || parts[0] != "mesa_shader_cache_sf" {
			return MountPlan{}, fmt.Errorf("未知Mesa缓存命名空间：%s", rel)
		}
		suffix := strings.TrimPrefix(name, "hoyo_pairs")
		plan.Files = append(plan.Files, LibraryMount{Source: filepath.Join(dir, "warm", rel), Destination: filepath.Join(writableRoot, filepath.Dir(rel), plan.Name+suffix)})
	}
	return plan, nil
}
