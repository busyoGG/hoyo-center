package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type rollbackEntry struct {
	Path    string
	Existed bool
}
type transaction struct {
	Version int
	Entries []rollbackEntry
}

func txnDir(root string) string { return filepath.Join(root, "state", "backup-transaction") }
func writePrivate(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".restore-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	_ = f.Chmod(0600)
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err != nil {
		return err
	}
	if err = os.Rename(name, path); err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}
func syncDir(path string) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}
func safeDestination(root, p string) error {
	if !safePath(p) {
		return fmt.Errorf("不允许的恢复路径")
	}
	full := root
	rel := filepath.FromSlash(p)
	for {
		parent := filepath.Dir(rel)
		if parent == "." {
			break
		}
		if info, err := os.Lstat(filepath.Join(root, parent)); err == nil {
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("恢复目录包含链接或非目录")
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		rel = parent
	}
	full = filepath.Join(full, p)
	info, err := os.Lstat(full)
	if err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("恢复目标不是普通文件")
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Apply requires the caller to hold the exclusive process lease and block all
// in-process writers. A durable rollback journal is committed before mutation.
func Apply(root string, p *Preview, categories map[string]bool) error {
	return apply(root, p, categories, nil)
}
func apply(root string, p *Preview, categories map[string]bool, afterWrite func(int) error) error {
	if p == nil || p.Directory == "" {
		return fmt.Errorf("请重新预览备份")
	}
	if err := Recover(root); err != nil {
		return err
	}
	var selected []Entry
	for _, e := range p.Manifest.Entries {
		if categories[e.Category] {
			selected = append(selected, e)
		}
	}
	if len(selected) == 0 {
		return fmt.Errorf("请选择恢复分类")
	}
	dir := txnDir(root)
	if err := os.MkdirAll(filepath.Join(dir, "original"), 0700); err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			os.RemoveAll(dir)
		}
	}()
	journal := transaction{Version: 1}
	for _, e := range selected {
		if err := safeDestination(root, e.Path); err != nil {
			return err
		}
		b, err := os.ReadFile(filepath.Join(p.Directory, e.Path))
		if err != nil {
			return err
		}
		h := sha256.Sum256(b)
		if int64(len(b)) != e.Size || hex.EncodeToString(h[:]) != e.SHA256 {
			return fmt.Errorf("预览数据已变化，请重新选择备份")
		}
		original, err := os.ReadFile(filepath.Join(root, e.Path))
		exists := err == nil
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if exists {
			if err = writePrivate(filepath.Join(dir, "original", e.Path), original); err != nil {
				return err
			}
		}
		journal.Entries = append(journal.Entries, rollbackEntry{e.Path, exists})
		if e.Path == "state/playtime.sqlite3" {
			for _, suffix := range []string{"-wal", "-shm"} {
				if _, err = os.Stat(filepath.Join(root, e.Path+suffix)); err == nil {
					return fmt.Errorf("游玩数据库仍有 WAL/SHM 文件，请完全退出应用后重新打开再恢复")
				}
			}
		}
	}
	raw, _ := json.Marshal(journal)
	if err := writePrivate(filepath.Join(dir, "journal.json"), raw); err != nil {
		return err
	}
	cleanup = false
	for i, e := range selected {
		b, err := os.ReadFile(filepath.Join(p.Directory, e.Path))
		if err == nil {
			err = writePrivate(filepath.Join(root, e.Path), b)
		}
		if err == nil && afterWrite != nil {
			err = afterWrite(i)
		}
		if err != nil {
			if rollback := Recover(root); rollback != nil {
				return fmt.Errorf("恢复失败，自动回滚未完成：%w", rollback)
			}
			return err
		}
	}
	// Removing journal before originals is the commit point. Interrupted pre-commit
	// restores roll back; interrupted cleanup after commit never reverts new data.
	if err := os.Remove(filepath.Join(dir, "journal.json")); err != nil {
		return err
	}
	if err := syncDir(dir); err != nil {
		return err
	}
	_ = os.RemoveAll(dir)
	return nil
}
func Pending(root string) bool {
	_, err := os.Stat(filepath.Join(txnDir(root), "journal.json"))
	return err == nil
}
func Recover(root string) error {
	dir := txnDir(root)
	raw, err := os.ReadFile(filepath.Join(dir, "journal.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var journal transaction
	if json.Unmarshal(raw, &journal) != nil || journal.Version != 1 || len(journal.Entries) > MaxFiles {
		return fmt.Errorf("恢复回滚记录损坏，请保留现场")
	}
	for _, e := range journal.Entries {
		if err = safeDestination(root, e.Path); err != nil {
			return err
		}
		if e.Existed {
			original, err := regularPath(filepath.Join(dir, "original"), e.Path)
			if err != nil {
				return err
			}
			b, err := os.ReadFile(original)
			if err != nil {
				return err
			}
			if err = writePrivate(filepath.Join(root, e.Path), b); err != nil {
				return err
			}
		} else {
			if err = os.Remove(filepath.Join(root, e.Path)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	if err = os.Remove(filepath.Join(dir, "journal.json")); err != nil {
		return err
	}
	if err = syncDir(dir); err != nil {
		return err
	}
	return os.RemoveAll(dir)
}
