package shader

import (
	"context"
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

const computeBackend = "d3d12-compute-v1"

// Manifest bytes, source evidence, root keys and code hashes identify this subset.
func computeArchive(root string) ([]string, map[string]string, string, error) {
	blob, err := os.ReadFile(filepath.Join(root, "roots.json"))
	if err != nil {
		return nil, nil, "", err
	}
	var manifest struct {
		Programs []struct {
			SHA256  string `json:"sha256"`
			Counts  []int  `json:"counts"`
			RootKey string `json:"root_key_hex"`
			RS      string `json:"rs"`
		} `json:"programs"`
		Roots    map[string]string `json:"roots"`
		Admitted int               `json:"admitted"`
	}
	if err = json.Unmarshal(blob, &manifest); err != nil {
		return nil, nil, "", err
	}
	if len(manifest.Programs) == 0 || manifest.Admitted != len(manifest.Programs) {
		return nil, nil, "", fmt.Errorf("无效计算 PSO 清单")
	}
	files := map[string]string{}
	var lines []string
	for hash, ext := range manifest.Roots {
		if !hashPattern.MatchString(hash) || ext != ".rs" {
			return nil, nil, "", fmt.Errorf("无效根签名登记："+"%s", hash)
		}
		path := filepath.Join(root, "dxbc", hash+ext)
		code, e := os.ReadFile(path)
		if e != nil {
			return nil, nil, "", e
		}
		sum := sha256.Sum256(code)
		if hex.EncodeToString(sum[:]) != hash {
			return nil, nil, "", fmt.Errorf("根签名哈希不匹配：%s", path)
		}
		files[hash] = path
	}
	for _, p := range manifest.Programs {
		if !hashPattern.MatchString(p.SHA256) || (p.RS == "" && len(p.Counts) != 4) {
			return nil, nil, "", fmt.Errorf("无效计算程序或绑定计数")
		}
		if p.RS != "" {
			if _, ok := manifest.Roots[strings.TrimSuffix(strings.TrimPrefix(p.RS, "dxbc/"), ".rs")]; !ok || !strings.HasPrefix(p.RS, "dxbc/") || !strings.HasSuffix(p.RS, ".rs") {
				return nil, nil, "", fmt.Errorf("计算程序引用了未登记的根签名：%s", p.RS)
			}
		}
		key := make([]byte, 52)
		for i, offset := range []int{24, 30, 36, 48} {
			if p.RS != "" {
				break
			}
			limit := 255
			if i == 3 {
				limit = 63
			}
			if p.Counts[i] < 0 || p.Counts[i] > limit {
				return nil, nil, "", fmt.Errorf("计算资源绑定超出已核对范围")
			}
			key[offset] = byte(p.Counts[i])
		}
		if p.RS == "" {
			key[48] |= 0x40
			if hex.EncodeToString(key) != p.RootKey {
				return nil, nil, "", fmt.Errorf("根签名键与绑定计数不符")
			}
		}
		if _, exists := files[p.SHA256]; exists {
			return nil, nil, "", fmt.Errorf("重复计算程序")
		}
		path := filepath.Join(root, "dxbc", p.SHA256+".dxbc")
		st, e := os.Lstat(path)
		if e != nil {
			return nil, nil, "", e
		}
		if !st.Mode().IsRegular() {
			return nil, nil, "", fmt.Errorf("计算程序必须为普通文件")
		}
		code, e := os.ReadFile(path)
		if e != nil {
			return nil, nil, "", e
		}
		sum := sha256.Sum256(code)
		if hex.EncodeToString(sum[:]) != p.SHA256 {
			return nil, nil, "", fmt.Errorf("计算程序哈希不匹配：%s", path)
		}
		stage, e := bytecodeStage(code, true)
		if e != nil || stage != "cs" {
			return nil, nil, "", fmt.Errorf("无效计算字节码：%s (%v)", path, e)
		}
		files[p.SHA256] = path
		if p.RS != "" {
			lines = append(lines, fmt.Sprintf("rs=%s dxbc/%s.dxbc", p.RS, p.SHA256))
		} else {
			lines = append(lines, fmt.Sprintf("root=%d,%d,%d,%d dxbc/%s.dxbc", p.Counts[0], p.Counts[1], p.Counts[2], p.Counts[3], p.SHA256))
		}
	}
	sort.Strings(lines)
	list, e := os.ReadFile(filepath.Join(root, "list.txt"))
	if e != nil {
		return nil, nil, "", e
	}
	actualLines := strings.FieldsFunc(string(list), func(r rune) bool { return r == 10 || r == 13 })
	sort.Strings(actualLines)
	if len(actualLines) != len(lines) {
		return nil, nil, "", fmt.Errorf("计算批次数量与 roots.json 不符")
	}
	for i, line := range lines {
		if actualLines[i] != line {
			return nil, nil, "", fmt.Errorf("计算批次与 roots.json 不一致")
		}
	}
	h := sha256.New()
	h.Write(blob)
	h.Write([]byte{0})
	for _, line := range lines {
		fmt.Fprintln(h, line)
	}
	return lines, files, hex.EncodeToString(h.Sum(nil)), nil
}

func normalizeCompute(o Options) (Options, Identity, []string, map[string]string, error) {
	var id Identity
	for _, p := range []*string{&o.Archive, &o.Probe, &o.Tool, &o.CacheRoot, &o.DataRoot} {
		v, e := filepath.Abs(*p)
		if e != nil {
			return o, id, nil, nil, e
		}
		*p = v
	}
	lines, files, hash, e := computeArchive(o.Archive)
	if e != nil {
		return o, id, nil, nil, e
	}
	if !regexp.MustCompile("^[0-9]+([.][0-9]+){1,3}$").MatchString(o.GameVersion) {
		return o, id, nil, nil, fmt.Errorf("需要明确归档对应的游戏版本")
	}
	id = Identity{Game: o.Game, Version: 3, Backend: computeBackend, GameVersion: o.GameVersion, ArchiveSHA256: hash, Tool: o.Tool, Driver: o.Driver}
	paths := []string{filepath.Join(o.Tool, "files/bin/wine"), filepath.Join(o.Tool, "files/lib/wine/vkd3d-proton/x86_64-windows/d3d12.dll"), filepath.Join(o.Tool, "files/lib/wine/vkd3d-proton/x86_64-windows/d3d12core.dll"), filepath.Join(o.Tool, "files/lib/wine/dxvk/x86_64-windows/dxgi.dll"), o.Probe}
	targets := []*string{&id.WineSHA256, &id.D3D12SHA256, &id.D3D12CoreSHA256, &id.DXGISHA256, &id.ProbeSHA256}
	for i, p := range paths {
		*targets[i], e = digest(p)
		if e != nil {
			return o, id, nil, nil, e
		}
	}
	if id.Driver == "" {
		return o, id, nil, nil, fmt.Errorf("缺少 GPU／驱动身份")
	}
	return o, id, lines, files, nil
}

func taskToolFiles(o Options, id Identity) map[string]string {
	files := map[string]string{filepath.Join(o.Tool, "files/lib/wine/dxvk/x86_64-windows/dxgi.dll"): "dxgi.dll"}
	if id.Backend == graphicsBackend {
		files[o.Probe] = "compile_graphics.exe"
		for _, name := range []string{"d3d12.dll", "d3d12core.dll"} {
			files[filepath.Join(o.Tool, "files/lib/wine/vkd3d-proton/x86_64-windows", name)] = name
		}
	} else if id.Backend == computeBackend {
		files[o.Probe] = "compile_compute.exe"
		for _, name := range []string{"d3d12.dll", "d3d12core.dll"} {
			files[filepath.Join(o.Tool, "files/lib/wine/vkd3d-proton/x86_64-windows", name)] = name
		}
	} else {
		files[o.Probe] = "compile_pairs.exe"
		files[filepath.Join(o.Tool, "files/lib/wine/dxvk/x86_64-windows/d3d11.dll")] = "d3d11.dll"
	}
	return files
}

func checkTaskStages(ctx context.Context, id Identity, lines []string, files map[string]string) (ArchiveCheck, error) {
	if id.Backend == graphicsBackend {
		return ArchiveCheck{Lines: len(lines), Files: len(files), SHA256: id.ArchiveSHA256, Stages: graphicsStages(lines)}, ctx.Err()
	}
	if id.Backend != computeBackend {
		return checkArchiveStages(ctx, lines, files)
	}
	return ArchiveCheck{Lines: len(lines), Files: len(files), SHA256: id.ArchiveSHA256, Stages: map[string]int{"cs": len(files)}}, ctx.Err()
}
