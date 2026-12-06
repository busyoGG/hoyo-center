package shader

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Opt-in local evidence check: no driver, Wine, or filesystem writes.
// All paths are operator supplied, never discovered from user game caches.
func TestLocalMesaMergeEvidence(t *testing.T) {
	root := os.Getenv("HOYO_TEST_MESA_EVIDENCE")
	source := os.Getenv("HOYO_TEST_MESA_SOURCE")
	if root == "" || source == "" {
		t.Skip("local evidence not supplied")
	}
	snapshots, err := filepath.Glob(filepath.Join(root, "bh3-main-write-evidence", "*.db"))
	if err != nil || len(snapshots) != 2 {
		t.Fatal(snapshots, err)
	}
	var blobs [][]byte
	for _, p := range snapshots {
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		blobs = append(blobs, b)
	}
	identity, e := mesaPayloadIdentity(blobs[0][60:])
	if e != nil {
		t.Fatal(e)
	}
	idx, e := os.ReadFile(source + "_idx.foz")
	if e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(source + ".foz")
	if e != nil {
		t.Fatal(e)
	}
	before := sha256.Sum256(data)
	mergedIdx, mergedData, e := MergeMesaSnapshots(idx, data, blobs, identity)
	if e != nil {
		t.Fatal(e)
	}
	wantIdx, e := os.ReadFile(filepath.Join(root, "bh3-candidate-library", "candidate_idx.foz"))
	if e != nil {
		t.Fatal(e)
	}
	wantData, e := os.ReadFile(filepath.Join(root, "bh3-candidate-library", "candidate.foz"))
	if e != nil {
		t.Fatal(e)
	}
	entries := func(index, data []byte) map[string][]byte {
		result := map[string][]byte{}
		for p := 16; p < len(index); p += 64 {
			off := binary.LittleEndian.Uint64(index[p+56:])
			n := binary.LittleEndian.Uint32(data[off:])
			result[string(index[p:p+40])] = data[off+16 : off+16+uint64(n)]
		}
		return result
	}
	got, want := entries(mergedIdx, mergedData), entries(wantIdx, wantData)
	if len(got) != len(want) {
		t.Fatal("entry count differs", len(got), len(want))
	}
	for key, payload := range want {
		if !bytes.Equal(got[key], payload) {
			t.Fatal("payload differs", key)
		}
	}
	if sha256.Sum256(data) != before {
		t.Fatal("source bytes mutated")
	}
	t.Log(fmt.Sprintf("Go merge matches independently built candidate: %d entries, additions=%d; source SHA256=%x", len(got), len(got)-(len(idx)-16)/64, before))
}
