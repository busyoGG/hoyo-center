package shader

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const graphicsBackend = "d3d12-graphics-v1"

// graphicsManifest is written by build_graphics_archive.py from a read-only
// runtime capture. Skipped states are counts, not omissions: they must add up
// to the captured-but-unemitted pipelines, so uncovered work stays visible.
type graphicsManifest struct {
	Version        int               `json:"version"`
	Backend        string            `json:"backend"`
	CaptureSHA256  string            `json:"capture_sha256"`
	CapturedStates int               `json:"captured_states"`
	Emitted        int               `json:"emitted"`
	Skipped        map[string]int    `json:"skipped"`
	Code           map[string]string `json:"code"`
	Roots          map[string]string `json:"roots,omitempty"`
	LinesSHA256    string            `json:"lines_sha256"`
}

var graphicsLineRE = regexp.MustCompile(`^[a-z]+=[^;]*;`)

func graphicsArchive(root string) ([]string, map[string]string, string, error) {
	blob, err := os.ReadFile(filepath.Join(root, "graphics.json"))
	if err != nil {
		return nil, nil, "", err
	}
	var m graphicsManifest
	if err = json.Unmarshal(blob, &m); err != nil {
		return nil, nil, "", err
	}
	if m.Version != 1 || m.Backend != graphicsBackend {
		return nil, nil, "", fmt.Errorf("无效图形 PSO 清单版本或后端")
	}
	if !hashPattern.MatchString(m.CaptureSHA256) {
		return nil, nil, "", fmt.Errorf("缺少抓取记录哈希")
	}
	if m.Emitted <= 0 || m.CapturedStates < m.Emitted || len(m.Code) == 0 {
		return nil, nil, "", fmt.Errorf("无效图形 PSO 清单计数")
	}
	covered := 0
	for reason, count := range m.Skipped {
		if strings.TrimSpace(reason) == "" || count < 0 {
			return nil, nil, "", fmt.Errorf("无效未覆盖项记录")
		}
		covered += count
	}
	if covered != m.CapturedStates-m.Emitted {
		return nil, nil, "", fmt.Errorf("未覆盖项数量与抓取状态不符")
	}
	for hash, ext := range m.Code {
		if !hashPattern.MatchString(hash) || (ext != ".dxil" && ext != ".dxbc") {
			return nil, nil, "", fmt.Errorf("无效图形程序登记：%s", hash)
		}
	}
	for hash, ext := range m.Roots {
		if !hashPattern.MatchString(hash) || ext != ".rs" {
			return nil, nil, "", fmt.Errorf("无效根签名登记：%s", hash)
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "graphics.txt"))
	if err != nil {
		return nil, nil, "", err
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != m.LinesSHA256 {
		return nil, nil, "", fmt.Errorf("图形 PSO 清单行内容与登记不符")
	}
	var lines []string
	used := map[string]bool{}
	usedRoots := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !graphicsLineRE.MatchString(line) {
			return nil, nil, "", fmt.Errorf("无效图形管线描述：%s", line)
		}
		fields := map[string]string{}
		for _, item := range strings.Split(line, ";") {
			if item == "" {
				continue
			}
			k, v, ok := strings.Cut(item, "=")
			if !ok {
				return nil, nil, "", fmt.Errorf("无效图形管线字段：%s", item)
			}
			if _, dup := fields[k]; dup {
				return nil, nil, "", fmt.Errorf("重复图形管线字段：%s", k)
			}
			fields[k] = v
		}
		if _, ok := fields["rt"]; !ok {
			return nil, nil, "", fmt.Errorf("图形管线缺少附件格式")
		}
		rsPath, hasRS := fields["rs"]
		if _, ok := fields["root"]; !ok && !hasRS {
			return nil, nil, "", fmt.Errorf("图形管线缺少根签名规格")
		}
		if hasRS {
			if _, ok := fields["root"]; ok {
				return nil, nil, "", fmt.Errorf("图形管线同时给了两种根签名：%s", line)
			}
			hash, ext, ok := strings.Cut(rsPath, ".")
			if !ok || !strings.HasPrefix(hash, "dxbc/") || ext != "rs" {
				return nil, nil, "", fmt.Errorf("图形管线根签名路径无效：%s", rsPath)
			}
			hash = strings.TrimPrefix(hash, "dxbc/")
			if registered, found := m.Roots[hash]; !found || registered != ".rs" {
				return nil, nil, "", fmt.Errorf("图形管线根签名未登记：%s", rsPath)
			}
			usedRoots[hash] = true
		}
		stages := 0
		for _, stage := range []string{"vs", "ps", "gs"} {
			path, ok := fields[stage]
			if !ok {
				continue
			}
			stages++
			hash, ext, ok := strings.Cut(path, ".")
			if !ok || !strings.HasPrefix(hash, "dxbc/") {
				return nil, nil, "", fmt.Errorf("图形管线程序路径无效：%s", path)
			}
			hash = strings.TrimPrefix(hash, "dxbc/")
			if registered, found := m.Code[hash]; !found || registered != "."+ext {
				return nil, nil, "", fmt.Errorf("图形管线程序未登记：%s", path)
			}
			used[hash] = true
		}
		if stages == 0 {
			return nil, nil, "", fmt.Errorf("图形管线没有着色器阶段：%s", line)
		}
		lines = append(lines, line)
	}
	if len(lines) != m.Emitted {
		return nil, nil, "", fmt.Errorf("图形管线数量与清单不符")
	}
	if len(used) != len(m.Code) {
		return nil, nil, "", fmt.Errorf("图形程序登记与引用不一致")
	}
	if len(usedRoots) != len(m.Roots) {
		return nil, nil, "", fmt.Errorf("根签名登记与引用不一致")
	}
	if len(m.Roots) > 0 && len(usedRoots) == 0 {
		return nil, nil, "", fmt.Errorf("图形归档缺少根签名引用")
	}
	sort.Strings(lines)
	files := map[string]string{}
	for hash, ext := range m.Code {
		path := filepath.Join(root, "dxbc", hash+ext)
		st, e := os.Lstat(path)
		if e != nil {
			return nil, nil, "", e
		}
		if !st.Mode().IsRegular() {
			return nil, nil, "", fmt.Errorf("图形程序必须为普通文件：%s", path)
		}
		code, e := os.ReadFile(path)
		if e != nil {
			return nil, nil, "", e
		}
		got := sha256.Sum256(code)
		if hex.EncodeToString(got[:]) != hash {
			return nil, nil, "", fmt.Errorf("图形程序哈希不匹配：%s", path)
		}
		stage, e := bytecodeStage(code, true)
		if e != nil || (stage != "vs" && stage != "ps" && stage != "gs") {
			return nil, nil, "", fmt.Errorf("无效图形字节码：%s (%v)", path, e)
		}
		files[hash] = path
	}
	for hash := range m.Roots {
		path := filepath.Join(root, "dxbc", hash+".rs")
		st, e := os.Lstat(path)
		if e != nil {
			return nil, nil, "", e
		}
		if !st.Mode().IsRegular() {
			return nil, nil, "", fmt.Errorf("根签名必须为普通文件：%s", path)
		}
		code, e := os.ReadFile(path)
		if e != nil {
			return nil, nil, "", e
		}
		got := sha256.Sum256(code)
		if hex.EncodeToString(got[:]) != hash {
			return nil, nil, "", fmt.Errorf("根签名哈希不匹配：%s", path)
		}
		files[hash] = path
	}

	h := sha256.New()
	h.Write(blob)
	h.Write([]byte{0})
	for _, line := range lines {
		fmt.Fprintln(h, line)
	}
	return lines, files, hex.EncodeToString(h.Sum(nil)), nil
}

func normalizeGraphics(o Options) (Options, Identity, []string, map[string]string, error) {
	var id Identity
	var e error
	for _, p := range []*string{&o.Archive, &o.Probe, &o.Tool, &o.CacheRoot, &o.DataRoot} {
		if *p, e = filepath.Abs(*p); e != nil {
			return o, id, nil, nil, e
		}
	}
	lines, files, hash, e := graphicsArchive(o.Archive)
	if e != nil {
		return o, id, nil, nil, e
	}
	if !regexp.MustCompile(`^[0-9]+([.][0-9]+){1,3}$`).MatchString(o.GameVersion) {
		return o, id, nil, nil, fmt.Errorf("需要明确归档对应的游戏版本")
	}
	if id.Driver == "" {
		id = Identity{Game: o.Game, Version: 3, Backend: graphicsBackend, GameVersion: o.GameVersion, ArchiveSHA256: hash, Tool: o.Tool, Driver: o.Driver}
	}
	paths := []string{filepath.Join(o.Tool, "files/bin/wine"), filepath.Join(o.Tool, "files/lib/wine/vkd3d-proton/x86_64-windows/d3d12.dll"), filepath.Join(o.Tool, "files/lib/wine/vkd3d-proton/x86_64-windows/d3d12core.dll"), filepath.Join(o.Tool, "files/lib/wine/dxvk/x86_64-windows/dxgi.dll"), o.Probe}
	targets := []*string{&id.WineSHA256, &id.D3D12SHA256, &id.D3D12CoreSHA256, &id.DXGISHA256, &id.ProbeSHA256}
	for i, p := range paths {
		if *targets[i], e = digest(p); e != nil {
			return o, id, nil, nil, e
		}
	}
	if id.Driver == "" {
		return o, id, nil, nil, fmt.Errorf("缺少 GPU／驱动身份")
	}
	return o, id, lines, files, nil
}

// graphicsStages counts pipelines per stage for the archive summary.
func graphicsStages(lines []string) map[string]int {
	stages := map[string]int{}
	for _, line := range lines {
		for _, stage := range []string{"vs", "ps", "gs"} {
			if strings.HasPrefix(line, stage+"=") || strings.Contains(line, ";"+stage+"=") {
				stages[stage]++
			}
		}
	}
	return stages
}
