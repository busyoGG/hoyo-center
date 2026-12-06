package shader

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Recompile missed batches, then verify the entire library in fresh processes.
func verifyBatches(ctx context.Context, dir, tool string, total int, progress func(Progress)) error {
	return verifyBatchesUsing(ctx, dir, tool, total, progress, execute)
}

func verifyBatchesUsing(ctx context.Context, dir, tool string, total int, progress func(Progress), run func(context.Context, string, string, string, []string) error) error {
	return verifyBatchesWithRepairs(ctx, dir, tool, total, progress, run, nil)
}

func verifyBatchesWithRepairs(ctx context.Context, dir, tool string, total int, progress func(Progress), run func(context.Context, string, string, string, []string) error, repairs []VerificationBatchEvidence) error {
	batchSize, prefix := verificationPartition(dir)
	if prefix != "batch-" {
		var lines []string
		for start := 0; start < total; start += taskBatchSize(dir) {
			input, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("batch-%04d.txt", start)))
			if err != nil {
				return err
			}
			lines = append(lines, strings.Split(strings.TrimSuffix(string(input), "\n"), "\n")...)
		}
		if len(lines) != total {
			return fmt.Errorf("复验输入总数不匹配")
		}
		for start := 0; start < total; start += batchSize {
			input := strings.Join(lines[start:min(start+batchSize, total)], "\n") + "\n"
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s%04d.txt", prefix, start)), []byte(input), 0600); err != nil {
				return err
			}
		}
	}
	firstPass := 0
	var previous Result
	if blob, err := os.ReadFile(filepath.Join(dir, "task.json")); err == nil {
		if json.Unmarshal(blob, &previous) == nil && previous.RebatchSourceSize != 0 {
			firstPass = 1
		}
	}
	for pass := firstPass; pass < 3; pass++ {
		progress(Progress{"准备只读验证", total, total})
		before, e := prepareReadOnly(dir)
		if e != nil {
			return e
		}
		if e = seedBuiltinCache(ctx, dir); e != nil {
			return e
		}
		if len(repairs) > 0 {
			if e = applyRepairSnapshots(ctx, dir, repairs); e != nil {
				return e
			}
			hashes, hashErr := LibraryHashes(dir)
			if hashErr != nil {
				return hashErr
			}
			before = map[string]string{}
			for rel, hash := range hashes {
				before[filepath.Join(dir, "warm", rel)] = hash
			}
		}
		var missed []string
		var evidence []VerificationBatchEvidence
		for start := 0; start < total; start += batchSize {
			name := fmt.Sprintf("%s%04d.txt", prefix, start)
			progress(Progress{fmt.Sprintf("验证缓存命中（第%d轮 · %d批需补编译）", pass+1, len(missed)), start, total})
			if e = run(ctx, dir, tool, "warm", []string{name, "--stock-zero"}); e != nil {
				return e
			}
			path := filepath.Join(dir, "warm-"+name+".log")
			observed, retainErr := retainVerificationLog(dir, "warm", name, pass+1, min(batchSize, total-start))
			if retainErr != nil {
				return retainErr
			}
			observed.Snapshots, e = retainVerificationSnapshots(ctx, dir, name, pass+1)
			if e != nil {
				return fmt.Errorf("无法留存验证新增缓存: %w", e)
			}
			observed.SnapshotFiles, e = snapshotEvidence(dir, observed.Snapshots)
			if e != nil {
				return e
			}
			if e = atomicJSON(observed.Log+".json", observed); e != nil {
				return e
			}
			evidence = append(evidence, observed)
			if e = checkLog(path, min(batchSize, total-start), false); e != nil {
				return e
			}
			if e = checkLog(path, min(batchSize, total-start), true); e != nil {
				missed = append(missed, name)
			}
		}
		report := struct {
			Round       int    `json:"round"`
			BatchSize   int    `json:"batch_size,omitempty"`
			InputPrefix string `json:"input_prefix,omitempty"`
			Total       int    `json:"total"`
			Evidence    []VerificationBatchEvidence
			Missed      []string `json:"missed_batches"`
		}{Round: pass + 1, BatchSize: batchSize, InputPrefix: prefix, Total: total, Evidence: evidence, Missed: append([]string{}, missed...)}
		if e = atomicJSON(filepath.Join(dir, fmt.Sprintf("verification-round-%d.json", pass+1)), report); e != nil {
			return e
		}
		for p, want := range before {
			got, e := digest(p)
			if e != nil || got != want {
				return fmt.Errorf("只读预热库发生变化：%s", p)
			}
		}
		if len(missed) == 0 {
			return nil
		}
		if pass == 2 {
			return fmt.Errorf("缓存三轮复验仍有%d批未命中；未发布可用缓存", len(missed))
		}
		repairs = append(repairs, evidence...)
		for i, name := range missed {
			progress(Progress{"定向补编译", i, len(missed)})
			if e = run(ctx, dir, tool, "cold", []string{name, "--stock-zero"}); e != nil {
				return e
			}
			start, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(name, prefix), ".txt"))
			if _, e = retainVerificationLog(dir, "cold", name, pass+1, min(batchSize, total-start)); e != nil {
				return e
			}
			if e = checkLog(filepath.Join(dir, "cold-"+name+".log"), min(batchSize, total-start), false); e != nil {
				return e
			}
		}
	}
	return fmt.Errorf("缓存验证未完成")
}
