package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type installCacheKey struct{}
type installSourceCache struct {
	bundles []*cacheBundle
	roots   []string
}

// Cache is an optional read-only source, never authority for installation:
// the immutable confirmed install plan supplies every expected URL/hash/size.
func withInstallSourceCache(ctx context.Context) (context.Context, func()) {
	root := os.Getenv("HOYODOWN_INSTALL_CACHE_ROOT")
	if root == "" {
		return ctx, func() {}
	}
	cache := &installSourceCache{roots: []string{root, filepath.Dir(root), os.Getenv("HOYODOWN_LEGACY_SPOOL_DIR")}}
	for _, r := range cache.roots {
		if r != "" {
			if b := readBundleAt(r, true); b != nil {
				cache.bundles = append(cache.bundles, b)
			}
		}
	}
	return context.WithValue(ctx, installCacheKey{}, cache), func() {
		for _, b := range cache.bundles {
			b.file.Close()
		}
	}
}
func (cache *installSourceCache) open(ch installChunk) (io.ReadCloser, bool) {
	if cache == nil {
		return nil, false
	}
	h, err := hex.DecodeString(ch.MD5)
	if err != nil {
		return nil, false
	}
	// The index lookup is by exact URL, expected encoding, size and hash.
	n := chunkNeed{ch.URL, chunksInfo{UseCompression: ch.Encoding == "zstd"}, chunk{SizeDecompressed: ch.Size, HashDecompressed: h}}
	for _, b := range cache.bundles {
		if r, size, ok := b.open(n); ok {
			if size == ch.CompressedSize {
				return r, true
			}
			r.Close()
		}
	}
	for _, root := range cache.roots {
		if root == "" {
			continue
		}
		// Reuse the same URL-keyed names as legacy and predownload caches.
		name := filepath.Join(root, urlSpoolBase(ch.URL))
		f, err := os.OpenFile(name, os.O_RDONLY|installNoFollow, 0)
		if err != nil {
			continue
		}
		st, e := f.Stat()
		if e == nil && st.Mode().IsRegular() && st.Size() == ch.CompressedSize {
			return f, true
		}
		f.Close()
	}
	return nil, false
}
func urlSpoolBase(u string) string { return filepath.Base(spoolName(u)) }

// Stream checked cache bytes straight into the target-local scratch file. A bad
// cached range is never copied into the published installation or removed here.
func installCopyCachedChunk(ctx context.Context, ch installChunk, out *os.File) (bool, error) {
	cache, _ := ctx.Value(installCacheKey{}).(*installSourceCache)
	r, ok := cache.open(ch)
	if !ok {
		return false, nil
	}
	defer r.Close()
	h, err := hex.DecodeString(ch.MD5)
	if err != nil {
		return false, err
	}
	info := chunksInfo{UseCompression: ch.Encoding == "zstd"}
	c := chunk{SizeDecompressed: ch.Size, HashDecompressed: h}
	// The raw cache is decoded once, verified as it is written, and compared again
	// at file level by installFetch before any publication.
	var reader io.Reader = r
	var dec io.ReadCloser
	if info.UseCompression {
		dec, err = zstdStreamReader(r)
		if err != nil {
			return false, nil
		}
		defer dec.Close()
		reader = dec
	}
	start, err := out.Seek(0, io.SeekCurrent)
	if err != nil {
		return false, err
	}
	hash := md5.New()
	var count int64
	count, err = io.Copy(io.MultiWriter(out, hash), io.LimitReader(reader, c.SizeDecompressed+1))
	if err == nil && (count != c.SizeDecompressed || !bytes.Equal(hash.Sum(nil), c.HashDecompressed)) {
		err = fmt.Errorf("cached chunk integrity mismatch")
	}
	if err != nil {
		if e := out.Truncate(start); e != nil {
			return false, e
		}
		if _, e := out.Seek(start, io.SeekStart); e != nil {
			return false, e
		}
		return false, nil
	}
	return true, nil
}
