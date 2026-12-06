package shader

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestRebatchPreservesEvidenceAndColdLogs(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOYO_SHADER_BATCH_SIZE", "4096")
	result := Result{BatchSize: 256}
	if err := atomicJSON(filepath.Join(dir, "task.json"), result); err != nil {
		t.Fatal(err)
	}
	lines := make([]string, 5000)
	for i := range lines {
		lines[i] = fmt.Sprintf("vs=%064x", i)
	}
	for start := 0; start < len(lines); start += 256 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("batch-%04d.txt", start)), []byte("old input"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(dir, "warm-batch-0000.txt.log")
	if err := os.WriteFile(log, []byte("hits = 20, misses = 1"+string([]byte{10})+"RESULT total=256 failed=0"+string([]byte{10})), 0600); err != nil {
		t.Fatal(err)
	}
	row, err := retainVerificationLog(dir, "warm", "batch-0000.txt", 1, 256)
	if err != nil {
		t.Fatal(err)
	}
	evidence := filepath.Join(dir, "verification-evidence-1", "row.log.json")
	if err := atomicJSON(evidence, row); err != nil {
		t.Fatal(err)
	}
	cold := filepath.Join(dir, "cold-batch-0000.txt.log")
	os.WriteFile(cold, []byte("original cold log"), 0600)
	repairs, err := rebatchResume(context.Background(), dir, &result, lines)
	if err != nil {
		t.Fatal(err)
	}
	if len(repairs) != 1 || result.BatchSize != 4096 || result.RebatchSourceSize != 256 || taskBatchSize(dir) != 4096 {
		t.Fatalf("wrong rebatch: %+v %+v", result, repairs)
	}
	if _, err := os.Stat(evidence); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "rebatch-256-inputs", "batch-0256.txt")); err != nil {
		t.Fatal(err)
	}
	if err := validateResumeInputs(dir, lines, nil); err != nil {
		t.Fatal(err)
	}
	blob, _ := os.ReadFile(cold)
	if string(blob) != "original cold log" {
		t.Fatal("cold overwritten")
	}
	repairs, err = rebatchResume(context.Background(), dir, &result, lines)
	if err != nil || len(repairs) != 1 {
		t.Fatalf("repeated recovery: %v", err)
	}
}
