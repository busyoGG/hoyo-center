package updater

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// This lock is shared with native launch.Manager and the Rust launch store.
// Do not touch Prefixes or run a service manager from an updater task. Running
// and unknown sessions must first be resolved by the launch UI.
func launchStateDir() string {
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, _ := os.UserHomeDir()
		state = filepath.Join(home, ".local/state")
	}
	return filepath.Join(state, "hoyo-center")
}
func blocksLaunch(op string) bool {
	switch op {
	case "apply", "set-path", "install-apply", "install-retry", "repair-check", "repair-apply":
		return true
	}
	return false
}
func reserveGame(code string) (func(), error) {
	dir := filepath.Join(launchStateDir(), "locks")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, code+".lock"), os.O_CREATE|os.O_WRONLY|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("另一个实例正在操作该游戏: %w", err)
	}
	unlock := func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }
	entries, err := os.ReadDir(filepath.Join(launchStateDir(), "sessions"))
	if os.IsNotExist(err) {
		return unlock, nil
	}
	if err != nil {
		unlock()
		return nil, err
	}
	var latest map[string]any
	var created uint64
	for _, entry := range entries {
		p := filepath.Join(launchStateDir(), "sessions", entry.Name(), "session.json")
		if !exists(p) {
			continue
		}
		var v map[string]any
		if err = readJSON(p, &v); err != nil {
			unlock()
			return nil, err
		}
		if str(v["game"]) == code && (latest == nil || number(v["created"]) >= created) {
			latest = v
			created = number(v["created"])
		}
	}
	if latest != nil {
		state := str(latest["state"])
		if state != "exited" && state != "failed" {
			unlock()
			return nil, fmt.Errorf("该游戏仍在运行或状态未知，请先停止或确认游戏已退出")
		}
	}
	return unlock, nil
}
