package shader

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// Seed only the task's own driver-built auxiliary cache. This is a writable
// verification baseline, NOT part of the published read-only FOZ library.
func seedBuiltinCache(ctx context.Context, dir string) error {
	for _, root := range []string{dir, filepath.Join(dir, "cold")} {
		st, e := os.Lstat(root)
		if e != nil {
			return e
		}
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsafe builtin parent")
		}
	}
	source := filepath.Join(dir, "cold", "radv_builtin_shaders")
	st, e := os.Lstat(source)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("unsafe builtin cache root")
	}
	warm := filepath.Join(dir, "warm")
	if e := os.Mkdir(warm, 0700); e != nil && !os.IsExist(e) {
		return e
	}
	st, e = os.Lstat(warm)
	if e != nil {
		return e
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("unsafe builtin destination parent")
	}
	var total int64
	return filepath.WalkDir(source, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e := ctx.Err(); e != nil {
			return e
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("builtin cache contains link")
		}
		rel, e := filepath.Rel(source, p)
		if e != nil {
			return e
		}
		dst := filepath.Join(dir, "warm", "radv_builtin_shaders", rel)
		if d.IsDir() {
			return os.Mkdir(dst, 0700)
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("builtin cache contains special file")
		}
		total += info.Size()
		if total > 128*1024*1024 {
			return fmt.Errorf("builtin cache exceeds 128MiB limit")
		}
		if _, e = os.Lstat(dst); !os.IsNotExist(e) {
			return fmt.Errorf("builtin destination already exists or inaccessible")
		}
		return copyFile(p, dst)
	})
}
