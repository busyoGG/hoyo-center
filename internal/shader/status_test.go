package shader

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPublishedIdentityChanges(t *testing.T) {
	root := t.TempDir()
	warm := filepath.Join(root, "warm")
	if e := os.Mkdir(warm, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(warm, "hoyo_pairs.foz"), []byte("cache"), 0600); e != nil {
		t.Fatal(e)
	}
	files, e := LibraryHashes(root)
	if e != nil {
		t.Fatal(e)
	}
	id := Identity{Game: "hkrpg", Version: 2, GameVersion: "4.7", ArchiveSHA256: "archive", Tool: "proton", WineSHA256: "wine", D3D11SHA256: "d3d", DXGISHA256: "dxgi", Driver: "radv", ProbeSHA256: "probe"}
	r := Result{State: "ready", Key: Key(id), Identity: id, LibraryFiles: files}
	if e = atomicJSON(filepath.Join(root, "ready.json"), r); e != nil {
		t.Fatal(e)
	}
	before, e := os.ReadFile(filepath.Join(root, "ready.json"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = CheckPublished(root, id); e != nil {
		t.Fatal(e)
	}
	changes := []func(*Identity){func(i *Identity) { i.Game = "bh3" }, func(i *Identity) { i.Driver = "new" }, func(i *Identity) { i.GameVersion = "5.0" }, func(i *Identity) { i.ArchiveSHA256 = "new" }, func(i *Identity) { i.WineSHA256 = "new" }, func(i *Identity) { i.D3D11SHA256 = "new" }, func(i *Identity) { i.DXGISHA256 = "new" }, func(i *Identity) { i.ProbeSHA256 = "new" }}
	for _, change := range changes {
		updated := id
		change(&updated)
		if _, e = CheckPublished(root, updated); e == nil {
			t.Fatal("stale identity accepted", updated)
		}
	}
	after, e := os.ReadFile(filepath.Join(root, "ready.json"))
	if e != nil || string(before) != string(after) {
		t.Fatal("read-only check changed publication")
	}
	r.State = "failed"
	if e = atomicJSON(filepath.Join(root, "ready.json"), r); e != nil {
		t.Fatal(e)
	}
	if _, e = CheckPublished(root, id); e == nil {
		t.Fatal("failed state accepted")
	}
}
