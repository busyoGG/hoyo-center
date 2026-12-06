package shader

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Preserve the original cold partition and first-round evidence. A repaired
// library must be rechecked in full; the new verification partition is 4096.
func rebatchResume(ctx context.Context, dir string, result *Result, lines []string) ([]VerificationBatchEvidence, error) {
	sourceSize := result.RebatchSourceSize
	switching := sourceSize == 0 && os.Getenv("HOYO_SHADER_BATCH_SIZE") == "4096" && result.BatchSize != 4096
	if !switching && sourceSize == 0 {
		return nil, nil
	}
	if switching {
		sourceSize = taskBatchSize(dir)
	}
	folder := filepath.Join(dir, "verification-evidence-1")
	paths, err := filepath.Glob(filepath.Join(folder, "*.log.json"))
	if err != nil {
		return nil, err
	}
	var repairs []VerificationBatchEvidence
	seen := map[string]bool{}
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		blob, err := readRepairFile(path, 1024*1024)
		if err != nil {
			return nil, err
		}
		var row VerificationBatchEvidence
		if err := json.Unmarshal(blob, &row); err != nil {
			return nil, err
		}
		start := -1
		for n := 0; n < len(lines); n += sourceSize {
			if row.Batch == fmt.Sprintf("batch-%04d.txt", n) {
				start = n
				break
			}
		}
		if start < 0 || seen[row.Batch] || !row.Complete || row.Round != 1 || filepath.Dir(row.Log) != folder {
			return nil, fmt.Errorf("invalid prior rebatch evidence")
		}
		seen[row.Batch] = true
		log, err := readRepairFile(row.Log, 16*1024*1024)
		if err != nil {
			return nil, err
		}
		if int64(len(log)) != row.LogBytes || fmt.Sprintf("%x", sha256.Sum256(log)) != row.LogSHA256 {
			return nil, fmt.Errorf("rebatch log fingerprint mismatch")
		}
		// Retain observed misses; checkLog(false) validates completion, not hits.
		if err := checkLog(row.Log, min(sourceSize, len(lines)-start), false); err != nil {
			return nil, err
		}
		var h, m uint64
		for _, stats := range statsRE.FindAllSubmatch(log, -1) {
			var a, b uint64
			if _, err := fmt.Sscan(string(stats[1]), &a); err != nil {
				return nil, err
			}
			if _, err := fmt.Sscan(string(stats[2]), &b); err != nil {
				return nil, err
			}
			h += a
			m += b
		}
		if h != row.Hits || m != row.Misses || len(row.Snapshots) != len(row.SnapshotFiles) {
			return nil, fmt.Errorf("rebatch counters differ")
		}
		for i, item := range row.SnapshotFiles {
			if row.Snapshots[i] != item.Path {
				return nil, fmt.Errorf("rebatch snapshot list differs")
			}
		}
		if err := validateSnapshotEvidence(dir, row.SnapshotFiles); err != nil {
			return nil, err
		}
		if row.Misses > 0 {
			repairs = append(repairs, row)
		}
	}
	if !switching {
		return repairs, nil
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no prior verification evidence")
	}
	for r := 1; r <= 3; r++ {
		if _, err := os.Stat(filepath.Join(dir, fmt.Sprintf("verification-round-%d.json", r))); !os.IsNotExist(err) {
			return nil, fmt.Errorf("completed rounds require separate rebatch migration")
		}
	}
	backup := filepath.Join(dir, fmt.Sprintf("rebatch-%d-inputs", sourceSize))
	if err := os.Mkdir(backup, 0700); err != nil {
		return nil, err
	}
	for start := 0; start < len(lines); start += sourceSize {
		name := fmt.Sprintf("batch-%04d.txt", start)
		if err := os.Rename(filepath.Join(dir, name), filepath.Join(backup, name)); err != nil {
			return nil, err
		}
	}
	traces, _ := filepath.Glob(filepath.Join(dir, "open-batch-*.log"))
	for _, p := range traces {
		if err := os.Rename(p, filepath.Join(backup, filepath.Base(p))); err != nil {
			return nil, err
		}
	}
	for start := 0; start < len(lines); start += 4096 {
		name := fmt.Sprintf("batch-%04d.txt", start)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.Join(lines[start:min(start+4096, len(lines))], string([]byte{10}))+string([]byte{10})), 0600); err != nil {
			return nil, err
		}
	}
	result.RebatchSourceSize = sourceSize
	result.BatchSize = 4096
	if err := atomicJSON(filepath.Join(dir, "task.json"), result); err != nil {
		return nil, err
	}
	return repairs, nil
}
