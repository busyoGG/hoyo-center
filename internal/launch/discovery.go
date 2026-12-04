package launch

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

type Tool struct {
	Name   string
	Path   string
	Runner Runner
}

func DiscoverUmu() string {
	h, _ := os.UserHomeDir()
	return UmuAt(FindTool("umu-run"), []string{filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "lutris/runtime/umu"), filepath.Join(h, ".var/app/net.lutris.Lutris/data/lutris/runtime/umu"), "/usr/local/share/umu", "/usr/share/umu", "/opt/umu"})
}
func UmuAt(pathEntry string, dirs []string) string {
	if pathEntry != "" {
		return pathEntry
	}
	for _, d := range dirs {
		p := filepath.Join(d, "umu-run")
		if IsExecutable(p) {
			return p
		}
	}
	return ""
}
func DiscoverTools() []Tool {
	h, _ := os.UserHomeDir()
	data := append([]string{xdg("XDG_DATA_HOME", ".local/share")}, filepath.SplitList(os.Getenv("XDG_DATA_DIRS"))...)
	if os.Getenv("XDG_DATA_DIRS") == "" {
		data = append(data, "/usr/local/share", "/usr/share")
	}
	roots := []string{filepath.Join(h, ".steam/root"), filepath.Join(h, ".steam/steam"), filepath.Join(h, ".var/app/com.valvesoftware.Steam/data/Steam")}
	loc := []string{}
	for _, d := range data {
		roots = append(roots, filepath.Join(d, "Steam"), filepath.Join(d, "steam"))
		for _, s := range []string{"lutris/runners/wine", "lutris/runners/proton", "umu/compatibilitytools", "umu/compatibilitytools.d"} {
			loc = append(loc, filepath.Join(d, s))
		}
	}
	for _, s := range []string{".var/app/net.lutris.Lutris/data/lutris/runners/wine", ".var/app/net.lutris.Lutris/data/lutris/runners/proton", ".var/app/com.heroicgameslauncher.hgl/config/heroic/tools/proton"} {
		loc = append(loc, filepath.Join(h, s))
	}
	loc = append(loc, filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "heroic/tools/proton"))
	return DiscoverAt(roots, loc, FindTool("wine"))
}
func DiscoverAt(steamRoots, extra []string, wine string) []Tool {
	tools := []Tool{}
	seen := map[string]bool{}
	add := func(name, p string, r Runner) {
		c, e := canonical(p)
		if e == nil && !seen[c] {
			seen[c] = true
			tools = append(tools, Tool{name, c, r})
		}
	}
	if wine != "" {
		add("系统 Wine", wine, Wine)
	}
	locations := append([]string{}, extra...)
	rs := map[string]bool{}
	for _, r := range steamRoots {
		r, e := canonical(r)
		if e != nil || rs[r] {
			continue
		}
		rs[r] = true
		locations = append(locations, filepath.Join(r, "compatibilitytools.d"), filepath.Join(r, "steamapps/common"))
		for _, f := range []string{"steamapps/libraryfolders.vdf", "config/libraryfolders.vdf"} {
			b, e := os.ReadFile(filepath.Join(r, f))
			if e == nil {
				for _, l := range LibraryPaths(string(b)) {
					locations = append(locations, filepath.Join(l, "steamapps/common"), filepath.Join(l, "compatibilitytools.d"))
				}
			}
		}
	}
	ls := map[string]bool{}
	for _, l := range locations {
		l, e := canonical(l)
		if e != nil || ls[l] {
			continue
		}
		ls[l] = true
		entries, _ := os.ReadDir(l)
		for _, ent := range entries {
			p := filepath.Join(l, ent.Name())
			if isFile(filepath.Join(p, "proton")) {
				add(ent.Name(), p, Proton)
			} else if IsExecutable(filepath.Join(p, "bin/wine")) {
				add(ent.Name(), filepath.Join(p, "bin/wine"), Wine)
			}
		}
	}
	sort.Slice(tools, func(i, j int) bool {
		a, b := tools[i], tools[j]
		if (a.Name == "系统 Wine") != (b.Name == "系统 Wine") {
			return a.Name == "系统 Wine"
		}
		if strings.ToLower(a.Name) != strings.ToLower(b.Name) {
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		}
		return a.Path < b.Path
	})
	return tools
}
func LibraryPaths(contents string) []string {
	t := []string{}
	r := []rune(contents)
	for i := 0; i < len(r); {
		c := r[i]
		i++
		switch {
		case unicode.IsSpace(c):
		case c == '/' && i < len(r) && r[i] == '/':
			for i < len(r) && r[i] != '\n' {
				i++
			}
		case c == '{' || c == '}':
			t = append(t, string(c))
		case c == '"':
			var b strings.Builder
			for i < len(r) {
				c = r[i]
				i++
				if c == '"' {
					break
				}
				if c == '\\' && i < len(r) {
					c = r[i]
					i++
				}
				b.WriteRune(c)
			}
			t = append(t, b.String())
		default:
			start := i - 1
			for i < len(r) && !unicode.IsSpace(r[i]) && r[i] != '{' && r[i] != '}' {
				i++
			}
			t = append(t, string(r[start:i]))
		}
	}
	stack := []string{}
	out := []string{}
	numeric := func(s string) bool {
		if s == "" {
			return false
		}
		for _, c := range s {
			if c < '0' || c > '9' {
				return false
			}
		}
		return true
	}
	for i := 0; i < len(t); {
		if t[i] == "}" {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			i++
			continue
		}
		if i+1 >= len(t) {
			break
		}
		k, v := t[i], t[i+1]
		i += 2
		if v == "{" {
			stack = append(stack, k)
			continue
		}
		if len(stack) > 0 && strings.EqualFold(stack[0], "libraryfolders") && ((len(stack) == 2 && numeric(stack[1]) && strings.EqualFold(k, "path")) || (len(stack) == 1 && numeric(k))) {
			if filepath.IsAbs(v) {
				out = append(out, v)
			}
		}
	}
	return out
}

// SplitWords implements shell quoting, not shell expansion or execution.
func SplitWords(s string) ([]string, error) {
	a := []string{}
	var b strings.Builder
	quote := rune(0)
	started := false
	r := []rune(s)
	for i := 0; i < len(r); i++ {
		c := r[i]
		if quote == '\'' {
			if c == '\'' {
				quote = 0
			} else {
				b.WriteRune(c)
			}
			continue
		}
		if c == '\\' {
			if i+1 >= len(r) {
				return nil, fmt.Errorf("末尾转义")
			}
			i++
			if quote == '"' && r[i] != '"' && r[i] != '\\' && r[i] != '$' && r[i] != '`' && r[i] != '\n' {
				b.WriteRune('\\')
			}
			if r[i] != '\n' {
				b.WriteRune(r[i])
				started = true
			}
			continue
		}
		if quote == '"' {
			if c == '"' {
				quote = 0
			} else {
				b.WriteRune(c)
			}
			continue
		}
		switch {
		case c == '\'' || c == '"':
			quote = c
			started = true
		case unicode.IsSpace(c):
			if started {
				a = append(a, b.String())
				b.Reset()
				started = false
			}
		default:
			b.WriteRune(c)
			started = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("未闭合引号")
	}
	if started {
		a = append(a, b.String())
	}
	return a, nil
}
