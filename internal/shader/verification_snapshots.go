package shader

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Retain task-owned writes before the next batch starts with an empty DB.
// This does not merge, publish or change the immutable read-only library.
func retainVerificationSnapshots(ctx context.Context, dir, batch string, round int) (paths []string, err error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if round < 1 || round > 3 || filepath.Base(batch) != batch || batch == "." || batch == ".." {
		return nil, fmt.Errorf("invalid snapshot identity")
	}
	for _, p := range []string{dir, filepath.Join(dir, "warm")} {
		st, e := os.Lstat(p)
		if e != nil {
			return nil, e
		}
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("unsafe task snapshot root")
		}
	}
	source := filepath.Join(dir, "warm", "mesa_shader_cache_db")
	st, e := os.Lstat(source)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("unsafe writable cache directory")
	}
	target := filepath.Join(dir, fmt.Sprintf("verification-evidence-%d", round))
	if e = os.Mkdir(target, 0700); e != nil && !os.IsExist(e) {
		return nil, e
	}
	st, e = os.Lstat(target)
	if e != nil {
		return nil, e
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("unsafe snapshot evidence directory")
	}
	// Bound retained disk usage across all rounds, not merely one batch.
	var retained int64
	for r := 1; r <= 3; r++ {
		folder := filepath.Join(dir, fmt.Sprintf("verification-evidence-%d", r))
		entries, readErr := os.ReadDir(folder)
		if os.IsNotExist(readErr) {
			continue
		}
		if readErr != nil {
			return nil, readErr
		}
		folderInfo, statErr := os.Lstat(folder)
		if statErr != nil || !folderInfo.IsDir() || folderInfo.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("unsafe evidence directory")
		}
		for _, entry := range entries {
			if entry.Type()&os.ModeSymlink != 0 {
				return nil, fmt.Errorf("evidence directory contains link")
			}
			info, e := entry.Info()
			if e != nil {
				return nil, e
			}
			if info.Mode().IsRegular() {
				retained += info.Size()
			}
		}
	}
	var total int64
	err = filepath.WalkDir(source, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if e := ctx.Err(); e != nil {
			return e
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("cache snapshot refuses symlink")
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("cache snapshot refuses special file")
		}
		if d.Name() != "mesa_cache.db" {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		if info.Size() > 64*1024*1024 || info.Size() < 20 {
			return fmt.Errorf("invalid cache snapshot size")
		}
		total += info.Size()
		if retained+total > 512*1024*1024 {
			return fmt.Errorf("verification evidence exceeds 512 MiB task limit")
		}
		if total > 128*1024*1024 {
			return fmt.Errorf("cache snapshots exceed batch limit")
		}
		f, e := os.Open(path)
		if e != nil {
			return e
		}
		opened, e := f.Stat()
		if e != nil || !os.SameFile(info, opened) {
			f.Close()
			return fmt.Errorf("snapshot source changed")
		}
		blob, e := io.ReadAll(io.LimitReader(f, info.Size()+1))
		f.Close()
		if e != nil {
			return e
		}
		if int64(len(blob)) != info.Size() {
			return fmt.Errorf("snapshot changed while reading")
		}
		out, e := os.CreateTemp(target, "mesa-"+batch+"-*.db")
		if e != nil {
			return e
		}
		name := out.Name()
		_, e = out.Write(blob)
		closeErr := out.Close()
		if e != nil {
			os.Remove(name)
			return e
		}
		if closeErr != nil {
			os.Remove(name)
			return closeErr
		}
		paths = append(paths, name)
		return nil
	})
	return paths, err
}
