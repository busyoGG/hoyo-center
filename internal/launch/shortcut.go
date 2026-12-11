package launch

import (
	"crypto/sha256"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"os"
	"path/filepath"
	"strings"
)

// Locations are the available application-menu, desktop and icon destinations.
type Locations struct {
	Applications string
	Desktop      string
	Icons        string
}

func DiscoverLocations() Locations {
	h, _ := os.UserHomeDir()
	data := xdg("XDG_DATA_HOME", ".local/share")
	b, _ := os.ReadFile(filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "user-dirs.dirs"))
	desktop := DesktopPath(string(b), h)
	if !isDir(desktop) || filepath.Clean(desktop) == filepath.Clean(h) {
		desktop = ""
	}
	return Locations{filepath.Join(data, "applications"), desktop, filepath.Join(apppaths.Data(), "icons")}
}
func DesktopPath(contents, home string) string {
	for _, line := range strings.Split(contents, "\n") {
		s, ok := strings.CutPrefix(strings.TrimSpace(line), "XDG_DESKTOP_DIR=")
		if !ok {
			continue
		}
		if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
			return ""
		}
		s = s[1 : len(s)-1]
		if strings.HasPrefix(s, "$HOME/") {
			s = home + "/" + s[6:]
		} else if strings.HasPrefix(s, "${HOME}/") {
			s = home + "/" + s[8:]
		}
		var b strings.Builder
		r := []rune(s)
		for i := 0; i < len(r); i++ {
			if r[i] == '\\' {
				i++
				if i == len(r) {
					return ""
				}
			}
			b.WriteRune(r[i])
		}
		s = b.String()
		if filepath.IsAbs(s) {
			return s
		}
		return ""
	}
	return ""
}
func desktopString(s string) string {
	return strings.NewReplacer("\\", "\\\\", "\n", "\\n", "\r", "\\r", "\t", "\\t").Replace(s)
}
func desktopArgument(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, c := range s {
		if strings.ContainsRune("\\\"$`", c) {
			b.WriteByte('\\')
		}
		if c == '%' {
			b.WriteByte('%')
		}
		b.WriteRune(c)
	}
	b.WriteByte('"')
	return desktopString(b.String())
}

type Shortcut struct {
	Game        string
	Profile     *Profile
	Data        string
	Executable  string
	DisplayName string
	Keywords    []string
}

func (s Shortcut) Name() string {
	gameName := s.Game
	if g, ok := games[s.Game]; ok {
		gameName = g[0]
	}
	name := strings.TrimSpace(s.DisplayName)
	if name == "" {
		name = gameName
		if s.Profile != nil {
			name += " — " + s.Profile.Name
		}
	}
	if !strings.Contains(strings.ToLower(name), strings.ToLower(gameName)) {
		name += " — " + gameName
	}
	return name
}

// DefaultShortcutKeywords keep common abbreviations searchable after renaming.
func DefaultShortcutKeywords(game string) []string {
	aliases := map[string][]string{
		"hk4e":  {"ys", "genshin", "yuanshen"},
		"hkrpg": {"xt", "xingtie", "hsr", "star rail"},
		"nap":   {"jql", "zzz", "juequling"},
		"bh3":   {"bh3", "benghuai3", "honkai"},
		"hyg":   {"xbgd", "petit planet", "xingbugudi"},
	}
	result := []string{}
	if g, ok := games[game]; ok {
		result = append(result, g[0])
	}
	return append(result, aliases[game]...)
}
func (s Shortcut) keywords() (string, error) {
	values := append(DefaultShortcutKeywords(s.Game), s.Keywords...)
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if strings.ContainsAny(value, ";\n\r\x00") {
			return "", fmt.Errorf("搜索关键词不能包含分号、换行或空字符")
		}
		key := strings.ToLower(value)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, desktopString(value))
	}
	if len(out) == 0 {
		return "", nil
	}
	return strings.Join(out, ";") + ";", nil
}

func (s Shortcut) identity() (string, error) {
	if e := validGame(s.Game); e != nil {
		return "", e
	}
	data, e := canonical(s.Data)
	if e != nil {
		return "", e
	}
	hash := sha256.Sum256([]byte(data))
	binding := "default"
	if s.Profile != nil {
		if s.Profile.Game != s.Game {
			return "", fmt.Errorf("启动方案不属于当前游戏")
		}
		id := strings.ToLower(s.Profile.ID)
		raw := strings.ReplaceAll(id, "-", "")
		if len(raw) != 32 {
			return "", fmt.Errorf("方案 ID 不是 UUID")
		}
		for _, c := range raw {
			if !strings.ContainsRune("0123456789abcdef", c) {
				return "", fmt.Errorf("方案 ID 不是 UUID")
			}
		}
		binding = raw[:8] + "-" + raw[8:12] + "-" + raw[12:16] + "-" + raw[16:20] + "-" + raw[20:]
	}
	return fmt.Sprintf("hoyo-center-%x-%s-%s", hash[:8], s.Game, binding), nil
}
func (s Shortcut) Filename() (string, error) { id, e := s.identity(); return id + ".desktop", e }
func (s Shortcut) Contents(icon string) (string, error) {
	id, e := s.identity()
	if e != nil {
		return "", e
	}
	if strings.ContainsAny(s.Name(), "\n\r\x00") {
		return "", fmt.Errorf("快捷方式名称不能包含换行或空字符")
	}

	exe, e := canonical(s.Executable)
	if e != nil {
		return "", e
	}
	if strings.Contains(exe, "%") && strings.Contains(exe, "=") {
		return "", fmt.Errorf("程序路径同时含 %% 和 =，桌面启动器无法可靠执行")
	}
	data, e := canonical(s.Data)
	if e != nil {
		return "", e
	}
	keywords, e := s.keywords()
	if e != nil {
		return "", e
	}
	argv := []string{}
	if strings.Contains(exe, "%") {
		argv = append(argv, "/usr/bin/env", "--")
	}
	argv = append(argv, exe, "--launch", s.Game, "--data-dir", data)
	if s.Profile != nil {
		argv = append(argv, "--profile", s.Profile.ID)
	}
	for i, v := range argv {
		argv[i] = desktopArgument(v)
	}
	return fmt.Sprintf("[Desktop Entry]\nType=Application\nName=%s\nKeywords=%s\nExec=%s\nIcon=%s\nTerminal=false\nCategories=Game;\nX-Hoyo-Center-Shortcut=%s\n", desktopString(s.Name()), keywords, strings.Join(argv, " "), desktopString(icon), id), nil
}

type ShortcutResult struct {
	Path string
	Err  error
}

func atomicBytes(path string, b []byte, mode os.FileMode) error {
	if e := os.MkdirAll(filepath.Dir(path), 0755); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".shortcut-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if e = f.Chmod(mode); e != nil {
		return e
	}
	if _, e = f.Write(b); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func (s Shortcut) Create(loc Locations, menu, desktop bool, icon []byte) ([]ShortcutResult, error) {
	if !menu && !desktop {
		return nil, fmt.Errorf("请至少选择一个快捷方式位置")
	}
	name, e := s.Filename()
	if e != nil {
		return nil, e
	}
	iconPath := filepath.Join(loc.Icons, s.Game+".jpg")
	if e = atomicBytes(iconPath, icon, 0644); e != nil {
		return nil, e
	}
	contents, e := s.Contents(iconPath)
	if e != nil {
		return nil, e
	}
	id, _ := s.identity()
	marker := "X-Hoyo-Center-Shortcut=" + id
	targets := []struct {
		dir  string
		mode os.FileMode
	}{}
	if menu {
		targets = append(targets, struct {
			dir  string
			mode os.FileMode
		}{loc.Applications, 0644})
	}
	if desktop {
		if loc.Desktop == "" {
			return nil, fmt.Errorf("桌面目录未配置或不存在")
		}
		targets = append(targets, struct {
			dir  string
			mode os.FileMode
		}{loc.Desktop, 0755})
	}
	out := []ShortcutResult{}
	for _, t := range targets {
		p := filepath.Join(t.dir, name)
		e := func() error {
			b, e := os.ReadFile(p)
			if e == nil {
				found := false
				for _, l := range strings.Split(string(b), "\n") {
					if l == marker {
						found = true
					}
				}
				if !found {
					return fmt.Errorf("目标不是本工具生成的快捷方式，未覆盖")
				}
			} else if !os.IsNotExist(e) {
				return e
			}
			return atomicBytes(p, []byte(contents), t.mode)
		}()
		out = append(out, ShortcutResult{p, e})
	}
	return out, nil
}
