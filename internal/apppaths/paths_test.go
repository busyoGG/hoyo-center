package apppaths

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMigrationRetainsDataAndReferences(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, v := range []struct{ key, dir string }{{"XDG_CONFIG_HOME", ".config"}, {"XDG_STATE_HOME", ".local/state"}, {"XDG_DATA_HOME", ".local/share"}} {
		t.Setenv(v.key, filepath.Join(home, v.dir))
	}
	legacy := filepath.Join(home, "old")
	put := func(p, s string) {
		t.Helper()
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	put(filepath.Join(legacy, "config.json"), `{"workDir":".","cacheDir":"cache","threads":7}`)
	put(filepath.Join(legacy, "games.json"), `[{"code":"nap","dir":"game","config":"game/config.ini"}]`)
	put(filepath.Join(legacy, "cache", "chunks", "part"), "cache")
	put(filepath.Join(home, ".config/hoyo-center/launch.json"), "profiles")
	put(filepath.Join(home, ".local/state/hoyo-center/playtime.sqlite3"), "playtime")
	put(filepath.Join(home, ".local/share/hoyo-center/shaders/library"), "shader")
	// A prior interrupted run or an updater lock may have created a destination.
	put(filepath.Join(State(), "locks/nap.lock"), "")
	for i := 0; i < 2; i++ {
		r, e := Prepare(legacy)
		if e != nil || r != Root() {
			t.Fatal(r, e)
		}
	}
	for p, want := range map[string]string{filepath.Join(Config(), "launch.json"): "profiles", filepath.Join(State(), "playtime.sqlite3"): "playtime", filepath.Join(Data(), "shaders/library"): "shader", Path("chunks/part"): "cache"} {
		b, e := os.ReadFile(p)
		if e != nil || string(b) != want {
			t.Fatal(p, string(b), e)
		}
	}
	if _, e := os.Lstat(filepath.Join(home, ".local/state/hoyo-center")); !os.IsNotExist(e) {
		t.Fatal("old path retained", e)
	}
	var e error
	b, _ := os.ReadFile(Path("config.json"))
	var cfg map[string]any
	if e = json.Unmarshal(b, &cfg); e != nil || cfg["threads"] != float64(7) || cfg["cacheDir"] != Root() {
		t.Fatal(string(b), e)
	}
	b, _ = os.ReadFile(Path("games.json"))
	var games []map[string]any
	if e = json.Unmarshal(b, &games); e != nil || games[0]["dir"] != filepath.Join(legacy, "game") {
		t.Fatal(string(b), e)
	}
}
func TestMigrationNeverOverwritesConflicts(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "old"), filepath.Join(dir, "new")
	for p, v := range map[string]string{src: "old", dst: "new"} {
		if e := os.WriteFile(p, []byte(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if e := relocate(src, dst); e == nil {
		t.Fatal("overwrote conflict")
	}
	for p, want := range map[string]string{src: "old", dst: "new"} {
		b, e := os.ReadFile(p)
		if e != nil || string(b) != want {
			t.Fatal(p, e)
		}
	}
}
