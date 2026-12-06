package shader

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotManifest(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "warm", "mesa_shader_cache_db", "part0")
	os.MkdirAll(source, 0700)
	blob := snapshotFixture([]byte("retained bytes"), 1)
	os.WriteFile(filepath.Join(source, "mesa_cache.db"), blob, 0600)
	paths, e := retainVerificationSnapshots(context.Background(), dir, "batch.txt", 1)
	if e != nil {
		t.Fatal(e)
	}
	manifest, e := snapshotEvidence(dir, paths)
	if e != nil || len(manifest) != 1 {
		t.Fatal(manifest, e)
	}
	if e = validateSnapshotEvidence(dir, manifest); e != nil {
		t.Fatal(e)
	}
	blob[len(blob)-1] ^= 1
	os.WriteFile(paths[0], blob, 0600)
	if e = validateSnapshotEvidence(dir, manifest); e == nil {
		t.Fatal("accepted modified evidence")
	}
	os.Remove(paths[0])
	external := filepath.Join(t.TempDir(), "external")
	os.WriteFile(external, blob, 0600)
	os.Symlink(external, paths[0])
	if _, e = snapshotEvidence(dir, paths); e == nil {
		t.Fatal("accepted link")
	}
	if _, e = snapshotEvidence(dir, []string{external}); e == nil {
		t.Fatal("accepted outside evidence")
	}
}
