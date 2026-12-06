package shader

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLibraryIntegrity(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "warm", "driver")
	if e := os.MkdirAll(root, 0700); e != nil {
		t.Fatal(e)
	}
	library := filepath.Join(root, "hoyo_pairs.foz")
	if e := os.WriteFile(library, []byte("verified cache"), 0600); e != nil {
		t.Fatal(e)
	}
	hashes, e := LibraryHashes(dir)
	if e != nil {
		t.Fatal(e)
	}
	if e = ValidateLibrary(dir, hashes); e != nil {
		t.Fatal(e)
	}
	if e = ValidateLibrary(dir, nil); e == nil {
		t.Fatal("missing old manifest accepted")
	}
	if e = os.WriteFile(filepath.Join(root, "rw.data"), []byte("writes are separate"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = ValidateLibrary(dir, hashes); e != nil {
		t.Fatal("RW files affected RO identity", e)
	}
	if e = os.WriteFile(library, []byte("tampered"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = ValidateLibrary(dir, hashes); e == nil {
		t.Fatal("mutation accepted")
	}
	if e = os.Remove(library); e != nil {
		t.Fatal(e)
	}
	if e = ValidateLibrary(dir, hashes); e == nil {
		t.Fatal("missing library accepted")
	}
}
func TestLibraryRejectsLinksAndExtraFiles(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "warm")
	if e := os.Mkdir(root, 0700); e != nil {
		t.Fatal(e)
	}
	library := filepath.Join(root, "hoyo_pairs.foz")
	if e := os.WriteFile(library, []byte("cache"), 0600); e != nil {
		t.Fatal(e)
	}
	hashes, e := LibraryHashes(dir)
	if e != nil {
		t.Fatal(e)
	}
	extra := filepath.Join(root, "hoyo_pairs_idx.foz")
	if e = os.WriteFile(extra, []byte("added"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = ValidateLibrary(dir, hashes); e == nil {
		t.Fatal("extra library accepted")
	}
	if e = os.Remove(extra); e != nil {
		t.Fatal(e)
	}
	if e = os.Remove(library); e != nil {
		t.Fatal(e)
	}
	external := filepath.Join(t.TempDir(), "external")
	if e = os.WriteFile(external, []byte("cache"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(external, library); e != nil {
		t.Fatal(e)
	}
	if _, e = LibraryHashes(dir); e == nil {
		t.Fatal("external library accepted")
	}
}
