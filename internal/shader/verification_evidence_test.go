package shader

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestVerificationEvidenceRetainsEveryStatsLine(t *testing.T) {
	dir := t.TempDir()
	name := "batch-0000.txt"
	source := filepath.Join(dir, "warm-"+name+".log")
	first := `RESULT total=32 failed=0
MESA: hits = 14, misses = 12
MESA: hits = 5, misses = 0
`
	if err := os.WriteFile(source, []byte(first), 0600); err != nil {
		t.Fatal(err)
	}
	evidence, err := retainVerificationLog(dir, "warm", name, 1, 32)
	if err != nil {
		t.Fatal(err)
	}
	if evidence.LogBytes != int64(len(first)) || evidence.LogSHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(first))) {
		t.Fatal("missing log integrity", evidence)
	}
	if !evidence.Complete || evidence.Hits != 19 || evidence.Misses != 12 {
		t.Fatal(evidence)
	}
	os.WriteFile(source, []byte(`RESULT total=32 failed=0
hits = 99, misses = 0
`), 0600)
	second, err := retainVerificationLog(dir, "warm", name, 1, 32)
	if err != nil {
		t.Fatal(err)
	}
	if second.Log == evidence.Log {
		t.Fatal("overwrote earlier evidence")
	}
	blob, err := os.ReadFile(evidence.Log)
	if err != nil || string(blob) != first {
		t.Fatal("old evidence changed", err)
	}
}

func TestVerificationEvidenceRejectsLinkedDirectory(t *testing.T) {
	dir := t.TempDir()
	other := t.TempDir()
	os.WriteFile(filepath.Join(dir, "warm-batch-0000.txt.log"), []byte("RESULT total=1 failed=0"), 0600)
	if err := os.Symlink(other, filepath.Join(dir, "verification-evidence-1")); err != nil {
		t.Fatal(err)
	}
	if _, err := retainVerificationLog(dir, "warm", "batch-0000.txt", 1, 1); err == nil {
		t.Fatal("accepted external directory")
	}
	entries, _ := os.ReadDir(other)
	if len(entries) != 0 {
		t.Fatal("wrote outside task")
	}
}

func TestVerificationEvidenceRejectsUnsafeSourceAndNames(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(t.TempDir(), "external.log")
	os.WriteFile(other, []byte("secret"), 0600)
	os.Symlink(other, filepath.Join(dir, "warm-batch-0000.txt.log"))
	if _, err := retainVerificationLog(dir, "warm", "batch-0000.txt", 1, 1); err == nil {
		t.Fatal("accepted linked source")
	}
	for _, name := range []string{"../outside", "a/b"} {
		if _, err := retainVerificationLog(dir, "warm", name, 1, 1); err == nil {
			t.Fatal("accepted unsafe name")
		}
	}
}
