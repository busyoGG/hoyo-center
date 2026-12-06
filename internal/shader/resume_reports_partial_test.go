package shader

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestResumeReportFailureDoesNotExposePartialHistory(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "verification-round-1.json"), []byte("first"), 0600)
	os.Symlink(filepath.Join(t.TempDir(), "absent"), filepath.Join(dir, "verification-round-2.json"))
	pending, err := archiveResumeReports(context.Background(), dir)
	if err == nil {
		t.Fatal("expected second report failure")
	}
	if filepath.Base(pending)[:1] != "." {
		t.Fatal("partial history visible", pending)
	}
	b, e := os.ReadFile(filepath.Join(pending, "verification-round-1.json"))
	if e != nil || string(b) != "first" {
		t.Fatal("partial evidence lost", e)
	}
	os.Remove(filepath.Join(dir, "verification-round-1.json"))
	os.Remove(filepath.Join(dir, "verification-round-2.json"))
	sources, e := resumeReportSources(context.Background(), dir)
	if e != nil || len(sources) != 0 {
		t.Fatal("incomplete staging imported", sources, e)
	}
}
