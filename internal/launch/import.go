package launch

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type ImportPreview struct {
	Profile     Profile
	Recognized  []string
	Unsupported []string
	Missing     []string
}

func merge(a, b map[string]any) {
	for k, v := range b {
		if m, ok := v.(map[string]any); ok {
			d, ok := a[k].(map[string]any)
			if !ok {
				d = map[string]any{}
				a[k] = d
			}
			merge(d, m)
		} else {
			a[k] = v
		}
	}
}
func effectiveConfig(file string) (map[string]any, []string, error) {
	data, e := readYAML(file)
	if e != nil {
		return nil, nil, e
	}
	root := filepath.Dir(filepath.Dir(file))
	out := map[string]any{}
	unsupported := []string{}
	for _, p := range []string{filepath.Join(root, "system.yml"), filepath.Join(root, "runners/wine.yml")} {
		if exists(p) {
			v, e := readYAML(p)
			if e != nil {
				unsupported = append(unsupported, "无法读取继承配置："+p)
			} else {
				merge(out, v)
			}
		}
	}
	merge(out, data)
	return out, unsupported, nil
}
func section(v map[string]any, key string) map[string]any { m, _ := v[key].(map[string]any); return m }
func str(v map[string]any, sectionName, key string) string {
	s, _ := section(v, sectionName)[key].(string)
	return s
}
func boolean(v map[string]any, sectionName, key string) bool {
	b, _ := section(v, sectionName)[key].(bool)
	return b
}
func ImportLutris(file, game string) (ImportPreview, error) {
	return ImportLutrisWithTools(file, game, DiscoverTools(), FindTool("umu-run"))
}

// ImportLutrisWithTools permits deterministic previews without global discovery.
// Neither import function saves the preview or writes any Lutris/Prefix data.
func ImportLutrisWithTools(file, game string, tools []Tool, umu string) (ImportPreview, error) {
	out := ImportPreview{Recognized: []string{"入口、参数、Prefix、环境变量、包装器、前后脚本和等待选项（含可读取的继承值）"}, Missing: []string{}}
	if e := validGame(game); e != nil {
		return out, e
	}
	v, unsupported, e := effectiveConfig(file)
	if e != nil {
		return out, e
	}
	c := NewCompatibility()
	c.Executable = str(v, "game", "exe")
	c.Prefix = str(v, "game", "prefix")
	c.WorkingDirectory = str(v, "game", "working_dir")
	for _, f := range []struct {
		sec, key, label string
		dest            *[]string
	}{{"game", "args", "入口参数无法解析", &c.Arguments}, {"system", "prefix_command", "命令包装器无法解析", &c.Wrapper}} {
		if s := str(v, f.sec, f.key); s != "" {
			a, e := SplitWords(s)
			if e != nil {
				unsupported = append(unsupported, f.label)
			} else {
				*f.dest = a
			}
		}
	}
	c.WaitForPre = boolean(v, "system", "prelaunch_wait")
	if s := str(v, "system", "prelaunch_command"); s != "" {
		c.PreScript = &s
	}
	if s := str(v, "system", "postexit_command"); s != "" {
		c.PostScript = &s
	}
	for _, hook := range []struct {
		label string
		p     *string
	}{{"启动前脚本", c.PreScript}, {"结束后脚本", c.PostScript}} {
		if hook.p != nil && !isFile(*hook.p) {
			unsupported = append(unsupported, fmt.Sprintf("%s不是直接脚本路径，需要手动调整：%s", hook.label, *hook.p))
		}
	}
	c.Gamemode = boolean(v, "system", "gamemode")
	c.Mangohud = boolean(v, "system", "mangohud")
	if boolean(v, "system", "gamescope") {
		c.Gamescope = []string{"gamescope"}
		a, e := SplitWords(str(v, "system", "gamescope_flags"))
		if e != nil {
			return out, e
		}
		c.Gamescope = append(c.Gamescope, a...)
	}
	env, _ := section(v, "system")["env"].(map[string]any)
	for k, v := range env {
		if s, ok := v.(string); ok {
			c.Environment[k] = s
		} else {
			b, _ := json.Marshal(v)
			c.Environment[k] = string(b)
		}
	}
	overrides, _ := section(v, "wine")["overrides"].(map[string]any)
	parts := []string{}
	for _, k := range sortedKeys(overrides) {
		if s, ok := overrides[k].(string); ok {
			parts = append(parts, k+"="+s)
		}
	}
	c.DLLOverrides = strings.Join(parts, ";")
	if dpi := section(v, "wine")["dpi"]; dpi != nil {
		n, e := strconv.ParseUint(fmt.Sprint(dpi), 10, 32)
		if e == nil && n >= 48 && n <= 768 {
			d := uint32(n)
			c.DPI = &d
		} else {
			unsupported = append(unsupported, "wine.dpi：无效 DPI，请手动填写 48–768")
		}
	}
	version := str(v, "wine", "version")
	if version == "" {
		version = "system"
	}
	var tool *Tool
	for _, t := range tools {
		if t.Name == version {
			t := t
			tool = &t
			break
		}
	}
	if tool == nil && version == "system" {
		for _, t := range tools {
			if t.Runner == Wine {
				t := t
				tool = &t
				break
			}
		}
	}
	if tool != nil {
		c.Tool = tool.Path
		c.Runner = tool.Runner
	} else {
		unsupported = append(unsupported, "兼容工具别名需手动选择："+version)
	}
	if c.Runner == Proton {
		c.Umu = umu
	}
	supported := map[string][]string{"game": {"exe", "prefix", "args", "working_dir"}, "system": {"env", "prefix_command", "prelaunch_command", "prelaunch_wait", "postexit_command", "gamemode", "mangohud", "gamescope", "gamescope_flags"}, "wine": {"version", "overrides", "dpi"}}
	for _, sec := range []string{"game", "system", "wine"} {
		for _, k := range sortedKeys(section(v, sec)) {
			value := section(v, sec)[k]
			found := false
			for _, s := range supported[sec] {
				if k == s {
					found = true
				}
			}
			if !found && value != nil {
				unsupported = append(unsupported, sec+"."+k)
			}
		}
	}
	for _, k := range sortedKeys(v) {
		if _, ok := supported[k]; !ok {
			unsupported = append(unsupported, "顶层字段 "+k)
		}
	}
	if len(c.Wrapper) > 0 && (c.Gamemode || c.Mangohud || len(c.Gamescope) > 0) {
		unsupported = append(unsupported, "包装器与性能开关可能重复，请手动核对")
	}
	if !isFile(c.Executable) {
		out.Missing = append(out.Missing, "入口程序")
	}
	if c.Prefix == "" {
		out.Missing = append(out.Missing, "Prefix 路径")
	}
	if c.Tool == "" {
		out.Missing = append(out.Missing, "兼容工具")
	}
	if c.Runner == Proton && c.Umu == "" {
		out.Missing = append(out.Missing, "umu-run")
	}
	out.Profile = Profile{newID(), game, strings.TrimSuffix(filepath.Base(file), filepath.Ext(file)), Method{Kind: "compatibility", Compatibility: c}}
	out.Unsupported = unsupported
	return out, nil
}
func lutrisRoots() []string {
	h, _ := os.UserHomeDir()
	return []string{filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "lutris"), filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "lutris"), filepath.Join(h, ".var/app/net.lutris.Lutris/data/lutris"), filepath.Join(h, ".var/app/net.lutris.Lutris/config/lutris")}
}
