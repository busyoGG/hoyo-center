package desktop

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

var fontOnce sync.Once
var desktopFont string

// systemFont respects desktop settings and the user's fontconfig aliases;
// resolution happens before entering the render loop, never once per frame.
func systemFont() string {
	fontOnce.Do(func() {
		desktopFont = "sans-serif"
		if runtime.GOOS != "linux" {
			desktopFont = ""
			return
		}
		base, _ := os.UserConfigDir()
		read := func(file, section, key string) string {
			b, _ := os.ReadFile(filepath.Join(base, file))
			active := false
			for _, line := range strings.Split(string(b), "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "[") {
					active = line == "["+section+"]"
				} else if active {
					k, v, ok := strings.Cut(line, "=")
					if ok && strings.TrimSpace(k) == key {
						return strings.TrimSpace(v)
					}
				}
			}
			return ""
		}
		gtk := func() string {
			for _, f := range []string{"gtk-4.0/settings.ini", "gtk-3.0/settings.ini"} {
				if v := read(f, "Settings", "gtk-font-name"); v != "" {
					return v
				}
			}
			return ""
		}
		kde := func() string { return read("kdeglobals", "General", "font") }
		gnome := func() string {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			b, err := exec.CommandContext(ctx, "gsettings", "get", "org.gnome.desktop.interface", "font-name").Output()
			if err != nil {
				return ""
			}
			return strings.Trim(strings.TrimSpace(string(b)), "'")
		}
		order := []func() string{gtk, gnome, kde}
		desktop := strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP"))
		if strings.Contains(desktop, "kde") {
			order = []func() string{kde, gtk, gnome}
		} else if strings.Contains(desktop, "gnome") {
			order = []func() string{gnome, gtk, kde}
		}
		for _, detect := range order {
			if v := detect(); v != "" {
				desktopFont = fontFamily(v)
				break
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if b, err := exec.CommandContext(ctx, "fc-match", "-f", "%{family[0]}", desktopFont).Output(); err == nil && strings.TrimSpace(string(b)) != "" {
			desktopFont = strings.TrimSpace(string(b))
		}
	})
	return desktopFont
}
func fontFamily(description string) string {
	first, _, _ := strings.Cut(description, ",")
	parts := strings.Fields(first)
	if len(parts) > 0 {
		last := parts[len(parts)-1]
		numeric := true
		for _, r := range last {
			if (r < '0' || r > '9') && r != '.' {
				numeric = false
			}
		}
		if numeric {
			parts = parts[:len(parts)-1]
		}
	}
	name := strings.Join(parts, " ")
	switch strings.ToLower(name) {
	case "sans", "sans serif", "sans-serif", "":
		return "sans-serif"
	}
	return name
}
