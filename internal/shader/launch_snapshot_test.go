package shader

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/launch"
)

// Build a launch snapshot without executing even the fake tool. The snapshot,
// not the profile's explicit overrides, is the effective environment boundary.
func TestSnapshotEnvironmentIncludesInheritedCachePolicy(t *testing.T) {
	dir, id := mountFixture(t)
	root := filepath.Join(t.TempDir(), "cache")
	for _, key := range []string{"MESA_SHADER_CACHE_DIR", "MESA_DISK_CACHE_SINGLE_FILE", "MESA_DISK_CACHE_COMBINE_RW_WITH_RO_FOZ", "MESA_DISK_CACHE_READ_ONLY_FOZ_DBS"} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	t.Setenv("MESA_SHADER_CACHE_DISABLE", "1")
	t.Setenv("DXVK_SHADER_CACHE_PATH", "/manual/dxvk")
	installed, err := InstallMount(context.Background(), dir, root, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	d := t.TempDir()
	tool := filepath.Join(d, "not-run-wine")
	exe := filepath.Join(d, "not-run.exe")
	for path, mode := range map[string]os.FileMode{tool: 0700, exe: 0600} {
		if err = os.WriteFile(path, []byte("not executed"), mode); err != nil {
			t.Fatal(err)
		}
	}
	c := launch.NewCompatibility()
	c.Tool, c.Executable, c.Prefix = tool, exe, filepath.Join(d, "no-prefix")
	p := launch.Profile{ID: "test", Game: "hk4e", Name: "test", Method: launch.Method{Kind: "compatibility", Compatibility: c}}
	snap, err := launch.BuildSnapshot(p)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Command.Environment["MESA_SHADER_CACHE_DISABLE"] != "1" {
		t.Fatal("lost inherited policy")
	}
	if env, e := LaunchEnvironment(true, installed, dir, root, id, snap.Command.Environment); e == nil || env != nil {
		t.Fatal("bypassed inherited disable", env, e)
	}
	// An explicit profile override wins before prewarm validation.
	p.Method.Environment["MESA_SHADER_CACHE_DISABLE"] = "0"
	snap, err = launch.BuildSnapshot(p)
	if err != nil {
		t.Fatal(err)
	}
	env, err := LaunchEnvironment(true, installed, dir, root, id, snap.Command.Environment)
	if err != nil {
		t.Fatal(err)
	}
	if env["MESA_SHADER_CACHE_DISABLE"] != "0" || env["DXVK_SHADER_CACHE_PATH"] != "/manual/dxvk" {
		t.Fatal(env)
	}
	if _, err = os.Stat(c.Prefix); !os.IsNotExist(err) {
		t.Fatal("created Prefix", err)
	}
	if _, exists := p.Method.Environment["MESA_DISK_CACHE_READ_ONLY_FOZ_DBS"]; exists {
		t.Fatal("mutated saved profile")
	}
	// Building a new environment must not mutate the snapshot or its DPI map.
	if _, exists := snap.Command.Environment["MESA_DISK_CACHE_READ_ONLY_FOZ_DBS"]; exists {
		t.Fatal("mutated snapshot before explicit integration")
	}
}
