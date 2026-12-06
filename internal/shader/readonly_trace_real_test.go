package shader

import (
	"os"
	"path/filepath"
	"testing"
)

// Opt-in CPU-only audit of a task's existing strace; never invokes a driver.
func TestLocalReadOnlyTraceEvidence(t *testing.T) {
	dir := os.Getenv("HOYO_TEST_MESA_RUN")
	if dir == "" {
		t.Skip("no local trace evidence supplied")
	}
	paths, err := filepath.Glob(filepath.Join(dir, "open-batch-*.txt.log"))
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	var completed []string
	for _, path := range paths {
		// Only completed batches: the current trace may still be being written.
		name := filepath.Base(path)
		batch := name[len("open-") : len(name)-len(".log")]
		evidence, err := filepath.Glob(filepath.Join(dir, "verification-evidence-1", "warm-"+batch+"-*.log.json"))
		if err != nil {
			t.Fatal(err)
		}
		if len(evidence) == 0 {
			continue
		}
		completed = append(completed, path)
	}
	if len(completed) > 4 {
		completed = append([]string{completed[0]}, completed[len(completed)-3:]...)
	}
	for _, path := range completed {
		blob, err := readRepairFile(path, 64*1024*1024)
		if err != nil {
			t.Fatal(err)
		}
		if !confirmedReadOnlyLibraryOpen(blob, filepath.Join(dir, "warm")) {
			t.Fatalf("no successful readonly data open: %s", path)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no completed local batch traces")
	}
	t.Logf("%d sampled completed existing traces confirm successful read-only data-library opens; no driver executed", checked)
}
