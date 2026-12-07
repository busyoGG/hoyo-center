// Package backup implements a versioned, explicitly allow-listed local archive.
package backup

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/busyoGG/hoyo-center/internal/launch"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	MaxFiles = 10000
	MaxFile  = int64(1 << 30)
	MaxTotal = int64(4 << 30)
)

type Entry struct {
	Path     string
	Category string
	Size     int64
	SHA256   string
}
type Manifest struct {
	Version    int
	AppVersion string
	Created    int64
	Entries    []Entry
}
type Preview struct {
	Manifest     Manifest
	Directory    string
	Conflicts    map[string]int
	MissingPaths []string
}

func Category(p string) string {
	switch p {
	case "config.json", "games.json", "config/appearance", "config/screenshots.json":
		return "settings"
	case "config/launch.json":
		return "launch"
	case "config/detail-refresh.json":
		return "settings"
	case "config/reminders.json":
		return "reminders"
	case "state/playtime.sqlite3":
		return "playtime"
	}
	parts := strings.Split(p, "/")
	if len(parts) == 5 && parts[0] == "state" && parts[1] == "accounts" && (parts[3] == "zzz" || parts[3] == "star-rail" || parts[3] == "genshin") && strings.HasSuffix(parts[4], ".json") {
		return "gacha"
	}
	if len(parts) == 5 && parts[0] == "state" && parts[1] == "cultivation" && strings.HasSuffix(parts[4], ".json") {
		return "cultivation"
	}
	return ""
}
func safePath(p string) bool {
	return p != "" && !strings.ContainsAny(p, "\\\x00") && !path.IsAbs(p) && path.Clean(p) == p && p != "." && p != ".." && !strings.HasPrefix(p, "../") && Category(p) != ""
}
func regularPath(root, p string) (string, error) {
	if !safePath(p) {
		return "", fmt.Errorf("不允许的备份路径")
	}
	full := root
	for _, part := range strings.Split(p, "/") {
		full = filepath.Join(full, part)
		info, err := os.Lstat(full)
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("不允许符号链接")
		}
	}
	info, err := os.Stat(full)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("仅允许普通文件")
	}
	return full, nil
}
func Validate(p string, b []byte) error {
	if Category(p) == "cultivation" {
		return account.ValidateCultivationBackup(p, b)
	}
	if Category(p) == "gacha" {
		return account.ValidateHistoryBackup(p, b)
	}
	if p == "config/appearance" {
		mode := strings.TrimSpace(string(b))
		if mode != "dark" && mode != "light" && mode != "auto" {
			return fmt.Errorf("无效外观设置")
		}
	}
	if Category(p) == "" {
		return fmt.Errorf("不允许的路径")
	}
	if strings.HasSuffix(p, ".json") {
		var value any
		if json.Unmarshal(b, &value) != nil {
			return fmt.Errorf("无效 JSON: %s", p)
		}
		if _, ok := value.(map[string]any); !ok {
			if p != "games.json" {
				return fmt.Errorf("无效对象: %s", p)
			}
		}
	}
	if p == "config/launch.json" {
		var v launch.ProfileStore
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		for _, profile := range v.Profiles {
			if profile.Game == "" || profile.ID == "" {
				return fmt.Errorf("无效启动方案")
			}
		}
	}
	return nil
}
func scrub(p string, b []byte) ([]byte, error) {
	if p != "config/reminders.json" {
		return b, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	delete(m, "sent")
	delete(m, "Sent")
	return json.MarshalIndent(m, "", "  ")
}
func Collect(root, target string) error {
	temp, err := os.MkdirTemp("", "hoyo-backup-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	var paths []string
	for _, p := range []string{"config.json", "games.json", "config/appearance", "config/screenshots.json", "config/launch.json", "config/reminders.json", "state/playtime.sqlite3"} {
		if _, err := os.Lstat(filepath.Join(root, p)); err == nil {
			paths = append(paths, p)
		}
	}
	for _, base := range []string{"state/accounts", "state/cultivation"} {
		err = filepath.WalkDir(filepath.Join(root, base), func(full string, d fs.DirEntry, e error) error {
			if errors.Is(e, os.ErrNotExist) {
				return nil
			}
			if e != nil {
				return e
			}
			if d.IsDir() {
				return nil
			}
			p, _ := filepath.Rel(root, full)
			p = filepath.ToSlash(p)
			if Category(p) != "" {
				paths = append(paths, p)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	sort.Strings(paths)
	m := Manifest{Version: 1, AppVersion: "0.1.0", Created: time.Now().Unix()}
	var total int64
	for i, p := range paths {
		if i >= MaxFiles {
			return fmt.Errorf("文件过多")
		}
		full, err := regularPath(root, p)
		if err != nil {
			return err
		}
		info, err := os.Stat(full)
		if err != nil {
			return err
		}
		if info.Size() > MaxFile {
			return fmt.Errorf("文件过大")
		}
		dest := filepath.Join(temp, p)
		if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			return err
		}
		if p == "state/playtime.sqlite3" {
			err = launch.BackupHistory(full, dest)
		} else {
			var b []byte
			b, err = os.ReadFile(full)
			if err == nil {
				b, err = scrub(p, b)
			}
			if err == nil {
				err = Validate(p, b)
			}
			if err == nil {
				err = os.WriteFile(dest, b, 0600)
			}
		}
		if err != nil {
			return err
		}
		b, err := os.ReadFile(dest)
		if err != nil {
			return err
		}
		total += int64(len(b))
		if total > MaxTotal {
			return fmt.Errorf("备份超过大小限制")
		}
		h := sha256.Sum256(b)
		m.Entries = append(m.Entries, Entry{p, Category(p), int64(len(b)), hex.EncodeToString(h[:])})
	}
	out, err := os.CreateTemp(filepath.Dir(target), ".hoyo-backup-*")
	if err != nil {
		return err
	}
	name := out.Name()
	defer os.Remove(name)
	_ = out.Chmod(0600)
	z := zip.NewWriter(out)
	f, err := z.Create("manifest.json")
	if err == nil {
		err = json.NewEncoder(f).Encode(m)
	}
	for _, entry := range m.Entries {
		if err != nil {
			break
		}
		f, err = z.Create(entry.Path)
		if err == nil {
			var b []byte
			b, err = os.ReadFile(filepath.Join(temp, entry.Path))
			if err == nil {
				_, err = f.Write(b)
			}
		}
	}
	if e := z.Close(); err == nil {
		err = e
	}
	if e := out.Sync(); err == nil {
		err = e
	}
	if e := out.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(name, target)
}
func Inspect(root, archive string) (*Preview, error) {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	if len(z.File) > MaxFiles+1 {
		return nil, fmt.Errorf("归档条目过多")
	}
	entries := map[string]*zip.File{}
	for _, f := range z.File {
		if _, ok := entries[f.Name]; ok || f.Mode()&os.ModeType != 0 || f.UncompressedSize64 > uint64(MaxFile) {
			return nil, fmt.Errorf("重复、非普通文件或超限条目")
		}
		if f.Name != "manifest.json" && !safePath(f.Name) {
			return nil, fmt.Errorf("不允许的归档路径")
		}
		entries[f.Name] = f
	}
	mf := entries["manifest.json"]
	if mf == nil || mf.UncompressedSize64 > 4<<20 {
		return nil, fmt.Errorf("缺少有效清单")
	}
	r, err := mf.Open()
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(r, 4<<20))
	r.Close()
	if err != nil {
		return nil, err
	}
	var m Manifest
	if json.Unmarshal(raw, &m) != nil || m.Version != 1 || len(m.Entries) != len(entries)-1 {
		return nil, fmt.Errorf("不支持的格式或清单不完整")
	}
	dir, err := os.MkdirTemp("", "hoyo-restore-preview-*")
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(dir)
		}
	}()
	v := &Preview{Manifest: m, Directory: dir, Conflicts: map[string]int{}}
	var total int64
	seen := map[string]bool{}
	for _, e := range m.Entries {
		f := entries[e.Path]
		if !safePath(e.Path) || e.Category != Category(e.Path) || seen[e.Path] || f == nil || e.Size < 0 || e.Size > MaxFile || uint64(e.Size) != f.UncompressedSize64 {
			return nil, fmt.Errorf("无效清单条目")
		}
		seen[e.Path] = true
		total += e.Size
		if total > MaxTotal {
			return nil, fmt.Errorf("解压大小超限")
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(r, e.Size+1))
		r.Close()
		if err != nil || int64(len(b)) != e.Size {
			return nil, fmt.Errorf("条目读取失败")
		}
		h := sha256.Sum256(b)
		if hex.EncodeToString(h[:]) != e.SHA256 {
			return nil, fmt.Errorf("文件校验不一致")
		}
		dest := filepath.Join(dir, e.Path)
		if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			return nil, err
		}
		if err = Validate(e.Path, b); err != nil {
			return nil, err
		}
		if err = os.WriteFile(dest, b, 0600); err != nil {
			return nil, err
		}
		if e.Path == "state/playtime.sqlite3" {
			if err = launch.ValidateHistory(dest); err != nil {
				return nil, err
			}
		}
		if _, err = os.Lstat(filepath.Join(root, e.Path)); err == nil {
			v.Conflicts[e.Category]++
		}
		if e.Path == "config/launch.json" {
			var s launch.ProfileStore
			_ = json.Unmarshal(b, &s)
			for _, p := range s.Profiles {
				for _, value := range []string{p.Method.Prefix, p.Method.Tool, p.Method.Executable} {
					if filepath.IsAbs(value) {
						if _, err = os.Stat(value); err != nil {
							v.MissingPaths = append(v.MissingPaths, value)
						}
					}
				}
			}
		}
	}
	ok = true
	return v, nil
}
func (p *Preview) Close() {
	if p != nil && p.Directory != "" {
		_ = os.RemoveAll(p.Directory)
		p.Directory = ""
	}
}
