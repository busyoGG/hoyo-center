package shader

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/launch"
)

func TestActivationRoundTripNoOverwriteAndRevoke(t *testing.T) {
	dir, id := mountFixture(t)
	root := filepath.Join(t.TempDir(), "cache")
	installed, err := InstallMount(context.Background(), dir, root, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := bindingProfile()
	p.Game = id.Game
	snap := launch.Snapshot{Profile: p, Command: launch.Command{Environment: map[string]string{"PRIVATE_TOKEN": "do-not-persist"}}}
	records := filepath.Join(t.TempDir(), "activations")
	saved, err := SaveActivation(records, snap, installed, dir, root, id)
	if err != nil {
		t.Fatal(err)
	}
	path, _ := activationPath(records, p.ID)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(before), "do-not-persist") || strings.Contains(string(before), "PRIVATE_TOKEN") {
		t.Fatal("persisted effective environment")
	}
	st, _ := os.Stat(path)
	if st.Mode().Perm() != 0600 {
		t.Fatal(st.Mode())
	}
	loaded, err := LoadActivation(records, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Binding != saved.Binding {
		t.Fatal("changed binding")
	}
	if _, err = PrepareBoundLaunchSnapshot(snap, true, loaded.Binding, loaded.Installation, loaded.Directory, loaded.WritableRoot, id); err != nil {
		t.Fatal(err)
	}
	if _, err = SaveActivation(records, snap, installed, dir, root, id); err == nil {
		t.Fatal("overwrote existing activation")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("changed existing receipt")
	}
	if err = RevokeActivation(records, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("record retained")
	}
	for _, f := range installed.Created {
		if _, err = os.Stat(f.Path); err != nil {
			t.Fatal("revocation removed cache copy", err)
		}
	}
}

func TestActivationRejectsLinksAndInvalidProfile(t *testing.T) {
	root := t.TempDir()
	external := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(external, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	path, _ := activationPath(root, "profile")
	if err := os.Symlink(external, path); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadActivation(root, "profile"); err == nil {
		t.Fatal("loaded symlink")
	}
	if err := RevokeActivation(root, "profile"); err == nil {
		t.Fatal("revoked symlink")
	}
	data, _ := os.ReadFile(external)
	if string(data) != "unchanged" {
		t.Fatal("modified external file")
	}
	link := filepath.Join(t.TempDir(), "linked-root")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadActivation(link, "profile"); err == nil {
		t.Fatal("followed linked parent")
	}
	if _, err := LoadActivation(root, "../other"); !os.IsNotExist(err) {
		t.Fatal("profile ID escaped hashed path", err)
	}
}

func TestSaveActivationRejectsUnverifiedLibraryBeforeCreatingRecord(t *testing.T) {
	p := bindingProfile()
	records := filepath.Join(t.TempDir(), "absent")
	_, err := SaveActivation(records, launch.Snapshot{Profile: p}, Installation{}, "/missing", t.TempDir(), Identity{Game: p.Game})
	if err == nil {
		t.Fatal("saved invalid activation")
	}
	if _, err = os.Stat(records); !os.IsNotExist(err) {
		t.Fatal("created opt-in state on failed validation")
	}
}
