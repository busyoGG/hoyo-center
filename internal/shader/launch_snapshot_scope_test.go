package shader

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/launch"
)

func TestPrepareLaunchSnapshotScopesEnvironmentToGame(t *testing.T) {
	dir, id := mountFixture(t)
	root := filepath.Join(t.TempDir(), "cache")
	installed, err := InstallMount(context.Background(), dir, root, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"OTHER": "current", "DXVK_SHADER_CACHE_PATH": "/manual"}
	game := launch.Command{Argv: []string{"not-executed"}, Cwd: "/fixture", Environment: env}
	dpi, pre, post := game, game, game
	snap := launch.Snapshot{Command: game, DPISetup: &dpi, Pre: &pre, Post: &post, WaitForPre: true}
	got, err := PrepareLaunchSnapshot(snap, true, installed, dir, root, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Command.Environment["MESA_SHADER_CACHE_DIR"] != root {
		t.Fatal("game missing library root")
	}
	for _, c := range []*launch.Command{&snap.Command, got.DPISetup, got.Pre, got.Post} {
		if !reflect.DeepEqual(c.Environment, env) {
			t.Fatal("modified auxiliary/input environment", c.Environment)
		}
		if _, exists := c.Environment["MESA_DISK_CACHE_READ_ONLY_FOZ_DBS"]; exists {
			t.Fatal("injected outside game command")
		}
	}
	if !reflect.DeepEqual(got.Command.Argv, game.Argv) || got.Command.Cwd != game.Cwd || !got.WaitForPre {
		t.Fatal("changed launch ordering or argv")
	}
}

func TestPrepareLaunchSnapshotFailureReturnsNoExecutableSnapshot(t *testing.T) {
	snap := launch.Snapshot{Command: launch.Command{Argv: []string{"not-executed"}, Environment: map[string]string{"OTHER": "yes"}}}
	got, err := PrepareLaunchSnapshot(snap, true, Installation{}, t.TempDir(), t.TempDir(), Identity{})
	if err == nil || len(got.Command.Argv) != 0 {
		t.Fatalf("usable snapshot on failure: %+v %v", got, err)
	}
	if snap.Command.Environment["OTHER"] != "yes" {
		t.Fatal("changed input on failure")
	}
	got, err = PrepareLaunchSnapshot(snap, false, Installation{}, "/missing", "/missing", Identity{})
	if err != nil || !reflect.DeepEqual(got, snap) {
		t.Fatal("disabled feature changed launch", got, err)
	}
}
