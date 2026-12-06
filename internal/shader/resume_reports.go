package shader

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Preserve round reports before resumed verification reuses their names.
// Old files stay in place; snapshots/logs already have unique names.
func archiveResumeReports(ctx context.Context, dir string) (string, error) {
	type receipt struct {
		Name   string
		Bytes  int64
		SHA256 string
	}
	var receipts []receipt
	folder := ""
	for round := 1; round <= 3; round++ {
		if err := ctx.Err(); err != nil {
			return folder, err
		}
		name := fmt.Sprintf("verification-round-%d.json", round)
		source := filepath.Join(dir, name)
		if _, err := os.Lstat(source); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return folder, err
		}
		blob, err := readRepairFile(source, 32*1024*1024)
		if err != nil {
			return folder, err
		}
		if folder == "" {
			folder, err = os.MkdirTemp(dir, ".verification-history-pending-")
			if err != nil {
				return folder, err
			}
		}
		target := filepath.Join(folder, name)
		f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return folder, err
		}
		_, we := f.Write(blob)
		ce := f.Close()
		if we != nil {
			return folder, we
		}
		if ce != nil {
			return folder, ce
		}
		receipts = append(receipts, receipt{name, int64(len(blob)), fmt.Sprintf("%x", sha256.Sum256(blob))})
	}
	if folder != "" {
		if err := atomicJSON(filepath.Join(folder, "manifest.json"), receipts); err != nil {
			return folder, err
		}
		if err := ctx.Err(); err != nil {
			return folder, err
		}
		published := filepath.Join(dir, "verification-history-"+strings.TrimPrefix(filepath.Base(folder), ".verification-history-pending-"))
		if _, err := os.Lstat(published); !os.IsNotExist(err) {
			return folder, fmt.Errorf("history destination already exists or cannot be checked")
		}
		if err := os.Rename(folder, published); err != nil {
			return folder, err
		}
		folder = published
	}
	return folder, nil
}
