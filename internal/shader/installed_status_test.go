package shader

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestInstalledStatusRejectsChanges(t *testing.T) {
	dir, id := mountFixture(t)
	root := filepath.Join(t.TempDir(), "cache")
	installed, e := InstallMount(context.Background(), dir, root, id, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = CheckInstallation(installed, dir, root, id, nil); e != nil {
		t.Fatal(e)
	}
	file := installed.Created[0].Path
	if e = os.Chmod(file, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(file, []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = CheckInstallation(installed, dir, root, id, nil); e == nil {
		t.Fatal("accepted changed installed copy")
	}
	if e = os.Remove(file); e != nil {
		t.Fatal(e)
	}
	if e = CheckInstallation(installed, dir, root, id, nil); e == nil {
		t.Fatal("accepted missing copy")
	}
	if _, e = os.Stat(file); !os.IsNotExist(e) {
		t.Fatal("check repaired file")
	}
}
func TestInstalledStatusDoesNotTrustReceiptPaths(t *testing.T) {
	dir, id := mountFixture(t)
	root := filepath.Join(t.TempDir(), "cache")
	installed, e := InstallMount(context.Background(), dir, root, id, nil)
	if e != nil {
		t.Fatal(e)
	}
	installed.Created[0].Path = filepath.Join(t.TempDir(), "external")
	if e = CheckInstallation(installed, dir, root, id, nil); e == nil {
		t.Fatal("accepted arbitrary receipt path")
	}
}
