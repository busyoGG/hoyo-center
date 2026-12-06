package shader

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestResumeEvidenceValidation(t *testing.T) {
	for _, mode := range []string{"valid", "wrong-total", "duplicate", "wrong-round", "counters", "external-log", "linked-report", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			d := t.TempDir()
			folder := filepath.Join(d, "verification-evidence-1")
			os.Mkdir(folder, 0700)
			log := filepath.Join(folder, "warm-batch-0000.txt-retained.log")
			os.WriteFile(log, []byte("RESULT total=1 failed=0\nhits = 2, misses = 1\n"), 0600)
			row := VerificationBatchEvidence{Batch: "batch-0000.txt", Round: 1, Complete: true, Hits: 2, Misses: 1, Log: log}
			total := 1
			if mode == "wrong-total" {
				total = 2
			}
			if mode == "wrong-round" {
				row.Round = 2
			}
			if mode == "counters" {
				row.Misses = 0
			}
			if mode == "external-log" {
				row.Log = filepath.Join(t.TempDir(), "other")
			}
			rows := []VerificationBatchEvidence{row}
			if mode == "duplicate" {
				rows = append(rows, row)
			}
			report := struct {
				Round, Total int
				Evidence     []VerificationBatchEvidence
			}{1, total, rows}
			b, _ := json.Marshal(report)
			p := filepath.Join(d, "verification-round-1.json")
			os.WriteFile(p, b, 0600)
			if mode == "linked-report" {
				q := filepath.Join(t.TempDir(), "report")
				os.WriteFile(q, b, 0600)
				os.Remove(p)
				os.Symlink(q, p)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if mode == "cancel" {
				cancel()
			}
			got, err := loadResumeRepairEvidence(ctx, d, 1)
			if mode == "valid" {
				if err != nil || len(got) != 1 {
					t.Fatal(got, err)
				}
			} else if err == nil {
				t.Fatal("accepted invalid evidence")
			}
			if _, err = os.Lstat(filepath.Join(d, "ready.json")); !os.IsNotExist(err) {
				t.Fatal("published")
			}
		})
	}
}

func TestLocalResumeEvidence(t *testing.T) {
	d := os.Getenv("HOYO_TEST_MESA_RUN")
	if d == "" {
		t.Skip("local evidence not supplied")
	}
	rows, err := loadResumeRepairEvidence(context.Background(), d, 13468)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 421 {
		t.Fatal(len(rows))
	}
	t.Logf("validated %d historical batches without driver or task writes", len(rows))
}
