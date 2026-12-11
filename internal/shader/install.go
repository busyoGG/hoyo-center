package shader

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type InstalledFile struct {
	Path   string
	SHA256 string
}
type Installation struct {
	Plan    MountPlan
	Created []InstalledFile
}

// directoryWithoutLinks creates parents one component at a time, rejecting symlinks.
func directoryWithoutLinks(path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("需要绝对目录")
	}
	if path == filepath.Dir(path) {
		return nil
	}
	if e := directoryWithoutLinks(filepath.Dir(path)); e != nil {
		return e
	}
	st, e := os.Lstat(path)
	if os.IsNotExist(e) {
		e = os.Mkdir(path, 0700)
		if e != nil && !os.IsExist(e) {
			return e
		}
		st, e = os.Lstat(path)
	}
	if e != nil {
		return e
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("缓存目标目录不是普通目录：%s", path)
	}
	return nil
}

// InstallMount must only be called after explicit enable consent. It never replaces files.
// Rollback removes only byte-identical copies created by this call; it never deletes parents.
func InstallMount(ctx context.Context, dir, root string, current Identity, env map[string]string) (installed Installation, err error) {
	return installMount(ctx, dir, root, current, env, nil)
}

// restoreMount restores missing files for an already enabled installation.
func restoreMount(ctx context.Context, dir, root string, current Identity, env map[string]string, receipt Installation) (Installation, error) {
	return installMount(ctx, dir, root, current, env, &receipt)
}

func installMount(ctx context.Context, dir, root string, current Identity, env map[string]string, receipt *Installation) (installed Installation, err error) {
	if err = ctx.Err(); err != nil {
		return installed, err
	}
	installed.Plan, err = PlanMount(dir, root, current, env)
	if err != nil {
		return installed, err
	}
	expected := make(map[string]string)
	if receipt != nil {
		if receipt.Plan.Name != installed.Plan.Name || len(receipt.Created) != len(installed.Plan.Files) {
			return installed, fmt.Errorf("预热映射清单不一致，请重新启用")
		}
		for _, file := range receipt.Created {
			if _, exists := expected[file.Path]; exists {
				return installed, fmt.Errorf("预热映射记录重复")
			}
			expected[file.Path] = file.SHA256
		}
	}
	created := Installation{Plan: installed.Plan}
	defer func() {
		if err != nil {
			if rollback := UninstallMount(created); rollback != nil {
				err = fmt.Errorf("%w；回退未完成：%v", err, rollback)
			}
		}
	}()
	for _, file := range installed.Plan.Files {
		if err = ctx.Err(); err != nil {
			return installed, err
		}
		var hash string
		hash, err = digest(file.Source)
		if err != nil {
			return installed, err
		}
		if receipt != nil && (expected[file.Destination] == "" || expected[file.Destination] != hash) {
			return installed, fmt.Errorf("预热映射与启用记录不匹配")
		}
		if err = directoryWithoutLinks(filepath.Dir(file.Destination)); err != nil {
			return installed, err
		}
		if st, e := os.Lstat(file.Destination); e == nil {
			if receipt == nil || !st.Mode().IsRegular() {
				return installed, fmt.Errorf("预热目标已存在，未覆盖：%s", file.Destination)
			}
			got, e := digest(file.Destination)
			if e != nil {
				return installed, e
			}
			if got != hash {
				return installed, fmt.Errorf("预热映射副本已变化，未覆盖：%s", file.Destination)
			}
			installed.Created = append(installed.Created, InstalledFile{file.Destination, hash})
			continue
		} else if !os.IsNotExist(e) {
			return installed, e
		}
		temp, e := os.CreateTemp(filepath.Dir(file.Destination), ".hoyo-prewarm-*")
		if e != nil {
			return installed, e
		}
		name := temp.Name()
		source, openErr := os.Open(file.Source)
		if openErr != nil {
			temp.Close()
			os.Remove(name)
			return installed, openErr
		}
		_, e = io.Copy(temp, source)
		source.Close()
		if e == nil {
			e = temp.Sync()
		}
		closeErr := temp.Close()
		if e == nil {
			e = closeErr
		}
		if e == nil {
			var got string
			got, e = digest(name)
			if e == nil && got != hash {
				e = fmt.Errorf("复制期间预热库变化")
			}
		}
		if e == nil {
			e = os.Chmod(name, 0400)
		}
		if e == nil {
			e = ctx.Err()
		}
		if e == nil {
			e = os.Link(name, file.Destination)
		} // same filesystem, atomic no-replace
		_ = os.Remove(name)
		if e != nil {
			return installed, e
		}
		installed.Created = append(installed.Created, InstalledFile{file.Destination, hash})
		created.Created = append(created.Created, InstalledFile{file.Destination, hash})
	}
	if _, err = CheckPublished(dir, current); err != nil {
		return installed, err
	}
	err = ctx.Err()
	return installed, err
}

func UninstallMount(installed Installation) error {
	expected := map[string]bool{}
	for _, file := range installed.Plan.Files {
		expected[file.Destination] = true
	}
	for _, file := range installed.Created {
		if !expected[file.Path] || !filepath.IsAbs(file.Path) || filepath.Clean(file.Path) != file.Path {
			return fmt.Errorf("撤销回执目标不属于本次映射，未删除任何文件")
		}
		for parent := filepath.Dir(file.Path); parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
			st, e := os.Lstat(parent)
			if os.IsNotExist(e) {
				break
			}
			if e != nil {
				return e
			}
			if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("撤销目标父目录已变化，未删除任何文件")
			}
		}
	}
	var first error
	for i := len(installed.Created) - 1; i >= 0; i-- {
		file := installed.Created[i]
		st, e := os.Lstat(file.Path)
		if os.IsNotExist(e) {
			continue
		}
		if e == nil && (!st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0) {
			e = fmt.Errorf("映射文件类型已变化：%s", file.Path)
		}
		if e == nil {
			var got string
			got, e = digest(file.Path)
			if e == nil && got != file.SHA256 {
				e = fmt.Errorf("映射文件已被修改，保留：%s", file.Path)
			}
		}
		if e == nil {
			e = os.Remove(file.Path)
		}
		if e != nil && first == nil {
			first = e
		}
	}
	return first
}
