package shader

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestArchiveValidation(t *testing.T) {
	root := t.TempDir()
	hash := sha256.Sum256([]byte("dxbc-fixture"))
	h := hex.EncodeToString(hash[:])
	os.WriteFile(filepath.Join(root, h+".dxbc"), []byte("dxbc-fixture"), 0600)
	list := filepath.Join(root, "pre-raster-chains.txt")
	os.WriteFile(list, []byte("vs="+h+" gs="+h), 0600)
	lines, files, _, err := archive(root)
	if err != nil || len(lines) != 1 || len(files) != 1 {
		t.Fatal(lines, files, err)
	}
	os.WriteFile(filepath.Join(root, h+".dxbc"), []byte("modified"), 0600)
	if _, _, _, err = archive(root); err == nil {
		t.Fatal("accepted changed DXBC")
	}
}
func TestOrdinaryStageArchive(t *testing.T) {
	root := t.TempDir()
	data := []byte("fixture")
	sum := sha256.Sum256(data)
	h := hex.EncodeToString(sum[:])
	if err := os.WriteFile(filepath.Join(root, h+".dxbc"), data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"vs", "ps", "cs"} {
		if err := os.WriteFile(filepath.Join(root, "pre-raster-chains.txt"), []byte(stage+"="+h), 0600); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := archive(root); err != nil {
			t.Fatalf("%s: %v", stage, err)
		}
	}
	a := Identity{Game: "hk4e", Version: 2}
	b := a
	b.Game = "bh3"
	if Key(a) == Key(b) {
		t.Fatal("different games share cache identity")
	}
}
func TestWarmLog(t *testing.T) {
	p := filepath.Join(t.TempDir(), "run.log")
	for _, tc := range []struct {
		s  string
		ok bool
	}{
		{"RESULT total=32 failed=0\nMESA: hits = 64, misses = 0\nMESA: hits = 0, misses = 2", false},
		{"RESULT total=32 failed=0\nMESA: hits = 13, misses = 765", false},
		{"RESULT total=31 failed=0\nMESA: hits = 64, misses = 0", false},
		{"RESULT total=32 failed=0\nerr: pipeline failed\nMESA: hits = 64, misses = 0", false},
	} {
		os.WriteFile(p, []byte(tc.s), 0600)
		err := checkLog(p, 32, true)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.s, err)
		}
	}
}
func TestIdentityInvalidation(t *testing.T) {
	a := Identity{Version: 1, Driver: "Mesa A", D3D11SHA256: "a", ArchiveSHA256: "x"}
	b := a
	b.Driver = "Mesa B"
	if Key(a) == Key(b) {
		t.Fatal("driver change ignored")
	}
	b = a
	b.D3D11SHA256 = "b"
	if Key(a) == Key(b) {
		t.Fatal("DXVK change ignored")
	}
}
func TestCanceledRunCreatesNothing(t *testing.T) {
	r := filepath.Join(t.TempDir(), "missing")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Run(ctx, Options{CacheRoot: r}, nil)
	if err != context.Canceled {
		t.Fatal(err)
	}
	if _, err = os.Stat(r); !os.IsNotExist(err) {
		t.Fatal("canceled job created directory")
	}
}
func TestReadOnlyLibrary(t *testing.T) {
	r := t.TempDir()
	cold := filepath.Join(r, "cold/mesa_shader_cache_sf/driver/RADV")
	os.MkdirAll(cold, 0700)
	os.WriteFile(filepath.Join(cold, "foz_cache.foz"), []byte("library"), 0600)
	os.WriteFile(filepath.Join(cold, "foz_cache_idx.foz"), []byte("index"), 0600)
	m, err := prepareReadOnly(r)
	if err != nil || len(m) != 2 {
		t.Fatal(m, err)
	}
	for p, h := range m {
		got, e := digest(p)
		if e != nil || got != h {
			t.Fatal(p, e)
		}
	}
}

func TestVerificationWritesReset(t *testing.T) {
	dir := t.TempDir()
	warm := filepath.Join(dir, "warm")
	if e := os.MkdirAll(filepath.Join(warm, "mesa_shader_cache_db", "part0"), 0700); e != nil {
		t.Fatal(e)
	}
	ro := filepath.Join(warm, "hoyo_pairs.foz")
	if e := os.WriteFile(ro, []byte("read-only evidence"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := resetVerificationWrites(dir); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(warm, "mesa_shader_cache_db")); !os.IsNotExist(e) {
		t.Fatal("writable cache survived", e)
	}
	if b, e := os.ReadFile(ro); e != nil || string(b) != "read-only evidence" {
		t.Fatal("RO library changed", e)
	}
	other := t.TempDir()
	linked := t.TempDir()
	if e := os.Symlink(other, filepath.Join(linked, "warm")); e != nil {
		t.Fatal(e)
	}
	if e := resetVerificationWrites(linked); e == nil {
		t.Fatal("accepted symlink")
	}
}

func TestArchiveCombinesOrdinaryAndPairedStages(t *testing.T) {
	root := t.TempDir()
	sum := sha256.Sum256([]byte("fixture"))
	h := hex.EncodeToString(sum[:])
	if e := os.WriteFile(filepath.Join(root, h+".dxbc"), []byte("fixture"), 0600); e != nil {
		t.Fatal(e)
	}
	for name, line := range map[string]string{"ordinary-stages.txt": "ps=" + h, "pre-raster-chains.txt": "vs=" + h + " gs=" + h} {
		if e := os.WriteFile(filepath.Join(root, name), []byte(line), 0600); e != nil {
			t.Fatal(e)
		}
	}
	lines, _, _, e := archive(root)
	if e != nil || len(lines) != 2 {
		t.Fatal(lines, e)
	}
}

func TestResumeValidatesActualInputs(t *testing.T) {
	dir := t.TempDir()
	b := []byte("fixture")
	sum := sha256.Sum256(b)
	h := hex.EncodeToString(sum[:])
	line := "vs=" + h
	if e := os.Mkdir(filepath.Join(dir, "dxbc"), 0700); e != nil {
		t.Fatal(e)
	}
	bytecode := filepath.Join(dir, "dxbc", h+".dxbc")
	if e := os.WriteFile(bytecode, b, 0600); e != nil {
		t.Fatal(e)
	}
	batch := filepath.Join(dir, "batch-0000.txt")
	if e := os.WriteFile(batch, []byte(line+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	files := map[string]string{h: "unused source path"}
	if e := validateResumeInputs(dir, []string{line}, files); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(batch, []byte("altered"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := validateResumeInputs(dir, []string{line}, files); e == nil {
		t.Fatal("changed batch accepted")
	}
	if e := os.WriteFile(batch, []byte(line+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(bytecode, []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := validateResumeInputs(dir, []string{line}, files); e == nil {
		t.Fatal("changed bytecode accepted")
	}
}

func TestReadOnlyRejectsSymlink(t *testing.T) {
	for _, directory := range []bool{false, true} {
		root := t.TempDir()
		cold := filepath.Join(root, "cold")
		if err := os.Mkdir(cold, 0700); err != nil {
			t.Fatal(err)
		}
		target := t.TempDir()
		if !directory {
			target = filepath.Join(target, "private")
			if err := os.WriteFile(target, []byte("not task cache"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(target, filepath.Join(cold, "foz_cache.foz")); err != nil {
			t.Fatal(err)
		}
		if _, err := prepareReadOnly(root); err == nil {
			t.Fatal("accepted linked cold cache", directory)
		}
	}
}

func TestTessellationGeometryChainShape(t *testing.T) {
	root := t.TempDir()
	b := []byte("shape-fixture")
	h := sha256.Sum256(b)
	hash := hex.EncodeToString(h[:])
	if e := os.WriteFile(filepath.Join(root, hash+".dxbc"), b, 0600); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(root, "pre-raster-chains.txt")
	for _, shape := range []struct {
		line  string
		valid bool
	}{
		{"vs=" + hash + " hs=" + hash + " ds=" + hash + " gs=" + hash, true},
		{"vs=" + hash + " hs=" + hash + " gs=" + hash, false},
		{"vs=" + hash + " ds=" + hash + " gs=" + hash, false},
		{"vs=" + hash + " gs=" + hash + " hs=" + hash + " ds=" + hash, false},
	} {
		if e := os.WriteFile(path, []byte(shape.line), 0600); e != nil {
			t.Fatal(e)
		}
		_, _, _, e := archive(root)
		if (e == nil) != shape.valid {
			t.Fatalf("%s valid=%v err=%v", shape.line, shape.valid, e)
		}
	}
}

func TestD3D12CannotPublishThroughD3D11Backend(t *testing.T) {
	options := Options{Game: "nap", CacheRoot: filepath.Join(t.TempDir(), "must-not-create")}
	if _, _, _, _, err := normalize(options); err == nil {
		t.Fatal("accepted D3D12 game as D3D11")
	}
	if _, err := Run(context.Background(), options, nil); err == nil {
		t.Fatal("D3D12 reached D3D11 runner")
	}
	if _, err := os.Stat(options.CacheRoot); !os.IsNotExist(err) {
		t.Fatal("D3D12 rejection created cache", err)
	}
}

func TestExecuteRejectsUnknownPhaseBeforeWrites(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	if err := execute(context.Background(), dir, "/not-a-tool", "unknown", nil); err == nil {
		t.Fatal("unknown phase executed")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("unknown phase touched task directory")
	}
}
