package shader

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestInstallAndUninstallMount(t *testing.T) {
	dir, id := mountFixture(t)
	root := filepath.Join(t.TempDir(), "cache")
	installed, e := InstallMount(context.Background(), dir, root, id, nil)
	if e != nil {
		t.Fatal(e)
	}
	if len(installed.Created) != 2 {
		t.Fatal("missing copies")
	}
	for _, f := range installed.Created {
		if got, e := digest(f.Path); e != nil || got != f.SHA256 {
			t.Fatal("copy mismatch", e)
		}
	}
	if _, e = InstallMount(context.Background(), dir, root, id, nil); e == nil {
		t.Fatal("replaced installed files")
	}
	if e = UninstallMount(installed); e != nil {
		t.Fatal(e)
	}
	for _, f := range installed.Created {
		if _, e = os.Stat(f.Path); !os.IsNotExist(e) {
			t.Fatal("copy remains")
		}
	}
	if _, e = os.Stat(root); e != nil {
		t.Fatal("removed parent cache root")
	}
}
func TestInstallRollbackPreservesConflict(t *testing.T) {
	dir, id := mountFixture(t)
	root := filepath.Join(t.TempDir(), "cache")
	plan, e := PlanMount(dir, root, id, nil)
	if e != nil {
		t.Fatal(e)
	}
	conflict := plan.Files[1].Destination
	if e = os.MkdirAll(filepath.Dir(conflict), 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(conflict, []byte("manual cache"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = InstallMount(context.Background(), dir, root, id, nil); e == nil {
		t.Fatal("accepted conflict")
	}
	if _, e = os.Stat(plan.Files[0].Destination); !os.IsNotExist(e) {
		t.Fatal("partial install not rolled back")
	}
	if b, e := os.ReadFile(conflict); e != nil || string(b) != "manual cache" {
		t.Fatal("modified manual cache")
	}
}
func TestInstallCancellationAndLink(t *testing.T) {
	dir, id := mountFixture(t)
	root := filepath.Join(t.TempDir(), "cache")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := InstallMount(ctx, dir, root, id, nil); e == nil {
		t.Fatal("ignored cancellation")
	}
	if _, e := os.Stat(root); !os.IsNotExist(e) {
		t.Fatal("cancelled task wrote cache")
	}
	if e := os.Symlink(t.TempDir(), root); e != nil {
		t.Fatal(e)
	}
	if _, e := InstallMount(context.Background(), dir, root, id, nil); e == nil {
		t.Fatal("followed linked cache root")
	}
}
func TestUninstallPreservesModifiedCopy(t *testing.T) {
	dir, id := mountFixture(t)
	root := filepath.Join(t.TempDir(), "cache")
	installed, e := InstallMount(context.Background(), dir, root, id, nil)
	if e != nil {
		t.Fatal(e)
	}
	file := installed.Created[0].Path
	if e = os.Chmod(file, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(file, []byte("changed by owner"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = UninstallMount(installed); e == nil {
		t.Fatal("deleted modified copy")
	}
	if b, e := os.ReadFile(file); e != nil || string(b) != "changed by owner" {
		t.Fatal("lost changed file")
	}
}

func TestUninstallRejectsForgedReceiptAndLinkedParents(t *testing.T) {
	dir, id := mountFixture(t)
	root := filepath.Join(t.TempDir(), "cache")
	installed, e := InstallMount(context.Background(), dir, root, id, nil)
	if e != nil {
		t.Fatal(e)
	}
	external := filepath.Join(t.TempDir(), "manual")
	if e = os.WriteFile(external, []byte("fixture"), 0600); e != nil {
		t.Fatal(e)
	}
	hash, e := digest(external)
	if e != nil {
		t.Fatal(e)
	}
	forged := installed
	forged.Created = []InstalledFile{{external, hash}}
	if e = UninstallMount(forged); e == nil {
		t.Fatal("accepted forged receipt")
	}
	if _, e = os.Stat(external); e != nil {
		t.Fatal("deleted external file")
	}
	parent := filepath.Dir(installed.Created[0].Path)
	moved := parent + "-moved"
	if e = os.Rename(parent, moved); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(moved, parent); e != nil {
		t.Fatal(e)
	}
	if e = UninstallMount(installed); e == nil {
		t.Fatal("followed replaced parent link")
	}
	for _, file := range installed.Created {
		if _, e = os.Stat(filepath.Join(moved, filepath.Base(file.Path))); e != nil {
			t.Fatal("deleted linked target", e)
		}
	}
}
