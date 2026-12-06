package shader

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestResumeMergesEvidenceBeforeFirstVerificationProcess(t *testing.T) {
	dir := t.TempDir()
	cold := filepath.Join(dir, "cold", "mesa_shader_cache_sf", "driver", "RADV")
	os.MkdirAll(cold, 0700)
	identity := append([]byte("\x01driver\x00RADV\x00\x08"), make([]byte, 8)...)
	original := snapshotFixture(append(bytes.Clone(identity), []byte("original")...), 1)
	addition := snapshotFixture(append(bytes.Clone(identity), []byte("previous missing")...), 2)
	idx, data, err := MesaSnapshotFOZ([][]byte{original}, identity)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(cold, "foz_cache_idx.foz"), idx, 0600)
	os.WriteFile(filepath.Join(cold, "foz_cache.foz"), data, 0600)
	folder := filepath.Join(dir, "verification-evidence-1")
	os.Mkdir(folder, 0700)
	snapshot := filepath.Join(folder, "retained.db")
	os.WriteFile(snapshot, addition, 0600)
	evidence, err := snapshotEvidence(dir, []string{snapshot})
	if err != nil {
		t.Fatal(err)
	}
	repairs := []VerificationBatchEvidence{{SnapshotFiles: evidence}}
	calls := 0
	run := func(ctx context.Context, d, tool, phase string, args []string) error {
		calls++
		if phase != "warm" {
			t.Fatal("unneeded cold compilation", phase)
		}
		b, err := os.ReadFile(filepath.Join(d, "warm", "mesa_shader_cache_sf", "driver", "RADV", "hoyo_pairs_idx.foz"))
		if err != nil || len(b) != 144 {
			t.Fatal("historical key not merged before first process", err)
		}
		if err = resetVerificationWrites(d); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(d, "warm-"+args[0]+".log"), []byte("RESULT total=1 failed=0\nhits = 2, misses = 0\n"), 0600)
	}
	if err = verifyBatchesWithRepairs(context.Background(), dir, "unused", 1, func(Progress) {}, run, repairs); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	got, err := os.ReadFile(filepath.Join(cold, "foz_cache.foz"))
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("cold changed", err)
	}
	if _, err = os.Lstat(filepath.Join(dir, "ready.json")); !os.IsNotExist(err) {
		t.Fatal("verification published")
	}
}
