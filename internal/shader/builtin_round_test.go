package shader

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRebuildVerificationSeedsFreshTaskBuiltinBaseline(t *testing.T) {
	dir := t.TempDir()
	cold := filepath.Join(dir, "cold")
	if err := os.MkdirAll(filepath.Join(cold, "mesa_shader_cache_sf", "driver", "RADV"), 0700); err != nil {
		t.Fatal(err)
	}
	// prepareReadOnly only copies bytes here; no driver/FOZ decoding is invoked.
	for _, name := range []string{"foz_cache.foz", "foz_cache_idx.foz"} {
		if err := os.WriteFile(filepath.Join(cold, "mesa_shader_cache_sf", "driver", "RADV", name), []byte("immutable source"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	builtin := filepath.Join(cold, "radv_builtin_shaders", "part0", "cache.db")
	if err := os.MkdirAll(filepath.Dir(builtin), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(builtin, []byte("driver baseline"), 0600); err != nil {
		t.Fatal(err)
	}
	for round := 0; round < 2; round++ {
		hashes, err := prepareReadOnly(dir)
		if err != nil {
			t.Fatal(err)
		}
		if err = seedBuiltinCache(context.Background(), dir); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(dir, "warm", "radv_builtin_shaders", "part0", "cache.db")
		blob, err := os.ReadFile(target)
		if err != nil || string(blob) != "driver baseline" {
			t.Fatal("baseline not fresh", err)
		}
		rw := filepath.Join(dir, "warm", "mesa_shader_cache_db")
		if err = os.MkdirAll(rw, 0700); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(rw, "transient"), []byte("new main cache"), 0600); err != nil {
			t.Fatal(err)
		}
		if err = resetVerificationWrites(dir); err != nil {
			t.Fatal(err)
		}
		if _, err = os.Lstat(rw); !os.IsNotExist(err) {
			t.Fatal("main writes survived", err)
		}
		if _, err = os.Stat(target); err != nil {
			t.Fatal("auxiliary baseline removed", err)
		}
		for path, want := range hashes {
			got, err := digest(path)
			if err != nil || got != want {
				t.Fatal("readonly library changed", err)
			}
		}
		if err = os.WriteFile(target, []byte("warm auxiliary changes"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	blob, err := os.ReadFile(builtin)
	if err != nil || string(blob) != "driver baseline" {
		t.Fatal("cold baseline changed", err)
	}
	if _, err = os.Lstat(filepath.Join(dir, "ready.json")); !os.IsNotExist(err) {
		t.Fatal("preparation published a library", err)
	}
}
