package shader

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// ResumeVerification only operates on unpublished runs with a complete cold pass.
func ResumeVerification(ctx context.Context, dir string, o Options, progress func(Progress)) (result Result, err error) {
	o, id, lines, files, err := normalize(o)
	if err != nil {
		return result, err
	}
	root, e := filepath.EvalSymlinks(o.CacheRoot)
	if e != nil {
		return result, e
	}
	root, e = filepath.Abs(root)
	if e != nil {
		return result, e
	}
	actual, e := filepath.EvalSymlinks(dir)
	if e != nil {
		return result, e
	}
	actual, e = filepath.Abs(actual)
	if e != nil {
		return result, e
	}
	if filepath.Dir(actual) != root {
		return result, fmt.Errorf("只能恢复当前预热目录内的独立任务")
	}
	dir = actual
	for _, name := range []string{"cold", "warm", "prefix", "dxbc"} {
		if st, e := os.Lstat(filepath.Join(dir, name)); e == nil && st.Mode()&os.ModeSymlink != 0 {
			return result, fmt.Errorf("任务子目录不可是外部链接：%s", name)
		}
	}

	lock, err := os.OpenFile(filepath.Join(o.CacheRoot, "task.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return result, err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return result, fmt.Errorf("已有着色器预热任务正在运行")
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	b, err := os.ReadFile(filepath.Join(dir, "task.json"))
	if err != nil {
		return result, err
	}
	if err = json.Unmarshal(b, &result); err != nil {
		return result, err
	}
	if Key(result.Identity) != Key(id) {
		return result, fmt.Errorf("恢复任务身份不匹配，请重新构建")
	}
	if _, e := os.Stat(filepath.Join(dir, "ready.json")); e == nil {
		return result, fmt.Errorf("已发布的库不可原地恢复")
	}
	if id.Backend == computeBackend {
		_, _, hash, e := computeArchive(dir)
		if e != nil {
			return result, e
		}
		if hash != id.ArchiveSHA256 {
			return result, fmt.Errorf("恢复任务计算根签名清单不匹配")
		}
	}
	if id.Backend == graphicsBackend {
		_, _, hash, e := graphicsArchive(dir)
		if e != nil {
			return result, e
		}
		if hash != id.ArchiveSHA256 {
			return result, fmt.Errorf("恢复任务图形 PSO 清单不匹配")
		}
	}
	if err = validateResumeInputs(dir, lines, files); err != nil {
		return result, err
	}
	coldBatchSize := taskBatchSize(dir)
	if result.RebatchSourceSize != 0 {
		coldBatchSize = result.RebatchSourceSize
	}
	for start := 0; start < len(lines); start += coldBatchSize {
		if err = checkLog(filepath.Join(dir, fmt.Sprintf("cold-batch-%04d.txt.log", start)), min(coldBatchSize, len(lines)-start), false); err != nil {
			return result, err
		}
	}
	for src, name := range taskToolFiles(o, id) {
		want, e := digest(src)
		if e != nil {
			return result, e
		}
		got, e := digest(filepath.Join(dir, name))
		if e != nil || got != want {
			return result, fmt.Errorf("恢复任务工具不匹配：%s", name)
		}
	}
	repairs, e := loadResumeRepairEvidence(ctx, dir, len(lines))
	if e != nil {
		return result, e
	}
	if _, e = archiveResumeReports(ctx, dir); e != nil {
		return result, e
	}
	extraRepairs, e := rebatchResume(ctx, dir, &result, lines)
	if e != nil {
		return result, e
	}
	for _, row := range extraRepairs {
		source := filepath.Join(dir, fmt.Sprintf("rebatch-%d-inputs", result.RebatchSourceSize), row.Batch)
		blob, readErr := readRepairFile(source, 1024*1024)
		if readErr != nil {
			return result, readErr
		}
		name := "rebatch-repair-" + row.Batch
		if e := os.WriteFile(filepath.Join(dir, name), blob, 0600); e != nil {
			return result, e
		}
		if e := execute(ctx, dir, o.Tool, "cold", []string{name, "--stock-zero"}); e != nil {
			return result, e
		}
		if e := checkLog(filepath.Join(dir, "cold-"+name+".log"), len(strings.Split(strings.TrimSpace(string(blob)), string([]byte{10}))), false); e != nil {
			return result, e
		}
	}
	result.State = "building"
	result.Message = ""
	result.Finished = time.Time{}
	if err = atomicJSON(filepath.Join(dir, "task.json"), result); err != nil {
		return result, err
	}
	defer func() {
		writeErr := finishResumedTask(dir, &result, err)
		if err == nil {
			err = writeErr
		}
	}()
	if progress == nil {
		progress = func(Progress) {}
	}
	if err = verifyBatchesWithRepairs(ctx, dir, o.Tool, len(lines), progress, execute, repairs); err != nil {
		return result, err
	}
	_, current, _, _, err := normalize(o)
	if err != nil {
		return result, err
	}
	driver, err := DriverIdentity(ctx)
	if err != nil {
		return result, err
	}
	if Key(current) != Key(id) || driver != id.Driver {
		return result, fmt.Errorf("环境发生变化，需重新构建")
	}
	if err = ctx.Err(); err != nil {
		return result, err
	}
	result.Key = Key(id)
	result.Finished = time.Now()
	result.LibraryFiles, err = LibraryHashes(dir)
	if err != nil {
		return result, err
	}
	result.State = "ready"
	result.Message = ""
	if err = atomicJSON(filepath.Join(dir, "ready.json"), result); err != nil {
		return result, err
	}
	return result, nil
}

// Cold logs are not enough: verify the exact bytes the resumed probe will consume.
func validateResumeInputs(dir string, lines []string, files map[string]string) error {
	for start := 0; start < len(lines); start += taskBatchSize(dir) {
		p := filepath.Join(dir, fmt.Sprintf("batch-%04d.txt", start))
		b, e := readRepairFile(p, 1024*1024)
		if e != nil {
			return e
		}
		want := strings.Join(lines[start:min(start+taskBatchSize(dir), len(lines))], "\n") + "\n"
		if string(b) != want {
			return fmt.Errorf("恢复任务批次清单不匹配：%s", p)
		}
	}
	for hash := range files {
		p := filepath.Join(dir, "dxbc", hash+".dxbc")
		blob, e := readRepairFile(p, 64*1024*1024)
		got := fmt.Sprintf("%x", sha256.Sum256(blob))
		if e != nil || got != hash {
			return fmt.Errorf("恢复任务字节码不匹配：%s", p)
		}
	}
	return nil
}

// Called only after resume safety and tool checks succeed. Never publishes a library.
func finishResumedTask(dir string, result *Result, taskErr error) error {
	result.Finished = time.Now()
	if taskErr != nil {
		result.State = "failed"
		result.Message = taskErr.Error()
		if errors.Is(taskErr, context.Canceled) {
			result.State = "canceled"
		}
	}
	return atomicJSON(filepath.Join(dir, "task.json"), result)
}
