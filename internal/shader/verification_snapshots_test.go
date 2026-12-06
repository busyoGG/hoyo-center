package shader

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRetainVerificationSnapshots(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "warm", "mesa_shader_cache_db", "part0")
	if err := os.MkdirAll(db, 0700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(db, "mesa_cache.db")
	blob := snapshotFixture([]byte("unchanged payload"), 1)
	if err := os.WriteFile(source, blob, 0600); err != nil {
		t.Fatal(err)
	}
	paths, e := retainVerificationSnapshots(context.Background(), dir, "batch-0000.txt", 1)
	if e != nil || len(paths) != 1 {
		t.Fatalf("%v %v", paths, e)
	}
	again, e := retainVerificationSnapshots(context.Background(), dir, "batch-0000.txt", 1)
	if e != nil || len(again) != 1 || paths[0] == again[0] {
		t.Fatal("must retain unique snapshots", e)
	}
	if e = resetVerificationWrites(dir); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(paths[0])
	if e != nil || string(b) != string(blob) {
		t.Fatal("snapshot lost", e)
	}
}

func TestRetainVerificationSnapshotsRejectsUnsafe(t *testing.T) {
	for _, where := range []string{"source", "target", "file"} {
		t.Run(where, func(t *testing.T) {
			dir := t.TempDir()
			outside := t.TempDir()
			warm := filepath.Join(dir, "warm")
			os.Mkdir(warm, 0700)
			source := filepath.Join(warm, "mesa_shader_cache_db")
			if where == "source" {
				os.Symlink(outside, source)
			} else {
				os.Mkdir(source, 0700)
			}
			if where == "target" {
				os.Symlink(outside, filepath.Join(dir, "verification-evidence-1"))
			}
			if where == "file" {
				os.WriteFile(filepath.Join(outside, "external.db"), make([]byte, 20), 0600)
				os.Symlink(filepath.Join(outside, "external.db"), filepath.Join(source, "mesa_cache.db"))
			}
			if _, e := retainVerificationSnapshots(context.Background(), dir, "batch-0000.txt", 1); e == nil {
				t.Fatal("accepted symlink")
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "warm", "mesa_shader_cache_db"), 0700)
	if _, e := retainVerificationSnapshots(ctx, dir, "batch.txt", 1); e == nil {
		t.Fatal("ignored cancellation")
	}
}
