package shader

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDisabledLaunchEnvironmentDoesNotReadOrChangeCache(t *testing.T) {
	env := map[string]string{"DXVK_SHADER_CACHE_PATH": "/manual", "OTHER": "current"}
	got, err := LaunchEnvironment(false, Installation{}, "/missing", "/missing", Identity{}, env)
	if err != nil || !reflect.DeepEqual(got, env) {
		t.Fatalf("%v %v", got, err)
	}
	got["OTHER"] = "mutated"
	if env["OTHER"] != "current" {
		t.Fatal("mutated caller environment")
	}
}

func TestLaunchEnvironmentUsesCurrentSettingsNotReceipt(t *testing.T) {
	dir, id := mountFixture(t)
	root := filepath.Join(t.TempDir(), "cache")
	installed, err := InstallMount(context.Background(), dir, root, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	installed.Plan.Environment = map[string]string{"OTHER": "stale", "MESA_SHADER_CACHE_DIR": "/stale"}
	env := map[string]string{"OTHER": "current", "DXVK_SHADER_CACHE_PATH": "/manual", "MESA_DISK_CACHE_READ_ONLY_FOZ_DBS": "user_library"}
	before := cloneLaunchEnvironment(env)
	got, err := LaunchEnvironment(true, installed, dir, root, id, env)
	if err != nil {
		t.Fatal(err)
	}
	if got["OTHER"] != "current" || got["DXVK_SHADER_CACHE_PATH"] != "/manual" || got["MESA_SHADER_CACHE_DIR"] != root {
		t.Fatal(got)
	}
	if got["MESA_DISK_CACHE_READ_ONLY_FOZ_DBS"] != "user_library,"+installed.Plan.Name {
		t.Fatal(got)
	}
	if !reflect.DeepEqual(before, env) {
		t.Fatal("changed caller settings")
	}
}

func TestLaunchEnvironmentFailsClosed(t *testing.T) {
	for _, kind := range []string{"missing_copy", "changed_driver", "manual_conflict", "unpublished"} {
		t.Run(kind, func(t *testing.T) {
			dir, id := mountFixture(t)
			root := filepath.Join(t.TempDir(), "cache")
			installed, err := InstallMount(context.Background(), dir, root, id, nil)
			if err != nil {
				t.Fatal(err)
			}
			env := map[string]string{}
			switch kind {
			case "missing_copy":
				if err = os.Remove(installed.Created[0].Path); err != nil {
					t.Fatal(err)
				}
			case "changed_driver":
				id.Driver += "-new"
			case "manual_conflict":
				env["MESA_SHADER_CACHE_DISABLE"] = "1"
			case "unpublished":
				if err = os.Remove(filepath.Join(dir, "ready.json")); err != nil {
					t.Fatal(err)
				}
			}
			got, err := LaunchEnvironment(true, installed, dir, root, id, env)
			if err == nil || got != nil {
				t.Fatalf("returned usable environment: %v %v", got, err)
			}
		})
	}
}
