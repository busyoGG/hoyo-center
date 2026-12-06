package shader

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Batch size belongs to the task; changing the resource profile never changes
// an existing task's evidence partition. Legacy tasks use 32 items.
func newTaskBatchSize() int {
	if os.Getenv("HOYO_SHADER_RESOURCE_PROFILE") == "fast" {
		if os.Getenv("HOYO_SHADER_BATCH_SIZE") == "4096" {
			return 4096
		}
		if os.Getenv("HOYO_SHADER_BATCH_SIZE") == "2048" {
			return 2048
		}
		if os.Getenv("HOYO_SHADER_BATCH_SIZE") == "1024" {
			return 1024
		}
		return 256
	}
	return 32
}

func taskBatchSize(dir string) int {
	b, err := os.ReadFile(filepath.Join(dir, "task.json"))
	if err != nil {
		return 32
	}
	var r struct {
		BatchSize int `json:"batch_size"`
	}
	if json.Unmarshal(b, &r) != nil || (r.BatchSize != 256 && r.BatchSize != 1024 && r.BatchSize != 2048 && r.BatchSize != 4096) {
		return 32
	}
	return r.BatchSize
}

// New fast-profile tasks verify the whole archive in one fresh process.
// Legacy task partitions and recovery evidence remain unchanged.
func verificationPartition(dir string) (int, string) {
	blob, err := os.ReadFile(filepath.Join(dir, "task.json"))
	var r Result
	if err == nil && json.Unmarshal(blob, &r) == nil && r.VerificationBatchSize > 0 {
		return r.VerificationBatchSize, "verify-batch-"
	}
	return taskBatchSize(dir), "batch-"
}
