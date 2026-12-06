package shader

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type ArchiveCheck struct {
	Lines  int
	Files  int
	SHA256 string
	Stages map[string]int
}

// CheckArchive does not write inventory files, detect a driver or start a task.
func CheckArchive(root string) (ArchiveCheck, error) {
	var result ArchiveCheck
	if _, e := os.Stat(filepath.Join(root, "graphics.json")); e == nil {
		lines, files, hash, e := graphicsArchive(root)
		if e != nil {
			return result, e
		}
		return ArchiveCheck{Lines: len(lines), Files: len(files), SHA256: hash, Stages: graphicsStages(lines)}, nil
	}
	if _, e := os.Stat(filepath.Join(root, "roots.json")); e == nil {
		lines, files, hash, e := computeArchive(root)
		if e != nil {
			return result, e
		}
		result = ArchiveCheck{Lines: len(lines), Files: len(files), SHA256: hash, Stages: map[string]int{"cs": len(files)}}
		return result, nil
	}
	lines, files, hash, err := archive(root)
	if err != nil {
		return result, err
	}
	result, err = checkArchiveStages(context.Background(), lines, files)
	if err != nil {
		return result, err
	}
	result.SHA256 = hash
	return result, nil
}
func checkArchiveStages(ctx context.Context, lines []string, files map[string]string) (ArchiveCheck, error) {
	var result ArchiveCheck
	stages := map[string]string{}
	result.Stages = map[string]int{}
	for h, p := range files {
		if e := ctx.Err(); e != nil {
			return result, e
		}
		st, e := os.Lstat(p)
		if e != nil {
			return result, e
		}
		if !st.Mode().IsRegular() {
			return result, fmt.Errorf("归档文件必须是普通文件：%s", p)
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return result, e
		}
		stage, e := BytecodeStage(b)
		if e != nil {
			return result, fmt.Errorf("%s: %w", p, e)
		}
		stages[h] = stage
		result.Stages[stage]++
	}
	for _, line := range lines {
		for _, part := range strings.Fields(line) {
			stage, h, _ := strings.Cut(part, "=")
			if stages[h] != stage {
				return result, fmt.Errorf("阶段声明与字节码不符：%s", part)
			}
		}
	}
	result.Lines = len(lines)
	result.Files = len(files)
	return result, nil
}
