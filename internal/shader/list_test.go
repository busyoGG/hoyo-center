package shader

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPublishedCatalogue(t *testing.T) {
	root := t.TempDir()
	create := func(name, game, state string, when int64) string {
		t.Helper()
		dir := filepath.Join(root, name)
		if e := os.Mkdir(dir, 0700); e != nil {
			t.Fatal(e)
		}
		id := Identity{Game: game}
		r := Result{Identity: id, Key: Key(id), State: state, Directory: "untrusted path", Finished: time.Unix(when, 0)}
		if e := atomicJSON(filepath.Join(dir, "ready.json"), r); e != nil {
			t.Fatal(e)
		}
		return dir
	}
	older := create("older", "hkrpg", "ready", 1)
	newer := create("newer", "hkrpg", "ready", 2)
	create("failed", "hkrpg", "failed", 3)
	create("other", "bh3", "ready", 4)
	if e := os.Symlink(newer, filepath.Join(root, "linked")); e != nil {
		t.Fatal(e)
	}
	malformed := create("broken", "hkrpg", "ready", 5)
	if e := os.WriteFile(filepath.Join(malformed, "ready.json"), []byte("not JSON"), 0600); e != nil {
		t.Fatal(e)
	}
	rows, e := Published(root, "hkrpg")
	if e != nil || len(rows) != 2 {
		t.Fatal(rows, e)
	}
	if rows[0].Directory != newer || rows[1].Directory != older {
		t.Fatal("wrong order or trusted serialized path", rows)
	}
	missing := filepath.Join(root, "missing")
	rows, e = Published(missing, "hkrpg")
	if e != nil || len(rows) != 0 {
		t.Fatal(rows, e)
	}
	if _, e = os.Stat(missing); !os.IsNotExist(e) {
		t.Fatal("catalogue created cache")
	}
}
