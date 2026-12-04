package launch

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type LutrisEntry struct {
	Path       string
	Name       string
	Tool       string
	Prefix     string
	Executable string
	Error      *string
}

func sortedKeys(m map[string]any) []string {
	a := make([]string, 0, len(m))
	for k := range m {
		a = append(a, k)
	}
	sort.Strings(a)
	return a
}
func DiscoverLutris() []LutrisEntry { return DiscoverLutrisAt(lutrisRoots()) }
func DiscoverLutrisAt(input []string) []LutrisEntry {
	roots := []string{}
	rootSeen := map[string]bool{}
	for _, r := range input {
		c, e := canonical(r)
		if e == nil && !rootSeen[c] {
			rootSeen[c] = true
			roots = append(roots, c)
		}
	}
	entries := []LutrisEntry{}
	seen := map[string]bool{}
	key := func(p string) string {
		c, e := canonical(p)
		if e == nil {
			return c
		}
		return p
	}
	flatpak := func(p string) bool {
		for _, s := range strings.Split(filepath.Clean(p), string(filepath.Separator)) {
			if s == "net.lutris.Lutris" {
				return true
			}
		}
		return false
	}
	for _, root := range roots {
		db, e := openDB(filepath.Join(root, "pga.db"), true)
		if e != nil {
			continue
		}
		rows, e := db.query(`SELECT name,configpath,runner,rowid FROM games`)
		db.close()
		if e != nil {
			continue
		}
		for _, r := range rows {
			name, config, runner := r[0], r[1], r[2]
			if config == "" {
				msg := "Lutris 记录没有配置路径，暂不能导入"
				entries = append(entries, LutrisEntry{Path: filepath.Join(root, "pga.db#record-"+r[3]), Name: name, Tool: runner, Error: &msg})
				continue
			}
			if filepath.Ext(config) == "" {
				config += ".yml"
			}
			p := config
			if !filepath.IsAbs(config) {
				p = filepath.Join(root, "games", config)
				if !isFile(p) {
					for _, pair := range roots {
						if flatpak(pair) == flatpak(root) {
							candidate := filepath.Join(pair, "games", config)
							if isFile(candidate) {
								p = candidate
								break
							}
						}
					}
				}
			}
			k := key(p)
			if seen[k] {
				continue
			}
			seen[k] = true
			entry := readLutrisEntry(p)
			if name != "" {
				entry.Name = name
			}
			if runner != "" && runner != "wine" {
				msg := "暂不支持 Lutris 运行器：" + runner
				entry.Error = &msg
			}
			entries = append(entries, entry)
		}
	}
	for _, r := range roots {
		files, _ := os.ReadDir(filepath.Join(r, "games"))
		for _, f := range files {
			ext := filepath.Ext(f.Name())
			if ext != ".yml" && ext != ".yaml" {
				continue
			}
			p := filepath.Join(r, "games", f.Name())
			if !isFile(p) {
				continue
			}
			k := key(p)
			if seen[k] {
				continue
			}
			seen[k] = true
			entries = append(entries, readLutrisEntry(p))
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if strings.ToLower(a.Name) != strings.ToLower(b.Name) {
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		}
		return a.Path < b.Path
	})
	return entries
}
func readLutrisEntry(p string) LutrisEntry {
	entry := LutrisEntry{Path: p, Name: strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))}
	setErr := func(s string) { entry.Error = &s }
	if !isFile(p) {
		setErr("Lutris 有此记录，但配置文件缺失，暂不能导入")
		return entry
	}
	v, _, e := effectiveConfig(p)
	if e != nil {
		setErr(fmt.Sprintf("配置无法读取：%v", e))
		return entry
	}
	entry.Tool = str(v, "wine", "version")
	if entry.Tool == "" {
		entry.Tool = "system"
	}
	entry.Prefix = str(v, "game", "prefix")
	entry.Executable = str(v, "game", "exe")
	entry.Name = lutrisName(v, p, entry.Executable)
	if r, ok := v["runner"].(string); ok && r != "wine" {
		setErr("暂不支持 Lutris 运行器：" + r)
	} else if section(v, "game") == nil {
		setErr("没有可导入的游戏配置")
	}
	return entry
}
func lutrisName(v map[string]any, p, exe string) string {
	if name, ok := v["name"].(string); ok && strings.TrimSpace(name) != "" {
		return name
	}
	switch strings.ToLower(filepath.Base(exe)) {
	case "zenlesszonezero.exe":
		return "绝区零"
	case "starrail.exe":
		return "崩坏：星穹铁道"
	case "yuanshen.exe", "genshinimpact.exe":
		return "原神"
	case "bh3.exe", "bh3oversea.exe":
		return "崩坏3"
	case "petitplanet.exe":
		return "星布谷地"
	}
	stem := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	switch strings.ToLower(strings.SplitN(stem, "-", 2)[0]) {
	case "zzz", "nap":
		return "绝区零"
	case "hsr", "hkrpg":
		return "崩坏：星穹铁道"
	case "ys", "genshin", "yuanshen", "hk4e":
		return "原神"
	case "bh3":
		return "崩坏3"
	case "hyg", "petitplanet":
		return "星布谷地"
	}
	return stem
}
