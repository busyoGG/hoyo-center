package shader

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func mountFixture(t *testing.T) (string, Identity) {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join(dir, "warm", "mesa_shader_cache_sf", "driverhash", "RADV")
	if e := os.MkdirAll(root, 0700); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"hoyo_pairs.foz", "hoyo_pairs_idx.foz"} {
		if e := os.WriteFile(filepath.Join(root, name), []byte("fixture"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	hashes, e := LibraryHashes(dir)
	if e != nil {
		t.Fatal(e)
	}
	id := Identity{Game: "bh3", Driver: "radv"}
	r := Result{State: "ready", Identity: id, Key: Key(id), LibraryFiles: hashes}
	if e = atomicJSON(filepath.Join(dir, "ready.json"), r); e != nil {
		t.Fatal(e)
	}
	return dir, id
}
func TestMountPlanPreservesWritableEnvironment(t *testing.T) {
	dir, id := mountFixture(t)
	root := filepath.Join(t.TempDir(), "not-created")
	env := map[string]string{"MESA_SHADER_CACHE_DIR": root, "DXVK_SHADER_CACHE_PATH": "/user/dxvk", "DXVK_STATE_CACHE_PATH": "/legacy", "MESA_DISK_CACHE_READ_ONLY_FOZ_DBS": "user_library", "OTHER": "keep"}
	before := map[string]string{}
	for k, v := range env {
		before[k] = v
	}
	plan, e := PlanMount(dir, root, id, env)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(env, before) {
		t.Fatal("mutated manual environment")
	}
	if len(plan.Files) != 2 || !strings.HasPrefix(plan.Name, "hoyo_") {
		t.Fatal(plan)
	}
	for k, v := range before {
		if k != "MESA_DISK_CACHE_READ_ONLY_FOZ_DBS" && plan.Environment[k] != v {
			t.Fatal("changed manual setting", k)
		}
	}
	if plan.Environment["MESA_DISK_CACHE_READ_ONLY_FOZ_DBS"] != "user_library,"+plan.Name {
		t.Fatal("lost manual RO library")
	}
	if plan.Environment["MESA_DISK_CACHE_COMBINE_RW_WITH_RO_FOZ"] != "1" {
		t.Fatal("missing RO merge")
	}
	if _, e = os.Stat(root); !os.IsNotExist(e) {
		t.Fatal("plan wrote cache")
	}
	for _, file := range plan.Files {
		if !strings.HasPrefix(file.Destination, root+string(filepath.Separator)) {
			t.Fatal("destination escaped")
		}
	}
}
func TestMountPlanRejectsConflicts(t *testing.T) {
	dir, id := mountFixture(t)
	root := filepath.Join(t.TempDir(), "cache")
	for _, env := range []map[string]string{{"MESA_SHADER_CACHE_DISABLE": "1"}, {"MESA_DISK_CACHE_COMBINE_RW_WITH_RO_FOZ": "0"}, {"MESA_SHADER_CACHE_DIR": "/different"}} {
		if _, e := PlanMount(dir, root, id, env); e == nil {
			t.Fatal("accepted manual conflict", env)
		}
	}
	if _, e := PlanMount(dir, "relative", id, nil); e == nil {
		t.Fatal("accepted relative cache")
	}
	id.Driver = "changed"
	if _, e := PlanMount(dir, root, id, nil); e == nil {
		t.Fatal("accepted stale library")
	}
}

func TestMountPlanSuppliesSelectedRootWithoutChangingInput(t *testing.T) {
	dir, id := mountFixture(t)
	root := filepath.Join(t.TempDir(), "selected-cache")
	env := map[string]string{"DXVK_SHADER_CACHE_PATH": "/manual/dxvk"}
	plan, e := PlanMount(dir, root, id, env)
	if e != nil {
		t.Fatal(e)
	}
	if plan.Environment["MESA_SHADER_CACHE_DIR"] != root {
		t.Fatal("driver would not read mapped root")
	}
	if _, ok := env["MESA_SHADER_CACHE_DIR"]; ok {
		t.Fatal("changed source environment")
	}
	if plan.Environment["DXVK_SHADER_CACHE_PATH"] != "/manual/dxvk" {
		t.Fatal("changed DXVK path")
	}
	if _, e = os.Stat(root); !os.IsNotExist(e) {
		t.Fatal("planning wrote cache")
	}
}
