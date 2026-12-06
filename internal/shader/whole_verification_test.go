package shader

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWholeArchiveVerificationAndResume(t *testing.T) {
	const total = 8193
	dir := t.TempDir()
	if err := atomicJSON(filepath.Join(dir, "task.json"), Result{BatchSize: 4096, VerificationBatchSize: total}); err != nil {
		t.Fatal(err)
	}
	os.Mkdir(filepath.Join(dir, "cold"), 0700)
	for _, name := range []string{"foz_cache.foz", "foz_cache_idx.foz"} {
		os.WriteFile(filepath.Join(dir, "cold", name), fozMagic, 0600)
	}
	for start := 0; start < total; start += 4096 {
		var input strings.Builder
		for i := start; i < min(start+4096, total); i++ {
			fmt.Fprintf(&input, "vs=%064x\n", i)
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("batch-%04d.txt", start)), []byte(input.String()), 0600); err != nil {
			t.Fatal(err)
		}
	}
	calls := 0
	run := func(_ context.Context, dir, tool, phase string, args []string) error {
		calls++
		if phase != "warm" || args[0] != "verify-batch-0000.txt" {
			return fmt.Errorf("unexpected command %s %v", phase, args)
		}
		input, err := os.ReadFile(filepath.Join(dir, args[0]))
		if err != nil {
			return err
		}
		if strings.Count(string(input), "\n") != total {
			return fmt.Errorf("wrong whole count")
		}
		return os.WriteFile(filepath.Join(dir, "warm-"+args[0]+".log"), []byte(fmt.Sprintf("hits = %d, misses = 0\nRESULT total=%d failed=0\n", total, total)), 0600)
	}
	if err := verifyBatchesUsing(context.Background(), dir, "unused", total, func(Progress) {}, run); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("wanted one fresh process, got %d", calls)
	}
	if _, err := loadResumeRepairEvidence(context.Background(), dir, total); err != nil {
		t.Fatal(err)
	}
	if taskBatchSize(dir) != 4096 {
		t.Fatal("cold partition changed")
	}
}
