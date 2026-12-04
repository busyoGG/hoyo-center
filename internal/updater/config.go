package updater

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	Root, Work, Spool, Temporary, Full, GamesFile string
	Region, SophonRegion                          string
	Threads                                       int
	Backup                                        bool
}

var gameInfo = [][4]string{
	{"hk4e", "原神", "Genshin Impact Game", "YuanShen.exe"},
	{"hkrpg", "崩坏：星穹铁道", "Star Rail Game", "StarRail.exe"},
	{"nap", "绝区零", "ZenlessZoneZero Game", "ZenlessZoneZero.exe"},
	{"bh3", "崩坏3", "Honkai Impact 3rd Game", "BH3.exe"},
	{"hyg", "星布谷地", "PetitPlanet Game", "PetitPlanet.exe"},
}

func info(code string) ([4]string, error) {
	for _, g := range gameInfo {
		if g[0] == code {
			return g, nil
		}
	}
	return [4]string{}, fmt.Errorf("游戏代码不存在")
}
func loadConfig(root string) (Config, error) {
	var c Config
	root, e := filepath.Abs(root)
	if e != nil {
		return c, e
	}
	root, e = filepath.EvalSymlinks(root)
	if e != nil {
		return c, e
	}
	m, e := os.Stat(root)
	if e != nil {
		return c, e
	}
	if !m.IsDir() {
		return c, fmt.Errorf("根路径不是目录")
	}
	v := map[string]any{}
	if exists(filepath.Join(root, "config.json")) {
		if e = readJSON(filepath.Join(root, "config.json"), &v); e != nil {
			return c, e
		}
	}
	resolve := func(key, def string) string {
		s, ok := v[key].(string)
		if !ok {
			s = def
		}
		if filepath.IsAbs(s) {
			return s
		}
		return filepath.Join(root, s)
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return c, e
	}
	cache := filepath.Join(home, ".cache/hoyo_center")
	if str(v["cacheDir"]) != "" {
		cache = resolve("cacheDir", "")
	}
	c = Config{Root: root, Work: resolve("workDir", "."), Spool: filepath.Join(cache, "chunks"), Temporary: filepath.Join(cache, "update-temp"), Full: filepath.Join(cache, "full"), Region: "cn", SophonRegion: "CNREL", Threads: 4, Backup: true}
	if _, ok := v["spoolDir"].(string); ok {
		c.Spool = resolve("spoolDir", "chunks")
	}
	if _, ok := v["tempUpdateDir"].(string); ok {
		c.Temporary = resolve("tempUpdateDir", "update-temp")
	}
	if _, ok := v["fullDir"].(string); ok {
		c.Full = resolve("fullDir", "full")
	}
	gf, ok := v["gamesFile"].(string)
	if !ok {
		gf = "games.json"
	}
	c.GamesFile = gf
	if !filepath.IsAbs(gf) {
		c.GamesFile = filepath.Join(c.Work, gf)
	}
	if s, ok := v["region"].(string); ok {
		c.Region = s
	}
	if s, ok := v["sophonRegion"].(string); ok {
		c.SophonRegion = s
	}
	if n, ok := v["threads"]; ok {
		c.Threads = int(number(n))
		if c.Threads < 1 {
			c.Threads = 1
		}
	}
	if b, ok := v["backupConfig"].(bool); ok {
		c.Backup = b
	}
	if !exists(c.GamesFile) {
		entries := []map[string]any{}
		for _, g := range gameInfo {
			entries = append(entries, map[string]any{"code": g[0], "name": g[1], "dir": "", "config": ""})
		}
		if e = atomicJSON(c.GamesFile, entries); e != nil {
			return c, e
		}
	}
	return c, nil
}
func (c Config) Entries() ([]map[string]any, error) {
	var v []map[string]any
	e := readJSON(c.GamesFile, &v)
	return v, e
}
func (c Config) Entry(code string) (map[string]any, error) {
	v, e := c.Entries()
	if e != nil {
		return nil, e
	}
	for _, g := range v {
		if str(g["code"]) == code {
			return g, nil
		}
	}
	return nil, fmt.Errorf("游戏代码不存在")
}
func (c Config) Resolve(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(c.Root, p)
}
func (c Config) Directory(code string) (string, error) {
	e, err := c.Entry(code)
	if err != nil {
		return "", err
	}
	s := str(e["dir"])
	if s == "" {
		return "", fmt.Errorf("请先选择安装位置")
	}
	return c.Resolve(s), nil
}
func (c Config) versionPath(code string) (string, error) {
	e, err := c.Entry(code)
	if err != nil {
		return "", err
	}
	if s := str(e["config"]); s != "" {
		return c.Resolve(s), nil
	}
	d, err := c.Directory(code)
	return filepath.Join(d, "config.ini"), err
}
func (c Config) Version(code string) (string, error) {
	p, e := c.versionPath(code)
	if e != nil {
		return "", e
	}
	return versionFile(p)
}
func installedVersion(p string) (string, error) { return versionFile(filepath.Join(p, "config.ini")) }
func versionFile(p string) (string, error) {
	b, e := os.ReadFile(p)
	if e != nil {
		return "", e
	}
	general := false
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			general = strings.EqualFold(line, "[General]")
		} else if general {
			key, v, ok := strings.Cut(line, "=")
			if ok && strings.EqualFold(strings.TrimSpace(key), "game_version") {
				v = strings.TrimSpace(v)
				good := true
				for _, part := range strings.Split(v, ".") {
					if part == "" {
						good = false
					}
					for _, c := range part {
						if c < '0' || c > '9' {
							good = false
						}
					}
				}
				if good {
					return v, nil
				}
			}
		}
	}
	return "", fmt.Errorf("config.ini 缺少有效游戏版本")
}
func (c Config) Games() ([]Game, error) {
	entries, e := c.Entries()
	if e != nil {
		return nil, e
	}
	games := []Game{}
	for _, v := range entries {
		code := str(v["code"])
		in, e := info(code)
		if e != nil {
			return nil, e
		}
		g := Game{Code: code, Name: in[1], Dir: str(v["dir"])}
		if n, ok := v["name"].(string); ok {
			g.Name = n
		}
		if g.Dir != "" {
			g.Version, _ = c.Version(code)
			if g.Version == "" {
				g.Error = "无法读取本地版本，请重新选择安装位置"
			}
		}
		support := c.Region == "cn" && (code == "hk4e" || code == "hyg")
		title := "暂不支持首次安装"
		if support {
			title = "可全新安装"
		}
		g.InstallSupport = &Availability{Available: support, Title: title, Reason: "保留现有完整安装支持范围；资源预下载不受影响"}
		games = append(games, g)
	}
	return games, nil
}
func writeVersionFile(p, version string) error {
	b, _ := os.ReadFile(p)
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(b) == 0 {
		lines = nil
	}
	start := -1
	for i, line := range lines {
		if strings.EqualFold(strings.TrimSpace(line), "[General]") {
			start = i
			break
		}
	}
	if start < 0 {
		lines = append(lines, "[General]", "game_version="+version)
	} else {
		end := len(lines)
		for i := start + 1; i < len(lines); i++ {
			if strings.HasPrefix(strings.TrimSpace(lines[i]), "[") {
				end = i
				break
			}
		}
		found := false
		for i := start + 1; i < end; i++ {
			k, _, ok := strings.Cut(lines[i], "=")
			if ok && strings.EqualFold(strings.TrimSpace(k), "game_version") {
				lines[i] = "game_version=" + version
				found = true
				break
			}
		}
		if !found {
			lines = append(lines, "")
			copy(lines[end+1:], lines[end:])
			lines[end] = "game_version=" + version
		}
	}
	r, e := openDirectory(filepath.Dir(p))
	if e != nil {
		return e
	}
	defer r.Close()
	return r.replace(filepath.Base(p), []byte(strings.Join(lines, "\n")+"\n"))
}
func (c Config) WriteVersion(code, version string) error {
	p, e := c.versionPath(code)
	if e != nil {
		return e
	}
	if c.Backup {
		b, e := os.ReadFile(p)
		if e != nil {
			return e
		}
		r, e := openDirectory(filepath.Dir(p))
		if e != nil {
			return e
		}
		e = r.replace(filepath.Base(p)+".bak", b)
		r.Close()
		if e != nil {
			return e
		}
	}
	return writeVersionFile(p, version)
}
func (c Config) Register(code, path string) error {
	entries, e := c.Entries()
	if e != nil {
		return e
	}
	found := false
	for _, entry := range entries {
		if str(entry["code"]) == code {
			entry["dir"] = path
			entry["config"] = filepath.Join(path, "config.ini")
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("游戏代码不存在")
	}
	if c.Backup && exists(c.GamesFile) {
		b, e := os.ReadFile(c.GamesFile)
		if e != nil {
			return e
		}
		r, e := openDirectory(filepath.Dir(c.GamesFile))
		if e != nil {
			return e
		}
		backupName := strings.TrimSuffix(filepath.Base(c.GamesFile), filepath.Ext(c.GamesFile)) + ".json.bak"
		e = r.replace(backupName, b)
		r.Close()
		if e != nil {
			return e
		}
	}
	return atomicJSON(c.GamesFile, entries)
}
func (c Config) Scope(code, version string) (string, error) {
	for _, s := range []string{code, version, c.SophonRegion} {
		if e := relative(s); e != nil {
			return "", e
		}
		if strings.Contains(s, "/") {
			return "", fmt.Errorf("缓存标识无效")
		}
	}
	return filepath.Join(c.Spool, code, version, c.SophonRegion), nil
}
func compareVersions(a, b string) int {
	aa, bb := strings.Split(a, "."), strings.Split(b, ".")
	n := len(aa)
	if len(bb) < n {
		n = len(bb)
	}
	for i := 0; i < n; i++ {
		x, _ := strconv.ParseUint(aa[i], 10, 64)
		y, _ := strconv.ParseUint(bb[i], 10, 64)
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	if len(aa) < len(bb) {
		return -1
	}
	if len(aa) > len(bb) {
		return 1
	}
	return 0
}
