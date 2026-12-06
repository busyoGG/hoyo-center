package shader

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestResumeReportsPreservePreviousAttempts(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "verification-round-1.json")
	os.WriteFile(p, []byte("old evidence"), 0600)
	first, err := archiveResumeReports(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(p, []byte("new attempt"), 0600)
	second, err := archiveResumeReports(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("reused archive")
	}
	for folder, want := range map[string]string{first: "old evidence", second: "new attempt"} {
		b, err := os.ReadFile(filepath.Join(folder, filepath.Base(p)))
		if err != nil || string(b) != want {
			t.Fatal("report lost", err)
		}
		if _, err = os.Stat(filepath.Join(folder, "manifest.json")); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = archiveResumeReports(ctx, dir); err != context.Canceled {
		t.Fatal(err)
	}
	os.Remove(p)
	os.Symlink(filepath.Join(first, filepath.Base(p)), p)
	if _, err = archiveResumeReports(context.Background(), dir); err == nil {
		t.Fatal("accepted linked report")
	}
}
