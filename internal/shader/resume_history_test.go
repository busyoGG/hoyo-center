package shader

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestResumeHistoryAccumulatesDistinctAttempts(t *testing.T) {
	dir := t.TempDir()
	parent := filepath.Join(dir, "verification-evidence-1")
	os.Mkdir(parent, 0700)
	reportPath := filepath.Join(dir, "verification-round-1.json")
	save := func(logName string) {
		log := filepath.Join(parent, logName)
		os.WriteFile(log, []byte("RESULT total=1 failed=0\nhits = 2, misses = 1\n"), 0600)
		row := VerificationBatchEvidence{Batch: "batch-0000.txt", Round: 1, Complete: true, Hits: 2, Misses: 1, Log: log}
		b, _ := json.Marshal(struct {
			Round, Total int
			Evidence     []VerificationBatchEvidence
		}{1, 1, []VerificationBatchEvidence{row}})
		os.WriteFile(reportPath, b, 0600)
	}
	save("first.log")
	first, err := archiveResumeReports(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = archiveResumeReports(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	rows, err := loadResumeRepairEvidence(context.Background(), dir, 1)
	if err != nil || len(rows) != 1 {
		t.Fatal("duplicate imported", len(rows), err)
	}
	save("second.log")
	rows, err = loadResumeRepairEvidence(context.Background(), dir, 1)
	if err != nil || len(rows) != 2 {
		t.Fatal("older evidence lost", len(rows), err)
	}
	os.WriteFile(filepath.Join(first, filepath.Base(reportPath)), []byte("modified"), 0600)
	if _, err = loadResumeRepairEvidence(context.Background(), dir, 1); err == nil {
		t.Fatal("accepted changed history")
	}
}

func TestResumeHistoryRejectsLinkedDirectory(t *testing.T) {
	dir := t.TempDir()
	os.Symlink(t.TempDir(), filepath.Join(dir, "verification-history-external"))
	if _, err := loadResumeRepairEvidence(context.Background(), dir, 1); err == nil {
		t.Fatal("accepted history link")
	}
}
