package shader

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// A validated prior task can seed an expanded resource inventory. The source
// remains unchanged; every final input is still verified in a fresh process.
func seedColdLibrary(ctx context.Context, source, dir string, id Identity, lines []string) (map[string]bool, error) {
	b, err := os.ReadFile(filepath.Join(source, "ready.json"))
	if err != nil {
		return nil, err
	}
	var prior Result
	if err = json.Unmarshal(b, &prior); err != nil {
		return nil, err
	}
	if _, err = CheckPublished(source, prior.Identity); err != nil {
		return nil, err
	}
	old, current := prior.Identity, id
	old.ArchiveSHA256 = ""
	current.ArchiveSHA256 = ""
	if Key(old) != Key(current) || id.Backend != D3D11Backend {
		return nil, fmt.Errorf("增量种子必须是相同游戏、版本、驱动及工具的 DX11 已验证库")
	}
	target := map[string]bool{}
	for _, line := range lines {
		target[line] = true
	}
	seeded := map[string]bool{}
	for start := 0; start < prior.Chains; start += prior.BatchSize {
		b, err := os.ReadFile(filepath.Join(source, fmt.Sprintf("batch-%04d.txt", start)))
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			if !target[line] {
				return nil, fmt.Errorf("扩展归档没有完整保留种子任务输入")
			}
			seeded[line] = true
			for _, part := range strings.Fields(line) {
				_, h, _ := strings.Cut(part, "=")
				actual, e := digest(filepath.Join(dir, "dxbc", h+".dxbc"))
				if e != nil || actual != h {
					return nil, fmt.Errorf("种子程序哈希不匹配")
				}
			}
		}
	}
	if len(seeded) != prior.Chains {
		return nil, fmt.Errorf("种子任务输入不完整")
	}
	for rel, expected := range prior.LibraryFiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		src := filepath.Join(source, "warm", rel)
		h, e := digest(src)
		if e != nil || h != expected {
			return nil, fmt.Errorf("增量种子库已变化")
		}
		dst := filepath.Join(dir, "cold", filepath.Dir(rel), strings.Replace(filepath.Base(rel), "hoyo_pairs", "foz_cache", 1))
		if e = os.MkdirAll(filepath.Dir(dst), 0700); e != nil {
			return nil, e
		}
		if e = copyFile(src, dst); e != nil {
			return nil, e
		}
	}
	builtin := filepath.Join(source, "cold", "radv_builtin_shaders")
	if _, err := os.Stat(builtin); err == nil {
		err = filepath.WalkDir(builtin, func(p string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if d.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("种子辅助缓存不可有链接")
			}
			rel, e := filepath.Rel(builtin, p)
			if e != nil {
				return e
			}
			dst := filepath.Join(dir, "cold", "radv_builtin_shaders", rel)
			if d.IsDir() {
				return os.MkdirAll(dst, 0700)
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("种子缓存不是普通文件")
			}
			return copyFile(p, dst)
		})
		if err != nil {
			return nil, err
		}
	}
	if err = ValidateLibrary(source, prior.LibraryFiles); err != nil {
		return nil, err
	}
	receipt := struct {
		Source, Key string
		Units       int
		Libraries   map[string]string
	}{source, prior.Key, len(seeded), prior.LibraryFiles}
	if err = atomicJSON(filepath.Join(dir, "seeded-cold.json"), receipt); err != nil {
		return nil, err
	}
	return seeded, nil
}
