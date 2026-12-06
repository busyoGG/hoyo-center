package shader

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// LibraryHashes records only the immutable RO libraries, never the verification RW database.
func LibraryHashes(dir string) (map[string]string, error) {
	root := filepath.Join(dir, "warm")
	st, e := os.Lstat(root)
	if e != nil {
		return nil, e
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("只读库根目录必须为任务目录")
	}
	hashes := map[string]string{}
	e = filepath.WalkDir(root, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("只读库不可包含链接：%s", p)
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasPrefix(d.Name(), "hoyo_pairs") || !strings.HasSuffix(d.Name(), ".foz") {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("只读库文件类型无效")
		}
		rel, e := filepath.Rel(root, p)
		if e != nil {
			return e
		}
		h, e := digest(p)
		if e != nil {
			return e
		}
		hashes[rel] = h
		return nil
	})
	if e != nil {
		return nil, e
	}
	if len(hashes) == 0 {
		return nil, fmt.Errorf("没有可校验的只读缓存库")
	}
	return hashes, nil
}

// ValidateLibrary fails closed when a published library is missing, replaced or gains files.
func ValidateLibrary(dir string, want map[string]string) error {
	if len(want) == 0 {
		return fmt.Errorf("旧任务缺少缓存文件校验清单，请重建")
	}
	got, e := LibraryHashes(dir)
	if e != nil {
		return e
	}
	if len(got) != len(want) {
		return fmt.Errorf("只读缓存文件清单发生变化，请重建")
	}
	for p, h := range want {
		if got[p] != h {
			return fmt.Errorf("只读缓存已更改：%s", p)
		}
	}
	return nil
}
