package apppaths

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Prepare moves application data into the unified root. No legacy links remain.
// Conflicting files are never overwritten.
func Prepare(legacy string) (string, error) {
	root := Root()
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	// A completed migration makes the unified root authoritative.
	if _, err := os.Stat(Path("storage-migrated.json")); err == nil {
		return root, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	xdg := func(key, fallback string) string {
		if s := os.Getenv(key); s != "" {
			return s
		}
		return filepath.Join(home, fallback)
	}
	for _, pair := range [][2]string{
		{filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "hoyo-center"), Config()},
		{filepath.Join(xdg("XDG_STATE_HOME", ".local/state"), "hoyo-center"), State()},
		{filepath.Join(xdg("XDG_DATA_HOME", ".local/share"), "hoyo-center"), Data()},
		{filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "Hoyo Center"), Path("framework")},
		{filepath.Join(xdg("XDG_CACHE_HOME", ".cache"), "Hoyo Center"), Path("framework-cache")},
	} {
		if err := relocate(pair[0], pair[1]); err != nil {
			return "", err
		}
	}
	if legacy == "" {
		return root, nil
	}
	legacy, err = filepath.Abs(legacy)
	if err != nil {
		return "", err
	}
	if legacy == root {
		return root, nil
	}
	// Only migrate installations with actual updater data, never an arbitrary cwd.
	if _, err = os.Stat(filepath.Join(legacy, "config.json")); os.IsNotExist(err) {
		if _, err = os.Stat(filepath.Join(legacy, "games.json")); os.IsNotExist(err) {
			return root, nil
		}
	}
	work := legacy
	oldConfig := filepath.Join(legacy, "config.json")
	cfg := map[string]any{}
	if b, e := os.ReadFile(oldConfig); e == nil {
		if e = json.Unmarshal(b, &cfg); e != nil {
			return "", fmt.Errorf("读取旧配置：%w", e)
		}
		if s, ok := cfg["workDir"].(string); ok {
			work = resolve(legacy, s)
		}
	} else if !os.IsNotExist(e) {
		return "", e
	}
	games := filepath.Join(work, "games.json")
	if s, ok := cfg["gamesFile"].(string); ok {
		games = resolve(work, s)
	}
	// Move task data before changing config paths, so interrupted migrations retry.
	for _, name := range []string{"install-jobs", "task-results", "repair-plans", "logs", ".workflow"} {
		if err = relocate(filepath.Join(work, name), Path(name)); err != nil {
			return "", err
		}
	}
	cache := Path()
	if s, ok := cfg["cacheDir"].(string); ok {
		cache = resolve(legacy, s)
	}
	for _, entry := range []struct{ name, key string }{{"chunks", "spoolDir"}, {"update-temp", "tempUpdateDir"}, {"full", "fullDir"}} {
		src := filepath.Join(cache, entry.name)
		if s, ok := cfg[entry.key].(string); ok {
			src = resolve(legacy, s)
		}
		if err = relocate(src, Path(entry.name)); err != nil {
			return "", err
		}
	}
	if err = relocate(games, Path("games.json")); err != nil {
		return "", err
	}
	// Relative game locations were relative to the former work directory.
	if b, e := os.ReadFile(Path("games.json")); e == nil {
		var rows []map[string]any
		if e = json.Unmarshal(b, &rows); e != nil {
			return "", e
		}
		changed := false
		for _, r := range rows {
			for _, k := range []string{"dir", "config"} {
				if s, ok := r[k].(string); ok && s != "" && !filepath.IsAbs(s) {
					r[k] = resolve(work, s)
					changed = true
				}
			}
		}
		if changed {
			if e = saveJSON(Path("games.json"), rows); e != nil {
				return "", e
			}
		}
	}
	if err = relocate(oldConfig, Path("config.json")); err != nil {
		return "", err
	}
	cfg["workDir"], cfg["cacheDir"], cfg["gamesFile"] = ".", root, "games.json"
	cfg["spoolDir"], cfg["tempUpdateDir"], cfg["fullDir"] = Path("chunks"), Path("update-temp"), Path("full")
	if err = saveJSON(Path("config.json"), cfg); err != nil {
		return "", err
	}
	if err = saveJSON(Path("storage-migrated.json"), map[string]string{"source": legacy, "root": root}); err != nil {
		return "", err
	}
	return root, nil
}
func resolve(base, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(base, p)
}
func saveJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".migrate-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(b)
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func relocate(src, dst string) error {
	src, dst = filepath.Clean(src), filepath.Clean(dst)
	if src == dst {
		return nil
	}
	info, err := os.Lstat(src)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if target, e := os.Lstat(dst); e == nil {
		if info.IsDir() && target.IsDir() {
			entries, err := os.ReadDir(src)
			if err != nil {
				return err
			}
			for _, entry := range entries {
				if err = relocate(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())); err != nil {
					return err
				}
			}
			return os.Remove(src)
		}
		if info.Mode().IsRegular() && target.Mode().IsRegular() {
			a, ea := os.ReadFile(src)
			b, eb := os.ReadFile(dst)
			if ea == nil && eb == nil && bytes.Equal(a, b) {
				return os.Remove(src)
			}
		}
		return fmt.Errorf("迁移目标已有数据，未覆盖：%s → %s", src, dst)
	} else if !os.IsNotExist(e) {
		return e
	}
	if err = os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		return err
	}
	if err = os.Rename(src, dst); err != nil {
		return fmt.Errorf("迁移 %s → %s：%w", src, dst, err)
	}
	return nil
}
