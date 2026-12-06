package shader

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestTaskInputSnapshot(t *testing.T) {
	src := filepath.Join(t.TempDir(), "source")
	b := []byte("bytecode snapshot")
	hash := fmt.Sprintf("%x", sha256.Sum256(b))
	if e := os.WriteFile(src, b, 0600); e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	if e := snapshotTaskInputs(context.Background(), dir, map[string]string{hash: src}); e != nil {
		t.Fatal(e)
	}
	line := "vs=" + hash
	if e := os.WriteFile(filepath.Join(dir, "batch-0000.txt"), []byte(append([]byte(line), byte(10))), 0600); e != nil {
		t.Fatal(e)
	}
	if e := validateResumeInputs(dir, []string{line}, map[string]string{hash: src}); e != nil {
		t.Fatal("new task cannot resume", e)
	}
	target := filepath.Join(dir, "dxbc", hash+".dxbc")
	st, e := os.Lstat(filepath.Dir(target))
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		t.Fatal(st, e)
	}
	if e = os.WriteFile(src, []byte("modified archive"), 0600); e != nil {
		t.Fatal(e)
	}
	got, e := digest(target)
	if e != nil || got != hash {
		t.Fatal("source change affected task", got, e)
	}
	if e = snapshotTaskInputs(context.Background(), dir, map[string]string{hash: src}); e == nil {
		t.Fatal("overwrote existing inputs")
	}
}

func TestTaskInputSnapshotRejectsUnsafeSources(t *testing.T) {
	b := []byte("source")
	hash := fmt.Sprintf("%x", sha256.Sum256(b))
	src := filepath.Join(t.TempDir(), "source")
	if e := os.WriteFile(src, b, 0600); e != nil {
		t.Fatal(e)
	}
	link := filepath.Join(t.TempDir(), "link")
	if e := os.Symlink(src, link); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{link, filepath.Dir(src)} {
		if e := snapshotTaskInputs(context.Background(), t.TempDir(), map[string]string{hash: path}); e == nil {
			t.Fatal("unsafe source", path)
		}
	}
	if e := snapshotTaskInputs(context.Background(), t.TempDir(), map[string]string{hash + "bad": src}); e == nil {
		t.Fatal("invalid hash")
	}
	if e := os.WriteFile(src, []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := snapshotTaskInputs(context.Background(), t.TempDir(), map[string]string{hash: src}); e == nil {
		t.Fatal("hash mismatch")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := snapshotTaskInputs(ctx, t.TempDir(), map[string]string{hash: src}); e == nil {
		t.Fatal("cancellation ignored")
	}
}
