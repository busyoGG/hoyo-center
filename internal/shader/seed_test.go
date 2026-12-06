package shader

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSeedDX11RetainsSource(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(src, "warm", "ns"), 0700)
	os.WriteFile(filepath.Join(src, "warm", "ns", "hoyo_pairs.foz"), []byte("seed"), 0600)
	os.Mkdir(filepath.Join(dst, "dxbc"), 0700)
	tmp := filepath.Join(dst, "code")
	os.WriteFile(tmp, []byte("code"), 0600)
	h, _ := digest(tmp)
	os.Rename(tmp, filepath.Join(dst, "dxbc", h+".dxbc"))
	line := "cs=" + h
	os.WriteFile(filepath.Join(src, "batch-0000.txt"), []byte(line+string(rune(10))), 0600)
	hashes, e := LibraryHashes(src)
	if e != nil {
		t.Fatal(e)
	}
	id := Identity{Game: "nap", Version: 3, Backend: D3D11Backend, Driver: "fixture", ArchiveSHA256: "old"}
	r := Result{State: "ready", Identity: id, Key: Key(id), Chains: 1, BatchSize: 4096, LibraryFiles: hashes}
	if e = atomicJSON(filepath.Join(src, "ready.json"), r); e != nil {
		t.Fatal(e)
	}
	next := id
	next.ArchiveSHA256 = "next"
	rows, e := seedColdLibrary(context.Background(), src, dst, next, []string{line, "cs=extra"})
	if e != nil || len(rows) != 1 || !rows[line] {
		t.Fatal(rows, e)
	}
	if e = ValidateLibrary(src, hashes); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(filepath.Join(dst, "cold", "ns", "foz_cache.foz"))
	if e != nil || string(b) != "seed" {
		t.Fatal(string(b), e)
	}
	next.Driver = "different"
	if _, e = seedColdLibrary(context.Background(), src, t.TempDir(), next, []string{line}); e == nil {
		t.Fatal("accepted different driver")
	}
	if _, e = seedColdLibrary(context.Background(), src, t.TempDir(), id, []string{"cs=other"}); e == nil {
		t.Fatal("accepted missing input")
	}
}
