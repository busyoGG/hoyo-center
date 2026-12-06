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

type resumeReport struct {
	Path  string
	Round int
}

func resumeReportSources(ctx context.Context, dir string) ([]resumeReport, error) {
	var sources []resumeReport
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		if !strings.HasPrefix(entry.Name(), "verification-history-") {
			continue
		}
		folder := filepath.Join(dir, entry.Name())
		st, e := os.Lstat(folder)
		if e != nil {
			return nil, e
		}
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("unsafe recovery history")
		}
		blob, e := readRepairFile(filepath.Join(folder, "manifest.json"), 1024*1024)
		if e != nil {
			return nil, e
		}
		var rows []struct {
			Name   string
			Bytes  int64
			SHA256 string
		}
		if e = json.Unmarshal(blob, &rows); e != nil {
			return nil, e
		}
		if len(rows) < 1 || len(rows) > 3 {
			return nil, fmt.Errorf("invalid history manifest")
		}
		seen := map[string]bool{}
		for _, row := range rows {
			round := 0
			for r := 1; r <= 3; r++ {
				if row.Name == fmt.Sprintf("verification-round-%d.json", r) {
					round = r
				}
			}
			if round == 0 || seen[row.Name] {
				return nil, fmt.Errorf("invalid history report name")
			}
			seen[row.Name] = true
			p := filepath.Join(folder, row.Name)
			b, e := readRepairFile(p, 32*1024*1024)
			if e != nil {
				return nil, e
			}
			if int64(len(b)) != row.Bytes || fmt.Sprintf("%x", sha256.Sum256(b)) != row.SHA256 {
				return nil, fmt.Errorf("history report changed")
			}
			sources = append(sources, resumeReport{p, round})
		}
		if len(sources) > 192 {
			return nil, fmt.Errorf("too many recovery histories")
		}
	}
	for round := 1; round <= 3; round++ {
		p := filepath.Join(dir, fmt.Sprintf("verification-round-%d.json", round))
		if _, e := os.Lstat(p); os.IsNotExist(e) {
			continue
		} else if e != nil {
			return nil, e
		}
		sources = append(sources, resumeReport{p, round})
	}
	return sources, nil
}
