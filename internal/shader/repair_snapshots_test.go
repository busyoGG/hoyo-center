package shader

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRepairSnapshots(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "warm", "mesa_shader_cache_sf", "driver", "RADV")
	os.MkdirAll(folder, 0700)
	id := append([]byte("\x01driver\x00RADV\x00\x08"), make([]byte, 8)...)
	old := snapshotFixture(append(bytes.Clone(id), []byte("old")...), 1)
	fresh := snapshotFixture(append(bytes.Clone(id), []byte("new")...), 2)
	idx, data, e := MesaSnapshotFOZ([][]byte{old}, id)
	if e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(folder, "hoyo_pairs_idx.foz"), idx, 0600)
	os.WriteFile(filepath.Join(folder, "hoyo_pairs.foz"), data, 0600)
	evidence := filepath.Join(dir, "verification-evidence-1")
	os.Mkdir(evidence, 0700)
	path := filepath.Join(evidence, "snapshot.db")
	os.WriteFile(path, fresh, 0600)
	manifest, e := snapshotEvidence(dir, []string{path})
	if e != nil {
		t.Fatal(e)
	}
	groups := []VerificationBatchEvidence{{SnapshotFiles: manifest}}
	if e = applyRepairSnapshots(context.Background(), dir, groups); e != nil {
		t.Fatal(e)
	}
	got, e := os.ReadFile(filepath.Join(folder, "hoyo_pairs_idx.foz"))
	if e != nil || len(got) != 144 {
		t.Fatal(len(got), e)
	}
	os.WriteFile(path, old, 0600)
	if e = applyRepairSnapshots(context.Background(), dir, groups); e == nil {
		t.Fatal("accepted changed snapshot")
	}
	os.WriteFile(filepath.Join(dir, "ready.json"), []byte("{}"), 0600)
	if e = applyRepairSnapshots(context.Background(), dir, nil); e == nil {
		t.Fatal("modified ready task")
	}
}

func TestRepairRejectsUnknownDriverAndBadCRC(t *testing.T) {
	for _, mode := range []string{"unknown-driver", "bad-crc"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			folder := filepath.Join(dir, "warm", "mesa_shader_cache_sf", "driver", "RADV")
			os.MkdirAll(folder, 0700)
			identity := append([]byte("\x01driver\x00RADV\x00\x08"), make([]byte, 8)...)
			source := snapshotFixture(append(bytes.Clone(identity), []byte("old")...), 1)
			idx, data, e := MesaSnapshotFOZ([][]byte{source}, identity)
			if e != nil {
				t.Fatal(e)
			}
			indexPath := filepath.Join(folder, "hoyo_pairs_idx.foz")
			dataPath := filepath.Join(folder, "hoyo_pairs.foz")
			os.WriteFile(indexPath, idx, 0600)
			os.WriteFile(dataPath, data, 0600)
			candidateID := bytes.Clone(identity)
			if mode == "unknown-driver" {
				candidateID[1] = 'X'
			}
			blob := snapshotFixture(append(candidateID, []byte("new")...), 2)
			if mode == "bad-crc" {
				blob[len(blob)-1] ^= 1
			}
			evidence := filepath.Join(dir, "verification-evidence-1")
			os.Mkdir(evidence, 0700)
			path := filepath.Join(evidence, "bad.db")
			os.WriteFile(path, blob, 0600)
			manifest, e := snapshotEvidence(dir, []string{path})
			if e != nil {
				t.Fatal(e)
			}
			if e = applyRepairSnapshots(context.Background(), dir, []VerificationBatchEvidence{{SnapshotFiles: manifest}}); e == nil {
				t.Fatal("accepted invalid repair input")
			}
			got, _ := os.ReadFile(indexPath)
			if !bytes.Equal(got, idx) {
				t.Fatal("changed source index on rejection")
			}
			got, _ = os.ReadFile(dataPath)
			if !bytes.Equal(got, data) {
				t.Fatal("changed source data on rejection")
			}
		})
	}
}
