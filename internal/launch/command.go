package launch

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func IsExecutable(path string) bool {
	s, e := os.Stat(path)
	return e == nil && s.Mode().IsRegular() && s.Mode().Perm()&0111 != 0
}
func FindTool(name string) string {
	if strings.ContainsRune(name, '/') {
		if IsExecutable(name) {
			return name
		}
		return ""
	}
	p, e := exec.LookPath(name)
	if e != nil {
		return ""
	}
	return p
}
func ScriptCommand(path string) (Command, error) {
	if !IsExecutable(path) {
		return Command{}, fmt.Errorf("脚本不存在或不可执行：%s", path)
	}
	f, e := os.Open(path)
	if e != nil {
		return Command{}, e
	}
	var b [2]byte
	_, e = io.ReadFull(f, b[:])
	f.Close()
	if e != nil || string(b[:]) != "#!" {
		return Command{}, fmt.Errorf("脚本需要解释器声明（#!）")
	}
	p, e := canonical(path)
	if e != nil {
		return Command{}, e
	}
	return Command{[]string{p}, filepath.Dir(p), envMap()}, nil
}
func resolveTool(p, label string) (string, error) {
	if isDir(p) {
		return canonical(p)
	}
	p = FindTool(p)
	if p == "" {
		return "", fmt.Errorf("%s不存在或不可执行", label)
	}
	return canonical(p)
}

// BuildSnapshot only reads files and constructs argv. It never runs a tool or creates a Prefix.
func BuildSnapshot(p Profile) (Snapshot, error) {
	s := Snapshot{Profile: p}
	if p.Method.Kind == "script" {
		cmd, e := ScriptCommand(p.Method.Script)
		s.Command = cmd
		return s, e
	}
	if p.Method.Kind != "compatibility" {
		return s, fmt.Errorf("未知启动方式：%s", p.Method.Kind)
	}
	c := p.Method.Compatibility
	if c.DPI != nil && (*c.DPI < 48 || *c.DPI > 768) {
		return s, fmt.Errorf("DPI 请输入 48–768 之间的整数，或留空保持 Prefix 原值")
	}
	if c.Prefix == "" {
		return s, fmt.Errorf("请选择或填写 Prefix 路径")
	}
	if exists(c.Prefix) && !isDir(c.Prefix) {
		return s, fmt.Errorf("Prefix 路径是文件，请选择目录路径")
	}
	if !isFile(c.Executable) {
		return s, fmt.Errorf("入口程序不存在")
	}
	var tool string
	var e error
	runner := c.Runner
	if runner == "" {
		runner = Wine
	}
	switch runner {
	case Proton:
		if !isDir(c.Tool) {
			return s, fmt.Errorf("请选择 Proton 目录")
		}
		tool, e = canonical(c.Tool)
	case Wine:
		tool, e = resolveTool(c.Tool, "Wine")
		if e == nil && !IsExecutable(tool) {
			return s, fmt.Errorf("Wine 需要可执行文件，而不是目录")
		}
	default:
		return s, fmt.Errorf("未知兼容运行器：%s", runner)
	}
	if e != nil {
		return s, e
	}
	enabled := map[string]bool{"gamescope": len(c.Gamescope) > 0, "gamemoderun": c.Gamemode, "mangohud": c.Mangohud}
	for name, on := range enabled {
		if on {
			for _, w := range c.Wrapper {
				if filepath.Base(w) == name {
					return s, fmt.Errorf("命令包装器与 %s 开关重复，请保留一种配置", name)
				}
			}
		}
	}
	env := envMap()
	// Match Lutris: expose Wine itself, not proton or umu-run, to scripts.
	delete(env, "WINE")
	if runner == Wine {
		env["WINE"] = tool
	} else {
		for _, rel := range []string{"dist/bin/wine", "files/bin/wine"} {
			if wine := filepath.Join(tool, rel); IsExecutable(wine) {
				env["WINE"] = wine
				break
			}
		}
	}
	argv := []string{}
	for _, w := range [][]string{c.Wrapper, c.Gamescope} {
		if len(w) > 0 {
			t := FindTool(w[0])
			if t == "" {
				return s, fmt.Errorf("命令包装器不存在：%s", w[0])
			}
			argv = append(argv, t)
			argv = append(argv, w[1:]...)
		}
	}
	if len(c.Gamescope) > 0 {
		argv = append(argv, "--")
	}
	appendTool := func(name string) error {
		t := FindTool(name)
		if t == "" {
			return fmt.Errorf("未安装 %s", name)
		}
		argv = append(argv, t)
		return nil
	}
	if c.Gamemode {
		if e = appendTool("gamemoderun"); e != nil {
			return s, e
		}
	}
	dpiRunner := tool
	if runner == Wine {
		if c.Mangohud {
			if e = appendTool("mangohud"); e != nil {
				return s, e
			}
		}
		argv = append(argv, tool)
	} else {
		umu := c.Umu
		if umu == "" {
			umu = DiscoverUmu()
			if umu == "" {
				return s, fmt.Errorf("未找到 umu-run，请安装 umu 或手动选择路径")
			}
		} else {
			umu, e = resolveTool(umu, "umu-run")
			if e != nil {
				return s, e
			}
		}
		if !isFile(filepath.Join(tool, "proton")) {
			return s, fmt.Errorf("请选择包含 proton 文件的 Proton 目录")
		}
		env["PROTONPATH"] = tool
		id := c.GameID
		if strings.TrimSpace(id) == "" {
			id = "umu-default"
		}
		env["GAMEID"] = id
		dpiRunner = umu
		argv = append(argv, umu)
	}
	for _, k := range []string{"WINEPREFIX", "PROTONPATH"} {
		if _, ok := c.Environment[k]; ok {
			return s, fmt.Errorf("请通过兼容工具和 Prefix 字段设置 %s，不要在环境变量中覆盖", k)
		}
	}
	if c.DLLOverrides != "" {
		env["WINEDLLOVERRIDES"] = c.DLLOverrides
	}
	for k, v := range c.Environment {
		env[k] = v
	}
	if c.Mangohud {
		env["MANGOHUD"] = "1"
		if c.MangohudConfig != "" {
			if !isFile(c.MangohudConfig) {
				return s, fmt.Errorf("MangoHud 配置文件不存在，请重新选择")
			}
			cfg, e := canonical(c.MangohudConfig)
			if e != nil {
				return s, e
			}
			delete(env, "MANGOHUD_CONFIG")
			env["MANGOHUD_CONFIGFILE"] = cfg
		}
	}
	env["WINEPREFIX"], e = filepath.Abs(c.Prefix)
	if e != nil {
		return s, e
	}
	exe, e := canonical(c.Executable)
	if e != nil {
		return s, e
	}
	argv = append(argv, exe)
	argv = append(argv, c.Arguments...)
	cwd := filepath.Dir(exe)
	if c.WorkingDirectory != "" {
		cwd, e = canonical(c.WorkingDirectory)
		if e != nil {
			return s, fmt.Errorf("工作目录不存在：%w", e)
		}
	}
	s.Command = Command{argv, cwd, env}
	s.WaitForPre = c.WaitForPre
	if c.PreScript != nil {
		cmd, e := ScriptCommand(*c.PreScript)
		if e != nil {
			return s, e
		}
		cmd.Environment = cloneEnvironment(env)
		s.Pre = &cmd
	}
	if c.PostScript != nil {
		cmd, e := ScriptCommand(*c.PostScript)
		if e != nil {
			return s, e
		}
		cmd.Environment = cloneEnvironment(env)
		s.Post = &cmd
	}
	if c.DPI != nil {
		s.DPISetup = &Command{[]string{dpiRunner, "reg.exe", "add", `HKCU\Control Panel\Desktop`, "/v", "LogPixels", "/t", "REG_DWORD", "/d", fmt.Sprint(*c.DPI), "/f"}, cwd, env}
	}
	return s, nil
}

// Each stage owns its frozen environment.
func cloneEnvironment(env map[string]string) map[string]string {
	copy := make(map[string]string, len(env))
	for k, v := range env {
		copy[k] = v
	}
	return copy
}
