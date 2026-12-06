package shader

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// Import only complete, unpublished task-local round reports.
func loadResumeRepairEvidence(ctx context.Context, dir string, total int) ([]VerificationBatchEvidence, error) {
	legacyBatchSize := taskBatchSize(dir)
	var result []VerificationBatchEvidence
	seenFiles := map[string]bool{}
	var retained int64
	sources, err := resumeReportSources(ctx, dir)
	if err != nil {
		return nil, err
	}
	seenReports := map[string]bool{}
	seenRows := map[string]string{}
	for _, source := range sources {
		round, path := source.Round, source.Path
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		blob, err := readRepairFile(path, 32*1024*1024)
		if err != nil {
			return nil, err
		}
		reportHash := fmt.Sprintf("%x", sha256.Sum256(blob))
		if seenReports[reportHash] {
			continue
		}
		seenReports[reportHash] = true
		var report struct {
			Round       int
			BatchSize   int    `json:"batch_size"`
			InputPrefix string `json:"input_prefix"`
			Total       int
			Evidence    []VerificationBatchEvidence
		}
		if err = json.Unmarshal(blob, &report); err != nil {
			return nil, err
		}
		batchSize, prefix := legacyBatchSize, "batch-"
		if report.BatchSize > 0 {
			batchSize = report.BatchSize
		}
		if report.InputPrefix != "" {
			prefix = report.InputPrefix
		}
		if prefix != "batch-" && prefix != "verify-batch-" {
			return nil, fmt.Errorf("invalid recovered partition")
		}
		if report.Round != round || report.Total != total || len(report.Evidence) != (total+batchSize-1)/batchSize {
			return nil, fmt.Errorf("incomplete recovered round")
		}
		seen := map[string]bool{}
		for _, row := range report.Evidence {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			expected := 0
			for start := 0; start < total; start += batchSize {
				if row.Batch == fmt.Sprintf("%s%04d.txt", prefix, start) {
					expected = min(batchSize, total-start)
					break
				}
			}
			if expected == 0 || seen[row.Batch] || row.Round != round || !row.Complete {
				return nil, fmt.Errorf("invalid recovered batch")
			}
			seen[row.Batch] = true
			encoded, e := json.Marshal(row)
			if e != nil {
				return nil, e
			}
			rowHash := fmt.Sprintf("%x", sha256.Sum256(encoded))
			if old, ok := seenRows[row.Log]; ok {
				if old != rowHash {
					return nil, fmt.Errorf("conflicting recovered batch")
				}
				continue
			}
			seenRows[row.Log] = rowHash
			parent := filepath.Join(dir, fmt.Sprintf("verification-evidence-%d", round))
			st, err := os.Lstat(parent)
			if err != nil {
				return nil, err
			}
			if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
				return nil, fmt.Errorf("unsafe recovered directory")
			}
			if filepath.Dir(row.Log) != parent {
				return nil, fmt.Errorf("external recovered log")
			}
			if err = checkLog(row.Log, expected, false); err != nil {
				return nil, err
			}
			log, err := readRepairFile(row.Log, 16*1024*1024)
			if err != nil {
				return nil, err
			}
			if row.LogSHA256 != "" && (row.LogBytes != int64(len(log)) || row.LogSHA256 != fmt.Sprintf("%x", sha256.Sum256(log))) {
				return nil, fmt.Errorf("recovered log changed")
			}
			var hits, misses uint64
			for _, m := range statsRE.FindAllSubmatch(log, -1) {
				h, he := strconv.ParseUint(string(m[1]), 10, 64)
				n, ne := strconv.ParseUint(string(m[2]), 10, 64)
				if he != nil || ne != nil || h > ^uint64(0)-hits || n > ^uint64(0)-misses {
					return nil, fmt.Errorf("invalid recovered counters")
				}
				hits += h
				misses += n
			}
			if row.Hits != hits || row.Misses != misses {
				return nil, fmt.Errorf("recovered counters mismatch")
			}
			if len(row.Snapshots) != len(row.SnapshotFiles) {
				return nil, fmt.Errorf("snapshot manifest missing")
			}
			for i, item := range row.SnapshotFiles {
				if filepath.Dir(item.Path) != parent || row.Snapshots[i] != item.Path || seenFiles[item.Path] {
					return nil, fmt.Errorf("invalid recovered snapshot")
				}
				seenFiles[item.Path] = true
				if item.Bytes < 20 || item.Bytes > 64*1024*1024-retained {
					return nil, fmt.Errorf("recovery snapshot limit")
				}
				retained += item.Bytes
			}
			if err = validateSnapshotEvidence(dir, row.SnapshotFiles); err != nil {
				return nil, err
			}
			result = append(result, row)
		}
	}
	return result, nil
}
