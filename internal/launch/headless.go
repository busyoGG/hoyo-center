package launch

import (
	"fmt"
	"path/filepath"
)

type Request struct {
	Game       string
	Profile    string
	Data       string
	profileSet bool
}

func ParseRequest(args []string, defaultData string) (Request, error) {
	r := Request{Data: defaultData}
	seen := map[string]bool{}
	for i := 0; i < len(args); i += 2 {
		key := args[i]
		if i+1 >= len(args) {
			return r, fmt.Errorf("启动参数缺少值")
		}
		if seen[key] {
			return r, fmt.Errorf("重复参数：%s", key)
		}
		seen[key] = true
		switch key {
		case "--launch":
			r.Game = args[i+1]
		case "--profile":
			r.Profile = args[i+1]
			r.profileSet = true
		case "--data-dir":
			r.Data = args[i+1]
		default:
			return r, fmt.Errorf("未知参数：%s", key)
		}
	}
	if !seen["--launch"] {
		return r, fmt.Errorf("缺少 --launch 游戏代码")
	}
	if e := validGame(r.Game); e != nil {
		return r, e
	}
	if !filepath.IsAbs(r.Data) {
		return r, fmt.Errorf("数据目录必须使用绝对路径")
	}
	return r, nil
}
func (r Request) Resolve(s ProfileStore) (*Profile, error) {
	if r.Profile == "" && !r.profileSet {
		if p := s.DefaultFor(r.Game); p != nil {
			return p, nil
		}
	} else {
		for _, p := range s.Profiles {
			if p.Game == r.Game && p.ID == r.Profile {
				return &p, nil
			}
		}
	}
	return nil, fmt.Errorf("找不到启动方案，请在 Hoyo Center 的启动设置中保存方案")
}
func (r Request) Run() error { return r.runConfigured(nil) }
func (r Request) runConfigured(configure func(*Manager) error) error {
	m, e := New(r.Data)
	if e != nil {
		return e
	}
	if configure != nil {
		if e = configure(m); e != nil {
			return e
		}
	}
	return r.RunWithManager(m)
}
func (r Request) RunWithManager(m *Manager) error {
	if e := validGame(r.Game); e != nil {
		return e
	}
	if !filepath.IsAbs(r.Data) || filepath.Clean(r.Data) != m.Root {
		return fmt.Errorf("启动数据目录与 Manager 不一致")
	}
	if !isDir(r.Data) {
		return fmt.Errorf("应用数据目录不存在")
	}
	var config any
	if exists(filepath.Join(r.Data, "config.json")) {
		if e := readJSON(filepath.Join(r.Data, "config.json"), &config); e != nil {
			return fmt.Errorf("读取现有应用配置：%w", e)
		}
	}
	store, e := LoadProfiles(m.paths.Profiles)
	if e != nil {
		return e
	}
	if _, e = r.Resolve(store); e != nil {
		return e
	}
	_, e = m.StartWithNotifications(r.Game, r.Profile, true)
	return e
}

// HandleArgs is called BEFORE constructing a GUI or desktop instance. args excludes
// argv[0]. handled=false means main should continue its normal startup.
func HandleArgs(args []string, defaultData string, configure ...func(*Manager) error) (handled bool, exitCode int, err error) {
	if len(args) == 0 {
		return false, 0, nil
	}
	switch args[0] {
	case "--launch-control":
		if len(args) != 2 {
			return true, 1, fmt.Errorf("用法：--launch-control SESSION_DIR")
		}
		e := Control(args[1])
		if e != nil {
			return true, 1, e
		}
		return true, 0, nil
	case "--launch-exec":
		if len(args) != 3 {
			return true, 1, fmt.Errorf("用法：--launch-exec SESSION_DIR pre|dpi|game|post")
		}
		code, e := ExecPart(args[1], args[2])
		if e != nil && code == 0 {
			code = 1
		}
		return true, code, e
	}
	for _, a := range args {
		if a == "--launch" {
			r, e := ParseRequest(args, defaultData)
			if e != nil {
				return true, 1, e
			}
			var setup func(*Manager) error
			if len(configure) > 0 {
				setup = configure[0]
			}
			e = r.runConfigured(setup)
			if e != nil {
				Notify(r.Game, "启动失败："+e.Error())
				return true, 1, e
			}
			return true, 0, nil
		}
	}
	return false, 0, nil
}
