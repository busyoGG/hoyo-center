package shader

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestFastBatchEvidenceAndResume(t *testing.T) {
	for _, size := range []int{256, 1024, 2048, 4096} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			t.Setenv("HOYO_SHADER_BATCH_SIZE", fmt.Sprint(size))
			dir := t.TempDir()
			t.Setenv("HOYO_SHADER_RESOURCE_PROFILE", "fast")
			if newTaskBatchSize() != size || taskBatchSize(dir) != 32 {
				t.Fatal("profile changed legacy partition")
			}
			if err := atomicJSON(filepath.Join(dir, "task.json"), Result{BatchSize: size}); err != nil {
				t.Fatal(err)
			}
			cold := filepath.Join(dir, "cold")
			os.Mkdir(cold, 0700)
			for _, n := range []string{"foz_cache.foz", "foz_cache_idx.foz"} {
				os.WriteFile(filepath.Join(cold, n), fozMagic, 0600)
			}
			calls := 0
			run := func(_ context.Context, dir, tool, phase string, args []string) error {
				if phase != "warm" {
					return fmt.Errorf("unexpected phase %s", phase)
				}
				count := size
				if calls == 1 {
					count = 1
				}
				if args[0] != fmt.Sprintf("batch-%04d.txt", calls*size) {
					return fmt.Errorf("wrong batch %v", args)
				}
				calls++
				return os.WriteFile(filepath.Join(dir, "warm-"+args[0]+".log"), []byte(fmt.Sprintf(`hits = %d, misses = 0
RESULT total=%d failed=0
`, count, count)), 0600)
			}
			if err := verifyBatchesUsing(context.Background(), dir, "unused", size+1, func(Progress) {}, run); err != nil {
				t.Fatal(err)
			}
			if calls != 2 {
				t.Fatal(calls)
			}
			if _, err := loadResumeRepairEvidence(context.Background(), dir, size+1); err != nil {
				t.Fatal(err)
			}
			t.Setenv("HOYO_SHADER_RESOURCE_PROFILE", "")
			if taskBatchSize(dir) != size || newTaskBatchSize() != 32 {
				t.Fatal("task partition was not persistent")
			}

		})
	}
}
