package shader

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// VerificationBatchEvidence retains observed counters, including auxiliary
// statistics. It is diagnostic only, never a ready marker or a success claim.
type VerificationBatchEvidence struct {
	Batch         string
	Round         int
	Complete      bool
	Hits          uint64
	Misses        uint64
	Snapshots     []string
	SnapshotFiles []SnapshotEvidence
	Log           string
	LogBytes      int64
	LogSHA256     string
}

func retainVerificationLog(dir, phase, name string, round, expected int) (VerificationBatchEvidence, error) {
	result := VerificationBatchEvidence{Batch: name, Round: round}
	if round < 1 || round > 3 || (phase != "warm" && phase != "cold") || filepath.Base(name) != name || name == "." || name == ".." {
		return result, fmt.Errorf("无效的验证证据路径")
	}
	source := filepath.Join(dir, phase+"-"+name+".log")
	st, err := os.Lstat(source)
	if err != nil {
		return result, err
	}
	if !st.Mode().IsRegular() || st.Size() > 16*1024*1024 {
		return result, fmt.Errorf("验证日志必须是有限大小的普通文件")
	}
	blob, err := readRepairFile(source, 16*1024*1024)
	if err != nil {
		return result, err
	}
	folder := filepath.Join(dir, fmt.Sprintf("verification-evidence-%d", round))
	if err = os.Mkdir(folder, 0700); err != nil && !os.IsExist(err) {
		return result, err
	}
	st, err = os.Lstat(folder)
	if err != nil {
		return result, err
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return result, fmt.Errorf("验证证据目录不可是链接")
	}
	file, err := os.CreateTemp(folder, phase+"-"+name+"-*.log")
	if err != nil {
		return result, fmt.Errorf("无法创建独立验证证据: %w", err)
	}
	_, writeErr := file.Write(blob)
	closeErr := file.Close()
	if writeErr != nil {
		return result, writeErr
	}
	if closeErr != nil {
		return result, closeErr
	}
	result.Log = file.Name()
	result.LogBytes = int64(len(blob))
	result.LogSHA256 = fmt.Sprintf("%x", sha256.Sum256(blob))
	results := resultRE.FindAllSubmatch(blob, -1)
	result.Complete = len(results) == 1 && string(results[0][1]) == strconv.Itoa(expected) && string(results[0][2]) == "0"
	for _, m := range statsRE.FindAllSubmatch(blob, -1) {
		h, err := strconv.ParseUint(string(m[1]), 10, 64)
		if err != nil {
			return result, err
		}
		n, err := strconv.ParseUint(string(m[2]), 10, 64)
		if err != nil {
			return result, err
		}
		if h > ^uint64(0)-result.Hits || n > ^uint64(0)-result.Misses {
			return result, fmt.Errorf("缓存累计计数溢出")
		}
		result.Hits += h
		result.Misses += n
	}
	return result, nil
}
