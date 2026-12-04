package updater

import (
	"bytes"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

func md5sum(b []byte) string    { v := md5.Sum(b); return hex.EncodeToString(v[:]) }
func sha256sum(b []byte) string { v := sha256.Sum256(b); return hex.EncodeToString(v[:]) }
func uuid() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	_, e := hex.DecodeString(strings.ReplaceAll(s, "-", ""))
	return e == nil && s[8] == '-' && s[13] == '-' && s[18] == '-' && s[23] == '-'
}
func relative(p string) error {
	if p == "" || filepath.IsAbs(p) || strings.Contains(p, "\\") {
		return fmt.Errorf("清单路径不安全: %s", p)
	}
	for _, c := range strings.Split(p, "/") {
		if c == "" || c == "." || c == ".." {
			return fmt.Errorf("清单路径不安全: %s", p)
		}
	}
	return nil
}

type directory struct{ *os.Root }

func openDirectory(p string) (*directory, error) {
	p, e := filepath.Abs(p)
	if e != nil {
		return nil, e
	}
	r, e := os.OpenRoot("/")
	if e != nil {
		return nil, e
	}
	for _, part := range strings.Split(strings.TrimPrefix(p, "/"), "/") {
		if part == "" {
			continue
		}
		f, e := r.OpenFile(part, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
		if e != nil {
			r.Close()
			return nil, e
		}
		next, e := os.OpenRoot(fmt.Sprintf("/proc/self/fd/%d", f.Fd()))
		f.Close()
		r.Close()
		if e != nil {
			return nil, e
		}
		r = next
	}
	return &directory{r}, nil
}

// Each component is opened without following symlinks. Returned parents remain
// pinned across renames; os.Root provides a second containment boundary.
func (d *directory) parent(p string, create bool) (*directory, string, error) {
	if e := relative(p); e != nil {
		return nil, "", e
	}
	parts := strings.Split(p, "/")
	r, e := d.OpenRoot(".")
	if e != nil {
		return nil, "", e
	}
	for _, part := range parts[:len(parts)-1] {
		if create {
			e = r.Mkdir(part, 0755)
			if e != nil && !errors.Is(e, os.ErrExist) {
				r.Close()
				return nil, "", e
			}
		}
		f, e := r.OpenFile(part, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
		if e != nil {
			r.Close()
			return nil, "", e
		}
		next, e := os.OpenRoot(fmt.Sprintf("/proc/self/fd/%d", f.Fd()))
		f.Close()
		r.Close()
		if e != nil {
			return nil, "", e
		}
		r = next
	}
	return &directory{r}, parts[len(parts)-1], nil
}
func (d *directory) read(p string) (*os.File, error) {
	r, n, e := d.parent(p, false)
	if e != nil {
		return nil, e
	}
	defer r.Close()
	f, e := r.OpenFile(n, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, e
	}
	m, e := f.Stat()
	if e != nil || !m.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("目标不是普通文件: %s", p)
	}
	return f, nil
}
func (d *directory) mkdir(p string) error {
	r, n, e := d.parent(p, true)
	if e != nil {
		return e
	}
	defer r.Close()
	if e = r.Mkdir(n, 0755); e != nil && !errors.Is(e, os.ErrExist) {
		return e
	}
	f, e := r.OpenFile(n, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if e == nil {
		e = f.Close()
	}
	return e
}

type staged struct {
	file       *os.File
	parent     *directory
	leaf, temp string
	committed  bool
}

func (d *directory) stage(p string) (*staged, error) {
	r, n, e := d.parent(p, true)
	if e != nil {
		return nil, e
	}
	if m, e := r.Lstat(n); e == nil && !m.Mode().IsRegular() {
		r.Close()
		return nil, fmt.Errorf("目标不是普通文件，拒绝覆盖")
	} else if e != nil && !errors.Is(e, os.ErrNotExist) {
		r.Close()
		return nil, e
	}
	t := ".hoyo-" + uuid()
	f, e := r.OpenFile(t, os.O_RDWR|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0644)
	if e != nil {
		r.Close()
		return nil, e
	}
	return &staged{file: f, parent: r, leaf: n, temp: t}, nil
}
func (s *staged) close() {
	s.file.Close()
	if !s.committed {
		s.parent.Remove(s.temp)
	}
	s.parent.Close()
}
func syncDir(r *directory) error {
	f, e := r.Open(".")
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}
func (s *staged) commit() error {
	if e := s.file.Sync(); e != nil {
		return e
	}
	if e := s.parent.Rename(s.temp, s.leaf); e != nil {
		return e
	}
	s.committed = true
	return syncDir(s.parent)
}
func (d *directory) replace(p string, b []byte) error {
	s, e := d.stage(p)
	if e != nil {
		return e
	}
	defer s.close()
	if _, e = s.file.Write(b); e != nil {
		return e
	}
	return s.commit()
}
func atomicJSON(p string, v any) error {
	b, e := canonicalJSON(v)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(p), 0755); e != nil {
		return e
	}
	r, e := openDirectory(filepath.Dir(p))
	if e != nil {
		return e
	}
	defer r.Close()
	return r.replace(filepath.Base(p), b)
}

// serde_json::Value uses sorted object keys and does not HTML-escape strings.
func canonicalJSON(v any) ([]byte, error) {
	// Normalize structs too: serde_json::Value sorts every nested object,
	// whereas encoding/json otherwise emits struct fields in declaration order.
	var raw bytes.Buffer
	enc := json.NewEncoder(&raw)
	enc.SetEscapeHTML(false)
	if e := enc.Encode(v); e != nil {
		return nil, e
	}
	var value any
	dec := json.NewDecoder(&raw)
	dec.UseNumber()
	if e := dec.Decode(&value); e != nil {
		return nil, e
	}
	var b bytes.Buffer
	enc = json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if e := enc.Encode(value); e != nil {
		return nil, e
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}
func readJSON(p string, v any) error {
	b, e := os.ReadFile(p)
	if e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	return d.Decode(v)
}
func digestPlan(p map[string]any) (string, error) {
	q := make(map[string]any, len(p))
	for k, v := range p {
		if k != "plan_digest" {
			q[k] = v
		}
	}
	b, e := canonicalJSON(q)
	return sha256sum(b), e
}
func same(a, b any) bool {
	x, _ := canonicalJSON(a)
	y, _ := canonicalJSON(b)
	return bytes.Equal(x, y)
}
func str(v any) string { s, _ := v.(string); return s }
func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	if m == nil {
		return map[string]any{}
	}
	return m
}
func arr(v any) []any { a, _ := v.([]any); return a }
func number(v any) uint64 {
	switch n := v.(type) {
	case json.Number:
		u, err := n.Int64()
		if err == nil && u >= 0 {
			return uint64(u)
		}
		var u64 uint64
		fmt.Sscan(n.String(), &u64)
		return u64
	case uint64:
		return n
	case int:
		return uint64(n)
	case string:
		var u uint64
		fmt.Sscan(n, &u)
		return u
	case float64:
		return uint64(n)
	}
	return 0
}
func identity(p string) (any, error) {
	m, e := os.Lstat(p)
	if e != nil {
		return nil, e
	}
	if !m.IsDir() {
		return nil, fmt.Errorf("目录不是普通目录")
	}
	s := m.Sys().(*syscall.Stat_t)
	return []uint64{uint64(s.Dev), s.Ino}, nil
}
func freeSpace(p string) (uint64, error) {
	var s syscall.Statfs_t
	e := syscall.Statfs(p, &s)
	return s.Bavail * uint64(s.Bsize), e
}
func exists(p string) bool { _, e := os.Lstat(p); return e == nil }
func emptyDir(p string) bool {
	f, e := os.Open(p)
	if e != nil {
		return false
	}
	defer f.Close()
	_, e = f.Readdirnames(1)
	return e == io.EOF
}
func hashFile(f *os.File) (uint64, string, error) {
	h := md5.New()
	n, e := io.Copy(h, f)
	return uint64(n), hex.EncodeToString(h.Sum(nil)), e
}
func valid(d *directory, a Asset) bool {
	f, e := d.read(a.Name)
	if e != nil {
		return false
	}
	defer f.Close()
	n, h, e := hashFile(f)
	return e == nil && n == a.Size && strings.EqualFold(h, a.MD5)
}

// Linux renameat2(RENAME_NOREPLACE) makes publication atomic even if another
// process creates an empty destination after our last identity check.
func (d *directory) publish(source, target string) error {
	src, s, e := d.parent(source, false)
	if e != nil {
		return e
	}
	defer src.Close()
	dst, t, e := d.parent(target, false)
	if e != nil {
		return e
	}
	defer dst.Close()
	sf, e := src.Open(".")
	if e != nil {
		return e
	}
	defer sf.Close()
	df, e := dst.Open(".")
	if e != nil {
		return e
	}
	defer df.Close()
	sp, _ := syscall.BytePtrFromString(s)
	tp, _ := syscall.BytePtrFromString(t)
	var trap uintptr
	switch runtime.GOARCH {
	case "amd64":
		trap = 316
	case "arm64", "riscv64", "loong64":
		trap = 276
	case "386":
		trap = 353
	default:
		return fmt.Errorf("renameat2 unsupported architecture: %s", runtime.GOARCH)
	}
	_, _, errno := syscall.Syscall6(trap, sf.Fd(), uintptr(unsafe.Pointer(sp)), df.Fd(), uintptr(unsafe.Pointer(tp)), 1, 0)
	if errno != 0 {
		return errno
	}
	if e = sf.Sync(); e != nil {
		return e
	}
	return df.Sync()
}
