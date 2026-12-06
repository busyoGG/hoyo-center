package shader

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// Freeze private input bytes; shared archive links are not resumable inputs.
func snapshotTaskInputs(ctx context.Context, dir string, files map[string]string) error {
	root := filepath.Join(dir, "dxbc")
	if err := os.Mkdir(root, 0700); err != nil {
		return err
	}
	for hash, src := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !hashPattern.MatchString(hash) {
			return fmt.Errorf("invalid input hash")
		}
		st, err := os.Lstat(src)
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() {
			return fmt.Errorf("task input must be a regular file: %s", src)
		}
		dst := filepath.Join(root, hash+".dxbc")
		if st := filepath.Ext(src); st != "" && st != ".dxbc" {
			dst = filepath.Join(root, hash+st)
		}
		if err = copyFile(src, dst); err != nil {
			return err
		}
		got, err := digest(dst)
		if err != nil || got != hash {
			return fmt.Errorf("task input content changed: %s", src)
		}
	}
	return ctx.Err()
}
