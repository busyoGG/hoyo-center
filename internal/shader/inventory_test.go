package shader

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func fixtureStage(stage uint32) []byte {
	b := make([]byte, 52)
	copy(b, "DXBC")
	binary.LittleEndian.PutUint32(b[24:], 52)
	binary.LittleEndian.PutUint32(b[28:], 1)
	binary.LittleEndian.PutUint32(b[32:], 36)
	copy(b[36:], "SHDR")
	binary.LittleEndian.PutUint32(b[40:], 8)
	binary.LittleEndian.PutUint32(b[44:], stage<<16|0x50)
	return b
}
func TestInventoryPreservesCoverageBoundary(t *testing.T) {
	root := t.TempDir()
	for _, stage := range []uint32{0, 1, 2, 3, 4, 5} {
		b := fixtureStage(stage)
		h := sha256.Sum256(b)
		if err := os.WriteFile(filepath.Join(root, hex.EncodeToString(h[:])+".dxbc"), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	inv, e := BuildInventory(root)
	if e != nil {
		t.Fatal(e)
	}
	if inv.Files != 6 || len(inv.MissingStagePairing) != 3 || inv.Stages["cs"] != 1 {
		t.Fatal(inv)
	}
	_, e = os.ReadFile(filepath.Join(root, "ordinary-stages.txt"))
	if e != nil {
		t.Fatal(e)
	}
	lines, _, _, e := archive(root)
	if e != nil || len(lines) != 3 {
		t.Fatal(lines, e)
	}
	bad := fixtureStage(0)
	binary.LittleEndian.PutUint32(bad[32:], 1000)
	if _, e = BytecodeStage(bad); e == nil {
		t.Fatal("invalid chunk accepted")
	}
}

func TestInventoryDoesNotOverwriteStagePairs(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "pre-raster-chains.txt")
	original := []byte(`special stage manifest must survive inventory`)
	if e := os.WriteFile(p, original, 0600); e != nil {
		t.Fatal(e)
	}
	b := fixtureStage(0)
	hash := sha256.Sum256(b)
	if e := os.WriteFile(filepath.Join(root, hex.EncodeToString(hash[:])+".dxbc"), b, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := BuildInventory(root); e != nil {
		t.Fatal(e)
	}
	if got, e := os.ReadFile(p); e != nil || string(got) != string(original) {
		t.Fatal("stage pairs overwritten", e)
	}
}
