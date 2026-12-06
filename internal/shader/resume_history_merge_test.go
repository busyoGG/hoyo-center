package shader

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestResumeHistoryKeepsKeysAcrossAttempts(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	identity := append([]byte("\x01driver\x00RADV\x00\x08"), make([]byte, 8)...)
	original := snapshotFixture(append(bytes.Clone(identity), []byte("original")...), 1)
	idx, data, err := MesaSnapshotFOZ([][]byte{original}, identity)
	if err != nil {
		t.Fatal(err)
	}
	library := filepath.Join(dir, "warm", "mesa_shader_cache_sf", "driver", "RADV")
	os.MkdirAll(library, 0700)
	os.WriteFile(filepath.Join(library, "hoyo_pairs_idx.foz"), idx, 0600)
	os.WriteFile(filepath.Join(library, "hoyo_pairs.foz"), data, 0600)
	parent := filepath.Join(dir, "verification-evidence-1")
	os.Mkdir(parent, 0700)
	for _, attempt := range []string{"older", "newer"} {
		log := filepath.Join(parent, attempt+".log")
		os.WriteFile(log, []byte("RESULT total=1 failed=0\nhits = 0, misses = 1\n"), 0600)
		snapshot := filepath.Join(parent, attempt+".db")
		key := byte(2)
		if attempt == "newer" {
			key = 3
		}
		payload := snapshotFixture(append(bytes.Clone(identity), []byte(attempt)...), key)
		os.WriteFile(snapshot, payload, 0600)
		files, e := snapshotEvidence(dir, []string{snapshot})
		if e != nil {
			t.Fatal(e)
		}
		row := VerificationBatchEvidence{Batch: "batch-0000.txt", Round: 1, Complete: true, Misses: 1, Log: log, Snapshots: []string{snapshot}, SnapshotFiles: files}
		b, e := json.Marshal(struct {
			Round, Total int
			Evidence     []VerificationBatchEvidence
		}{1, 1, []VerificationBatchEvidence{row}})
		if e != nil {
			t.Fatal(e)
		}
		os.WriteFile(filepath.Join(dir, "verification-round-1.json"), b, 0600)
		if _, e = archiveResumeReports(ctx, dir); e != nil {
			t.Fatal(e)
		}
	}
	rows, err := loadResumeRepairEvidence(ctx, dir, 1)
	if err != nil || len(rows) != 2 {
		t.Fatal(len(rows), err)
	}
	if err = applyRepairSnapshots(ctx, dir, rows); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(library, "hoyo_pairs_idx.foz"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 16+3*64 {
		t.Fatalf("lost historical key: %d bytes", len(got))
	}
	// Reapplying the same complete history is idempotent.
	if err = applyRepairSnapshots(ctx, dir, rows); err != nil {
		t.Fatal(err)
	}
	again, err := os.ReadFile(filepath.Join(library, "hoyo_pairs_idx.foz"))
	if err != nil || !bytes.Equal(got, again) {
		t.Fatal("duplicate history changed library", err)
	}
	if _, err = os.Lstat(filepath.Join(dir, "ready.json")); !os.IsNotExist(err) {
		t.Fatal("published without driver verification")
	}
}
