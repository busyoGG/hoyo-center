package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

func validateCacheOnly(cfg config) error {
	if !cfg.CacheOnly {
		return nil
	}
	branch, err := parseBranch(cfg.Branch)
	if err != nil {
		return err
	}
	if cfg.Action == "full" {
		if cfg.Matching != "all" {
			return fmt.Errorf("full cache requires all official categories")
		}
		return nil
	}
	if cfg.Action != "update" || branch != branchPreDownload {
		return fmt.Errorf("--cache-only requires full all, or update with --branch predownload")
	}
	return nil
}

func (s *sophonURL) validatePreDownloadTarget(expected string) error {
	branch, err := s.branchBackup.selectBranch(branchPreDownload)
	if err != nil {
		return err
	}
	if branch.Tag != expected {
		return fmt.Errorf("pre-download branch tag %q does not match requested target %q; branch may have advanced", branch.Tag, expected)
	}
	return nil
}

// cacheMissingChunks deliberately uses only the new manifest's source. Sequential
// downloading bounds memory and avoids simultaneous writes to the URL-keyed spool.
// It never opens game files and leaves verified cache entries for streamChunk.
func cacheMissingChunks(ctx context.Context, client *http.Client, assets []asset) (int, int64, error) {
	if b := readBundle(true); b != nil {
		defer b.file.Close()
		ctx = context.WithValue(ctx, bundleKey{}, b)
	}
	ctx, network := withNetworkProgress(ctx, assets)
	seen := make(map[string]chunk)
	type pendingChunk struct {
		url  string
		info chunksInfo
		ch   chunk
	}
	var pending []pendingChunk
	var total int64
	for _, a := range assets {
		if a.IsDir {
			continue
		}
		for _, ch := range a.Chunks {
			if ch.OldOffset != -1 {
				continue
			}
			if a.ChunksInfo.BaseURL == "" {
				return len(seen), total, fmt.Errorf("empty chunk base URL for %s", a.Name)
			}
			requestURL := strings.TrimRight(a.ChunksInfo.BaseURL, "/") + "/" + ch.Name
			if prev, ok := seen[requestURL]; ok {
				if prev.SizeDecompressed != ch.SizeDecompressed || !bytes.Equal(prev.HashDecompressed, ch.HashDecompressed) {
					return len(seen), total, fmt.Errorf("conflicting metadata for chunk %s", ch.Name)
				}
				continue
			}
			seen[requestURL] = ch
			pending = append(pending, pendingChunk{requestURL, a.ChunksInfo, ch})
		}
	}
	network.publish(true)
	for i, item := range pending {
		if r, size, ok := bundleFrom(ctx).open(chunkNeed{item.url, item.info, item.ch}); ok {
			_, err := inspectChunkReader(r, item.info, item.ch)
			r.Close()
			if err == nil {
				total += size
				network.position(item.url, size, size)
				continue
			}
			bundleFrom(ctx).invalidate(item.url)
		}
		path, err := spoolChunk(ctx, client, item.url)
		if err != nil {
			return i, total, err
		}
		size, err := verifyCachedChunk(path, item.info, item.ch)
		if err != nil {
			network.position(item.url, 0, -1)
			return i, total, err
		}
		total += size
		network.publish(false)
	}
	network.publish(true)
	return len(seen), total, nil
}

// cachedAssetsComplete inspects only local bytes; no chunk requests or writes are permitted.
func cachedAssetsComplete(assets []asset) (bool, int) {
	b := loadBundle()
	if b != nil {
		defer b.file.Close()
	}
	seen := make(map[string]chunk)
	for _, a := range assets {
		if a.IsDir {
			continue
		}
		for _, ch := range a.Chunks {
			if ch.OldOffset != -1 {
				continue
			}
			if a.ChunksInfo.BaseURL == "" {
				return false, len(seen)
			}
			url := strings.TrimRight(a.ChunksInfo.BaseURL, "/") + "/" + ch.Name
			if prev, exists := seen[url]; exists {
				if prev.SizeDecompressed != ch.SizeDecompressed || !bytes.Equal(prev.HashDecompressed, ch.HashDecompressed) {
					return false, len(seen)
				}
				continue
			}
			seen[url] = ch
			n := chunkNeed{url, a.ChunksInfo, ch}
			if r, _, ok := b.open(n); ok {
				_, err := inspectChunkReader(r, a.ChunksInfo, ch)
				r.Close()
				if err != nil {
					return false, len(seen)
				}
				continue
			}
			r, _, _, err := openLoose(n)
			if err != nil {
				return false, len(seen)
			}
			_, err = inspectChunkReader(r, a.ChunksInfo, ch)
			r.Close()
			if err != nil {
				return false, len(seen)
			}
		}
	}
	return true, len(seen)
}

// Verify the decoded bytes with bounded memory; read one extra byte to reject
// oversized payloads without expanding an untrusted compressed stream in full.
func verifyCachedChunk(path string, info chunksInfo, ch chunk) (size int64, err error) {
	defer func() {
		if err != nil {
			_ = os.Remove(path)
		}
	}()
	return inspectCachedChunk(path, info, ch)
}

// inspectCachedChunk never removes or creates cache entries (status queries are read-only).
func inspectCachedChunk(path string, info chunksInfo, ch chunk) (size int64, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if ch.SizeDecompressed < 0 || len(ch.HashDecompressed) != md5.Size {
		return 0, fmt.Errorf("invalid metadata for chunk %s", ch.Name)
	}
	if !stat.Mode().IsRegular() {
		return 0, fmt.Errorf("cache is not a regular file")
	}
	if _, err = inspectChunkReader(f, info, ch); err != nil {
		return 0, err
	}
	return stat.Size(), nil
}

func inspectChunkReader(raw io.Reader, info chunksInfo, ch chunk) (int64, error) {
	if ch.SizeDecompressed < 0 || len(ch.HashDecompressed) != md5.Size {
		return 0, fmt.Errorf("invalid chunk metadata")
	}
	var reader io.Reader = raw
	if info.UseCompression {
		dec, decodeErr := zstdStreamReader(raw)
		if decodeErr != nil {
			return 0, fmt.Errorf("decode chunk %s: %w", ch.Name, decodeErr)
		}
		defer dec.Close()
		reader = dec
	}
	h := md5.New()
	written, err := io.CopyBuffer(h, io.LimitReader(reader, ch.SizeDecompressed), make([]byte, 64*1024))
	if err != nil {
		return 0, fmt.Errorf("verify chunk %s: %w", ch.Name, err)
	}
	var extra [1]byte
	n, tailErr := io.ReadFull(reader, extra[:])
	if tailErr != nil && tailErr != io.EOF {
		return 0, fmt.Errorf("verify chunk %s: %w", ch.Name, tailErr)
	}
	if written != ch.SizeDecompressed || n != 0 {
		return 0, fmt.Errorf("chunk %s decompressed size mismatch: got %d (extra bytes: %d), expected %d", ch.Name, written, n, ch.SizeDecompressed)
	}
	if !bytes.Equal(h.Sum(nil), ch.HashDecompressed) {
		return 0, fmt.Errorf("chunk %s md5 mismatch", ch.Name)
	}
	return written, nil
}
