package apppaths

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// ProcessLease is shared by all operational entry points; restoration temporarily
// upgrades the GUI lease exclusively, preventing external launch/CLI writes.
type ProcessLease struct{ file *os.File }

func AcquireLease(root string) (*ProcessLease, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(root, ".maintenance.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("备份恢复维护正在进行，请稍后重试")
	}
	return &ProcessLease{f}, nil
}
func (l *ProcessLease) Exclusive() error {
	if l == nil || l.file == nil {
		return fmt.Errorf("缺少应用维护锁")
	}
	if err := syscall.Flock(int(l.file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_SH)
		return fmt.Errorf("其他应用或游戏服务仍在使用数据，请先退出")
	}
	return nil
}
func (l *ProcessLease) Shared() {
	if l != nil && l.file != nil {
		_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_SH)
	}
}
func (l *ProcessLease) Close() {
	if l != nil && l.file != nil {
		_ = l.file.Close()
	}
}
