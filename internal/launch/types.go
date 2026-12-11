// Package launch implements Linux desktop game launching without a Rust bridge.
package launch

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type Runner string

const (
	Wine   Runner = "wine"
	Proton Runner = "proton"
)

type Profile struct {
	ID     string `json:"id"`
	Game   string `json:"game"`
	Name   string `json:"name"`
	Method Method `json:"method"`
}

// Method deliberately uses the same internally tagged, flattened JSON as Rust.
type Method struct {
	Kind   string `json:"kind"`
	Script string `json:"script,omitempty"`
	Compatibility
}
type Compatibility struct {
	Runner           Runner            `json:"runner"`
	Tool             string            `json:"tool"`
	Umu              string            `json:"umu"`
	Prefix           string            `json:"prefix"`
	Executable       string            `json:"executable"`
	Arguments        []string          `json:"arguments"`
	WorkingDirectory string            `json:"working_directory"`
	Environment      map[string]string `json:"environment"`
	Wrapper          []string          `json:"wrapper"`
	Gamescope        []string          `json:"gamescope"`
	Gamemode         bool              `json:"gamemode"`
	Mangohud         bool              `json:"mangohud"`
	MangohudConfig   string            `json:"mangohud_config"`
	DPI              *uint32           `json:"dpi"`
	DLLOverrides     string            `json:"dll_overrides"`
	GameID           string            `json:"game_id"`
	PreScript        *string           `json:"pre_script"`
	WaitForPre       bool              `json:"wait_for_pre"`
	PostScript       *string           `json:"post_script"`
}

func NewCompatibility() Compatibility {
	return Compatibility{Runner: Wine, GameID: "umu-default", WaitForPre: true, Environment: map[string]string{}, Arguments: []string{}, Wrapper: []string{}, Gamescope: []string{}}
}
func ScriptProfile(game string) Profile {
	return Profile{ID: newID(), Game: game, Name: "默认方案", Method: Method{Kind: "script"}}
}
func (m Method) MarshalJSON() ([]byte, error) {
	if m.Kind == "script" {
		return json.Marshal(struct {
			Kind   string `json:"kind"`
			Script string `json:"script"`
		}{m.Kind, m.Script})
	}
	// Rust Vec/Map fields cannot deserialize JSON null. Normalize zero-value
	// Go profiles as well as profiles constructed with NewCompatibility.
	if m.Runner == "" {
		m.Runner = Wine
	}
	if m.Arguments == nil {
		m.Arguments = []string{}
	}
	if m.Wrapper == nil {
		m.Wrapper = []string{}
	}
	if m.Gamescope == nil {
		m.Gamescope = []string{}
	}
	if m.Environment == nil {
		m.Environment = map[string]string{}
	}
	type alias Method
	return json.Marshal(alias(m))
}
func (m *Method) UnmarshalJSON(b []byte) error {
	type alias Method
	v := alias{Compatibility: Compatibility{Runner: Wine}}
	if e := json.Unmarshal(b, &v); e != nil {
		return e
	}
	if v.Kind != "script" && v.Kind != "compatibility" {
		return fmt.Errorf("未知启动方式：%s", v.Kind)
	}
	if v.Runner != Wine && v.Runner != Proton {
		return fmt.Errorf("未知兼容运行器：%s", v.Runner)
	}
	*m = Method(v)
	return nil
}

type Command struct {
	Argv        []string          `json:"argv"`
	Cwd         string            `json:"cwd"`
	Environment map[string]string `json:"environment"`
}
type Snapshot struct {
	Profile    Profile  `json:"profile"`
	Command    Command  `json:"command"`
	DPISetup   *Command `json:"dpi_setup"`
	Pre        *Command `json:"pre"`
	Post       *Command `json:"post"`
	WaitForPre bool     `json:"wait_for_pre"`
	Warnings   []string `json:"warnings,omitempty"`
}
type State string

const (
	Preparing State = "preparing"
	Starting  State = "starting"
	Running   State = "running"
	Stopping  State = "stopping"
	Cleaning  State = "cleaning"
	Exited    State = "exited"
	Failed    State = "failed"
	Unknown   State = "unknown"
)

func (s State) Active() bool { return s != Exited && s != Failed && s != Unknown }
func (s State) Label() string {
	return map[State]string{Preparing: "等待启动前脚本", Starting: "正在启动", Running: "运行中", Stopping: "正在停止", Cleaning: "正在清理", Exited: "已退出", Failed: "启动失败", Unknown: "游戏状态未知"}[s]
}

type Session struct {
	ID           string   `json:"id"`
	Game         string   `json:"game"`
	ProfileName  string   `json:"profile_name"`
	State        State    `json:"state"`
	Message      string   `json:"message"`
	ControlUnit  string   `json:"control_unit"`
	GameUnit     string   `json:"game_unit"`
	PreUnit      string   `json:"pre_unit"`
	PostUnit     string   `json:"post_unit"`
	ExitReason   *string  `json:"exit_reason"`
	ExitCode     *int     `json:"exit_code"`
	Created      int64    `json:"created"`
	NotifyLaunch bool     `json:"notify_launch"`
	Warnings     []string `json:"warnings,omitempty"`
}

var games = map[string][2]string{"hk4e": {"原神", "YuanShen.exe"}, "hkrpg": {"崩坏：星穹铁道", "StarRail.exe"}, "nap": {"绝区零", "ZenlessZoneZero.exe"}, "bh3": {"崩坏3", "BH3.exe"}, "hyg": {"星布谷地", "PetitPlanet.exe"}}

func validGame(code string) error {
	if _, ok := games[code]; !ok {
		return fmt.Errorf("不支持的游戏：%s", code)
	}
	return nil
}
func newID() string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}
func xdg(key, fallback string) string {
	if s := os.Getenv(key); s != "" {
		return s
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, fallback)
}
func StateDir() string { return apppaths.State() }
func ProfilePath() string {
	return filepath.Join(apppaths.Config(), "launch.json")
}
func privateDir(p string) error {
	if e := os.MkdirAll(p, 0700); e != nil {
		return e
	}
	return os.Chmod(p, 0700)
}
func privateJSON(p string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	if e = privateDir(filepath.Dir(p)); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(p), ".launch-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, e = f.Write(b); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), p)
}
func readJSON(p string, v any) error {
	b, e := os.ReadFile(p)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}
func exists(p string) bool { _, e := os.Stat(p); return e == nil }
func isFile(p string) bool { s, e := os.Stat(p); return e == nil && s.Mode().IsRegular() }
func isDir(p string) bool  { s, e := os.Stat(p); return e == nil && s.IsDir() }
func canonical(p string) (string, error) {
	a, e := filepath.Abs(p)
	if e != nil {
		return "", e
	}
	return filepath.EvalSymlinks(a)
}
func now() int64 { return time.Now().UnixMilli() }
func lockFile(p string) (func(), error) {
	if e := privateDir(filepath.Dir(p)); e != nil {
		return nil, e
	}
	f, e := os.OpenFile(p, os.O_CREATE|os.O_WRONLY, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		return nil, fmt.Errorf("另一个实例正在操作: %w", e)
	}
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
}
func envMap() map[string]string {
	m := map[string]string{}
	for _, s := range os.Environ() {
		k, v, ok := strings.Cut(s, "=")
		if ok {
			m[k] = v
		}
	}
	return m
}
