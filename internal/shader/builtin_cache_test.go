package shader

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSeedBuiltinCacheIsIsolated(t *testing.T) {
	d := t.TempDir()
	source := filepath.Join(d, "cold", "radv_builtin_shaders", "part0")
	os.MkdirAll(source, 0700)
	p := filepath.Join(source, "cache.db")
	os.WriteFile(p, []byte("opaque driver bytes"), 0600)
	if e := seedBuiltinCache(context.Background(), d); e != nil {
		t.Fatal(e)
	}
	dst := filepath.Join(d, "warm", "radv_builtin_shaders", "part0", "cache.db")
	b, e := os.ReadFile(dst)
	if e != nil || string(b) != "opaque driver bytes" {
		t.Fatal(string(b), e)
	}
	os.WriteFile(dst, []byte("writable verification"), 0600)
	b, _ = os.ReadFile(p)
	if string(b) != "opaque driver bytes" {
		t.Fatal("source changed")
	}
	if e = seedBuiltinCache(context.Background(), d); e == nil {
		t.Fatal("overwrote existing destination")
	}
}
func TestSeedBuiltinRejectsLinksAndCancellation(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "cold"), 0700)
	os.Symlink(t.TempDir(), filepath.Join(d, "cold", "radv_builtin_shaders"))
	if e := seedBuiltinCache(context.Background(), d); e == nil {
		t.Fatal("accepted root link")
	}
	d = t.TempDir()
	source := filepath.Join(d, "cold", "radv_builtin_shaders")
	os.MkdirAll(source, 0700)
	os.Symlink("/etc/passwd", filepath.Join(source, "bad"))
	if e := seedBuiltinCache(context.Background(), d); e == nil {
		t.Fatal("accepted file link")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := seedBuiltinCache(ctx, d); e != context.Canceled {
		t.Fatal(e)
	}
}

func TestSeedBuiltinRejectsUnsafeParentsAndOversize(t *testing.T) {
	for _, which := range []string{"cold", "warm"} {
		t.Run(which, func(t *testing.T) {
			d := t.TempDir()
			outside := t.TempDir()
			if which == "cold" {
				os.MkdirAll(filepath.Join(outside, "radv_builtin_shaders"), 0700)
				os.Symlink(outside, filepath.Join(d, "cold"))
			} else {
				os.MkdirAll(filepath.Join(d, "cold", "radv_builtin_shaders"), 0700)
				os.Symlink(outside, filepath.Join(d, "warm"))
			}
			if e := seedBuiltinCache(context.Background(), d); e == nil {
				t.Fatal("accepted unsafe parent")
			}
			entries, _ := os.ReadDir(outside)
			if which == "warm" && len(entries) != 0 {
				t.Fatal("wrote through link")
			}
		})
	}
	d := t.TempDir()
	source := filepath.Join(d, "cold", "radv_builtin_shaders")
	os.MkdirAll(source, 0700)
	f, e := os.Create(filepath.Join(source, "huge"))
	if e != nil {
		t.Fatal(e)
	}
	if e = f.Truncate(129 * 1024 * 1024); e != nil {
		t.Fatal(e)
	}
	f.Close()
	if e = seedBuiltinCache(context.Background(), d); e == nil {
		t.Fatal("accepted oversized cache")
	}
	if _, e = os.Stat(filepath.Join(d, "warm", "radv_builtin_shaders", "huge")); !os.IsNotExist(e) {
		t.Fatal("copied oversized file", e)
	}
}

func TestLocalBuiltinCacheEvidence(t *testing.T) {
	source := os.Getenv("HOYO_TEST_MESA_RUN")
	if source == "" {
		t.Skip("local evidence not supplied")
	}
	source = filepath.Join(source, "cold", "radv_builtin_shaders")
	d := t.TempDir()
	target := filepath.Join(d, "cold", "radv_builtin_shaders")
	var originals = map[string]string{}
	e := filepath.WalkDir(source, func(p string, entry os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if entry.Type()&os.ModeSymlink != 0 {
			t.Fatal("unexpected source link")
		}
		rel, e := filepath.Rel(source, p)
		if e != nil {
			return e
		}
		dst := filepath.Join(target, rel)
		if entry.IsDir() {
			return os.MkdirAll(dst, 0700)
		}
		h, e := digest(p)
		if e != nil {
			return e
		}
		originals[rel] = h
		return copyFile(p, dst)
	})
	if e != nil {
		t.Fatal(e)
	}
	if len(originals) == 0 {
		t.Fatal("empty evidence")
	}
	if e = seedBuiltinCache(context.Background(), d); e != nil {
		t.Fatal(e)
	}
	for rel, want := range originals {
		for _, root := range []string{source, filepath.Join(d, "warm", "radv_builtin_shaders")} {
			got, e := digest(filepath.Join(root, rel))
			if e != nil || got != want {
				t.Fatal("cache changed", rel, e)
			}
		}
	}
	t.Logf("copied %d real auxiliary files; source unchanged; no driver", len(originals))
}
