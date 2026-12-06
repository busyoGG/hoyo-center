package shader

import (
	"fmt"
	"os"
	"path/filepath"
)

// CheckInstallation validates the copies as well as the original verified source.
// Merely reading a receipt must never enable a game or repair missing files.
func CheckInstallation(installed Installation, dir, root string, current Identity, env map[string]string) error {
	plan, e := PlanMount(dir, root, current, env)
	if e != nil {
		return e
	}
	if len(installed.Created) != len(plan.Files) || installed.Plan.Name != plan.Name {
		return fmt.Errorf("预热映射清单不一致，请重新启用")
	}
	copies := map[string]string{}
	for _, file := range installed.Created {
		if _, ok := copies[file.Path]; ok {
			return fmt.Errorf("预热映射记录重复")
		}
		copies[file.Path] = file.SHA256
	}
	for _, file := range plan.Files {
		hash, ok := copies[file.Destination]
		if !ok {
			return fmt.Errorf("预热映射目标不匹配")
		}
		// Read-only traversal, not directoryWithoutLinks (which creates parents).
		for p := filepath.Dir(file.Destination); p != filepath.Dir(p); p = filepath.Dir(p) {
			st, e := os.Lstat(p)
			if e != nil {
				return e
			}
			if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("预热映射父目录已变化")
			}
		}
		st, e := os.Lstat(file.Destination)
		if e != nil {
			return e
		}
		if !st.Mode().IsRegular() {
			return fmt.Errorf("预热映射文件类型无效")
		}
		got, e := digest(file.Destination)
		if e != nil {
			return e
		}
		source, e := digest(file.Source)
		if e != nil {
			return e
		}
		if got != hash || got != source {
			return fmt.Errorf("预热映射副本已变化，请重新启用")
		}
	}
	return nil
}
