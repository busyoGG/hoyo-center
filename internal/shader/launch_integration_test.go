package shader

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/launch"
)

func TestConfiguredManagerUnactivatedAndCorruptReceipt(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := t.TempDir()
	m, err := launch.NewWithPaths(root, launch.Paths{Profiles: filepath.Join(root, "profiles.json"), State: filepath.Join(root, "state"), Executable: "/not-executed"})
	if err != nil {
		t.Fatal(err)
	}
	if err = ConfigureManager(m); err != nil || m.PrepareSnapshot == nil {
		t.Fatal(err)
	}
	snap := launch.Snapshot{Profile: bindingProfile(), Command: launch.Command{Argv: []string{"not-run"}, Environment: map[string]string{"MANUAL": "keep"}}}
	got, err := m.PrepareSnapshot(snap)
	if err != nil || !reflect.DeepEqual(got, snap) {
		t.Fatal("changed unactivated launch", got, err)
	}
	if _, err = os.Stat(ActivationRoot()); !os.IsNotExist(err) {
		t.Fatal("created activation directory automatically")
	}
	if err = os.MkdirAll(ActivationRoot(), 0700); err != nil {
		t.Fatal(err)
	}
	path, _ := activationPath(ActivationRoot(), snap.Profile.ID)
	if err = os.WriteFile(path, []byte("invalid json"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = m.PrepareSnapshot(snap)
	if err != nil || !reflect.DeepEqual(got.Command, snap.Command) || len(got.Warnings) != 1 {
		t.Fatal("did not fall back to a normal launch with a warning", got, err)
	}
}
