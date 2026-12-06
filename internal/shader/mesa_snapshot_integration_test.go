package shader

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// Explicit offline evidence check; never starts Wine or modifies its inputs.
// Set HOYO_MESA_SNAPSHOT_FIXTURE to a captured DB to exercise real local data.
func TestCapturedMesaSnapshotOffline(t *testing.T) {
	path := os.Getenv("HOYO_MESA_SNAPSHOT_FIXTURE")
	if path == "" {
		t.Skip("optional local captured evidence")
	}
	st, e := os.Lstat(path)
	if e != nil {
		t.Fatal(e)
	}
	if !st.Mode().IsRegular() || st.Size() > 64*1024*1024 {
		t.Fatal("invalid fixture")
	}
	blob, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	if len(blob) < 60 {
		t.Fatal("missing complete entry")
	}
	size := int(binary.LittleEndian.Uint32(blob[56:60]))
	if size > len(blob)-60 {
		t.Fatal("truncated entry")
	}
	payload := blob[60 : 60+size]
	end := 1
	for i := 0; i < 2; i++ {
		if end >= len(payload) {
			t.Fatal("truncated identity")
		}
		n := bytes.IndexByte(payload[end:], 0)
		if n < 0 {
			t.Fatal("invalid identity")
		}
		end += n + 1
	}
	if end+9 > len(payload) {
		t.Fatal("truncated identity flags")
	}
	idx, data, e := MesaSnapshotFOZ([][]byte{blob}, payload[:end+9])
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	for name, b := range map[string][]byte{"capture_idx.foz": idx, "capture.foz": data} {
		if e = os.WriteFile(filepath.Join(dir, name), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	if len(idx) <= 16 || (len(idx)-16)%64 != 0 {
		t.Fatal("invalid generated index")
	}
	if source := os.Getenv("HOYO_MESA_FOZ_INDEX_FIXTURE"); source != "" {
		sourceData := filepath.Join(filepath.Dir(source), "hoyo_pairs.foz")
		for _, p := range []string{source, sourceData} {
			st, e := os.Lstat(p)
			if e != nil || !st.Mode().IsRegular() || st.Size() > 64*1024*1024 {
				t.Fatal("unsafe source FOZ")
			}
		}
		sourceIndexBytes, e := os.ReadFile(source)
		if e != nil {
			t.Fatal(e)
		}
		sourceDataBytes, e := os.ReadFile(sourceData)
		if e != nil {
			t.Fatal(e)
		}
		mergedIdx, mergedData, e := MergeMesaSnapshots(sourceIndexBytes, sourceDataBytes, [][]byte{blob}, payload[:end+9])
		if e != nil {
			t.Fatal(e)
		}
		t.Logf("actual source merge: %d -> %d entries, %d bytes; driver-use pending", (len(sourceIndexBytes)-16)/64, (len(mergedIdx)-16)/64, len(mergedData))
	}
	t.Logf("validated actual captured DB: %d entries, %d FOZ bytes; no driver-use claim", (len(idx)-16)/64, len(data))
}
