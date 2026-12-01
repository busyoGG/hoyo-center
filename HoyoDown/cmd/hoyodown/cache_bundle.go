package main

// Indexed, uncompressed cache packs keep upstream compression intact. Publication
// is transactional: old loose entries remain until both payload and index are durable.
import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
)

type bundleEntry struct {
	Offset      int64  `json:"offset"`
	Size        int64  `json:"size"`
	DecodedSize int64  `json:"decoded_size"`
	MD5         string `json:"md5"`
	Compressed  bool   `json:"compressed"`
}
type bundleIndex struct {
	Schema      int                    `json:"schema"`
	Game        string                 `json:"game"`
	GameName    string                 `json:"game_name"`
	Region      string                 `json:"region"`
	From        string                 `json:"from"`
	Version     string                 `json:"version"`
	File        string                 `json:"file"`
	Fingerprint string                 `json:"fingerprint"`
	ManifestKey string                 `json:"manifest_key"`
	Complete    bool                   `json:"complete"`
	Size        int64                  `json:"size"`
	MtimeNS     int64                  `json:"mtime_ns"`
	CtimeNS     int64                  `json:"ctime_ns"`
	Inode       uint64                 `json:"inode"`
	Entries     map[string]bundleEntry `json:"entries"`
}

func hasBundleIndex() bool {
	_, e := os.Stat(filepath.Join(chunkSpoolDir(), "index.json"))
	return e == nil
}
func changedBundleExists() bool {
	b := readBundle(true)
	if b == nil {
		return false
	}
	defer b.file.Close()
	stat, _ := b.file.Stat()
	return stat != nil && (stat.Size() != b.index.Size || stat.ModTime().UnixNano() != b.index.MtimeNS || stat.Sys().(*syscall.Stat_t).Ctim.Sec*1e9+stat.Sys().(*syscall.Stat_t).Ctim.Nsec != b.index.CtimeNS || stat.Sys().(*syscall.Stat_t).Ino != b.index.Inode)
}

type bundleWriter struct {
	io.Writer
	err error
}

func (w *bundleWriter) Write(p []byte) (int, error) {
	n, e := w.Writer.Write(p)
	if e == nil && n != len(p) {
		e = io.ErrShortWrite
	}
	if e != nil {
		w.err = e
	}
	return n, e
}

type manifestKey struct{}

func withBundleManifest(ctx context.Context, cfg config, prevURL, newURL string) context.Context {
	key := sha256.Sum256([]byte(strings.Join([]string{cfg.GameID, cfg.Region, cfg.Matching, cfg.UpdateFrom, cfg.UpdateTo, prevURL, newURL}, "\x00")))
	return context.WithValue(ctx, manifestKey{}, hex.EncodeToString(key[:]))
}
func fastBundleStatus(ctx context.Context) (bool, int) {
	key, _ := ctx.Value(manifestKey{}).(string)
	if key == "" {
		return false, 0
	}
	b := loadBundle()
	if b == nil {
		return false, 0
	}
	defer b.file.Close()
	return b.index.Complete && b.index.ManifestKey == key, len(b.index.Entries)
}
func certifyBundleManifest(ctx context.Context, assets []asset) error {
	key, _ := ctx.Value(manifestKey{}).(string)
	if key == "" {
		return nil
	}
	b := loadBundle()
	if b == nil {
		return nil
	}
	defer b.file.Close()
	needs, fingerprint, err := cacheNeeds(assets)
	if err != nil {
		return err
	}
	if !bundleContainsAll(b, needs, fingerprint) || b.index.ManifestKey == key {
		return nil
	}
	b.index.ManifestKey = key
	data, err := json.Marshal(b.index)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(chunkSpoolDir(), ".index-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	ce := tmp.Close()
	if err == nil {
		err = ce
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(chunkSpoolDir(), "index.json"))
}

type bundleKey struct{}
type cacheBundle struct {
	mu    sync.RWMutex
	index bundleIndex
	file  *os.File
}
type chunkNeed struct {
	URL   string
	Info  chunksInfo
	Chunk chunk
}

func cacheNeeds(assets []asset) ([]chunkNeed, string, error) {
	unique := map[string]chunkNeed{}
	for _, a := range assets {
		if a.IsDir {
			continue
		}
		for _, ch := range a.Chunks {
			if ch.OldOffset != -1 {
				continue
			}
			if a.ChunksInfo.BaseURL == "" {
				return nil, "", fmt.Errorf("missing chunk source")
			}
			u := strings.TrimRight(a.ChunksInfo.BaseURL, "/") + "/" + ch.Name
			n := chunkNeed{u, a.ChunksInfo, ch}
			if prev, ok := unique[u]; ok && (prev.Chunk.SizeDecompressed != ch.SizeDecompressed || hex.EncodeToString(prev.Chunk.HashDecompressed) != hex.EncodeToString(ch.HashDecompressed) || prev.Info.UseCompression != a.ChunksInfo.UseCompression) {
				return nil, "", fmt.Errorf("conflicting chunk metadata")
			}
			unique[u] = n
		}
	}
	keys := make([]string, 0, len(unique))
	for k := range unique {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	needs := make([]chunkNeed, 0, len(keys))
	for _, k := range keys {
		n := unique[k]
		needs = append(needs, n)
		fmt.Fprintf(h, "%s\x00%d\x00%x\x00%t\n", k, n.Chunk.SizeDecompressed, n.Chunk.HashDecompressed, n.Info.UseCompression)
	}
	return needs, hex.EncodeToString(h.Sum(nil)), nil
}
func entryMatches(e bundleEntry, n chunkNeed) bool {
	return e.DecodedSize == n.Chunk.SizeDecompressed && e.MD5 == hex.EncodeToString(n.Chunk.HashDecompressed) && e.Compressed == n.Info.UseCompression
}
func loadBundle() *cacheBundle { return readBundle(false) }

// A changed pack is never trusted by the fast path; recovery revalidates each range.
func readBundle(recoverChanged bool) *cacheBundle {
	return readBundleAt(chunkSpoolDir(), recoverChanged)
}

func readBundleAt(root string, recoverChanged bool) *cacheBundle {
	data, err := os.ReadFile(filepath.Join(root, "index.json"))
	if err != nil || len(data) > 32*1024*1024 {
		return nil
	}
	var idx bundleIndex
	if json.Unmarshal(data, &idx) != nil || idx.Schema != 1 || filepath.Base(idx.File) != idx.File || !strings.HasPrefix(idx.File, "resources-") || !strings.HasSuffix(idx.File, ".pack") {
		return nil
	}
	f, err := os.Open(filepath.Join(root, idx.File))
	if err != nil {
		return nil
	}
	stat, err := f.Stat()
	if err != nil {
		f.Close()
		return nil
	}
	sys, ok := stat.Sys().(*syscall.Stat_t)
	if !ok || !stat.Mode().IsRegular() {
		f.Close()
		return nil
	}
	changed := stat.Size() != idx.Size || stat.ModTime().UnixNano() != idx.MtimeNS || sys.Ctim.Sec*1e9+sys.Ctim.Nsec != idx.CtimeNS || sys.Ino != idx.Inode
	if changed && !recoverChanged {
		f.Close()
		return nil
	}
	if changed {
		idx.Complete = false
	}
	for _, e := range idx.Entries {
		if e.Offset < 0 || e.Size < 0 || e.Offset > idx.Size || e.Size > idx.Size-e.Offset {
			f.Close()
			return nil
		}
	}
	return &cacheBundle{index: idx, file: f}
}
func bundleFrom(ctx context.Context) *cacheBundle {
	b, _ := ctx.Value(bundleKey{}).(*cacheBundle)
	return b
}
func (b *cacheBundle) open(n chunkNeed) (io.ReadCloser, int64, bool) {
	if b == nil {
		return nil, 0, false
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	e, ok := b.index.Entries[n.URL]
	if !ok || !entryMatches(e, n) {
		return nil, 0, false
	}
	return io.NopCloser(io.NewSectionReader(b.file, e.Offset, e.Size)), e.Size, true
}
func (b *cacheBundle) invalidate(u string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.index.Entries, u)
	// Retain every other valid range for retries, but never leave a completed badge.
	b.index.Complete = false
	data, err := json.Marshal(b.index)
	if err == nil {
		tmp, e := os.CreateTemp(chunkSpoolDir(), ".invalid-index-")
		if e == nil {
			defer os.Remove(tmp.Name())
			_, e = tmp.Write(data)
			if e == nil {
				e = tmp.Sync()
			}
			ce := tmp.Close()
			if e == nil {
				e = ce
			}
			if e == nil {
				e = os.Rename(tmp.Name(), filepath.Join(chunkSpoolDir(), "index.json"))
			}
		}
		if e == nil {
			return
		}
	}
	_ = os.Remove(filepath.Join(chunkSpoolDir(), "index.json"))
}
func automaticCacheStatus(ctx context.Context, assets []asset) (bool, int, error) {
	needs, fingerprint, err := cacheNeeds(assets)
	if err != nil {
		return false, 0, err
	}
	if b := loadBundle(); b != nil {
		ok := bundleContainsAll(b, needs, fingerprint)
		b.file.Close()
		if ok {
			return true, len(needs), nil
		}
	}
	loose := 0
	for _, n := range needs {
		for _, path := range looseCandidates(n.URL) {
			if stat, e := os.Stat(path); e == nil && stat.Mode().IsRegular() {
				loose++
				break
			}
		}
	}
	// Small loose caches can still be verified directly. Large legacy caches are
	// consolidated automatically on the background availability worker.
	if loose >= 128 || (loose > 0 && hasBundleIndex()) || changedBundleExists() {
		return packCachedChunks(ctx, assets)
	}
	complete, count := cachedAssetsComplete(assets)
	return complete, count, nil
}
func looseCandidates(u string) []string {
	sum := md5.Sum([]byte(u))
	name := hex.EncodeToString(sum[:]) + ".chunk"
	paths := []string{filepath.Join(chunkSpoolDir(), name)}
	if root := os.Getenv("HOYODOWN_LEGACY_SPOOL_DIR"); root != "" && filepath.Clean(root) != filepath.Clean(chunkSpoolDir()) {
		paths = append(paths, filepath.Join(root, name))
	}
	return paths
}
func openLoose(n chunkNeed) (io.ReadCloser, int64, string, error) {
	for _, path := range looseCandidates(n.URL) {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		stat, err := f.Stat()
		if err == nil && stat.Mode().IsRegular() {
			return f, stat.Size(), path, nil
		}
		f.Close()
	}
	return nil, 0, "", os.ErrNotExist
}
func bundleContainsAll(b *cacheBundle, needs []chunkNeed, fingerprint string) bool {
	if b == nil || !b.index.Complete || b.index.Fingerprint != fingerprint {
		return false
	}
	for _, n := range needs {
		if e, ok := b.index.Entries[n.URL]; !ok || !entryMatches(e, n) {
			return false
		}
	}
	return true
}

// packCachedChunks never requests payloads. Missing/partial chunks stay resumable;
// even an incomplete old cache can be consolidated into a reusable pack.
func packCachedChunks(ctx context.Context, assets []asset) (complete bool, count int, err error) {
	needs, fingerprint, err := cacheNeeds(assets)
	if err != nil {
		return false, 0, err
	}
	old := readBundle(true)
	if old != nil {
		defer old.file.Close()
	}
	if bundleContainsAll(old, needs, fingerprint) {
		return true, len(needs), nil
	}
	root := chunkSpoolDir()
	// Do not create a pack for a new empty cache.
	present := false
	for _, n := range needs {
		if old != nil {
			if e, ok := old.index.Entries[n.URL]; ok && entryMatches(e, n) {
				present = true
				break
			}
		}
		for _, p := range looseCandidates(n.URL) {
			if st, e := os.Stat(p); e == nil && st.Mode().IsRegular() {
				present = true
				break
			}
		}
		if present {
			break
		}
	}
	if !present {
		return len(needs) == 0, 0, nil
	}
	if err = os.MkdirAll(root, 0755); err != nil {
		return
	}
	// Single pack publisher per game/version, also safe with CLI alongside GUI.
	lock, err := os.OpenFile(filepath.Join(root, ".pack.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return false, 0, err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return false, 0, fmt.Errorf("cache packaging is already running")
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	// A prior timeout/kill can leave temporary payloads; only our private
	// unpublished files are reclaimed while holding the publisher lock.
	for _, pattern := range []string{".resources-*", ".index-*"} {
		paths, _ := filepath.Glob(filepath.Join(root, pattern))
		for _, p := range paths {
			_ = os.Remove(p)
		}
	}
	tmp, err := os.CreateTemp(root, ".resources-")
	if err != nil {
		return false, 0, err
	}
	defer tmp.Close()
	defer os.Remove(tmp.Name())
	manifest, _ := ctx.Value(manifestKey{}).(string)
	idx := bundleIndex{ManifestKey: manifest, Schema: 1, Game: os.Getenv("HOYODOWN_CACHE_GAME"), GameName: os.Getenv("HOYODOWN_CACHE_NAME"), Region: os.Getenv("HOYODOWN_CACHE_REGION"), From: os.Getenv("HOYODOWN_CACHE_FROM"), Version: os.Getenv("HOYODOWN_CACHE_VERSION"), Fingerprint: fingerprint, Entries: map[string]bundleEntry{}}
	complete = true
	var offset int64
	var consumed []string
	for _, n := range needs {
		if err = ctx.Err(); err != nil {
			return false, count, err
		}
		var r io.ReadCloser
		var size int64
		var source string
		r, size, source, err = openLoose(n)
		if err != nil && old != nil {
			r, size, _ = old.open(n)
			source = ""
		}
		if r == nil {
			complete = false
			continue
		}
		// Verify and copy the same raw stream, so the index never certifies unchecked bytes.
		writer := &bundleWriter{Writer: tmp}
		raw := io.TeeReader(r, writer)
		_, checkErr := inspectChunkReader(raw, n.Info, n.Chunk)
		r.Close()
		if writer.err != nil {
			return false, count, writer.err
		}
		if checkErr != nil {
			if err = tmp.Truncate(offset); err != nil {
				return false, count, err
			}
			if _, err = tmp.Seek(offset, io.SeekStart); err != nil {
				return false, count, err
			}
			complete = false
			continue
		}
		end, seekErr := tmp.Seek(0, io.SeekCurrent)
		if seekErr != nil {
			return false, count, seekErr
		}
		if end-offset != size {
			return false, count, fmt.Errorf("cache changed during packaging")
		}
		idx.Entries[n.URL] = bundleEntry{offset, size, n.Chunk.SizeDecompressed, hex.EncodeToString(n.Chunk.HashDecompressed), n.Info.UseCompression}
		offset = end
		count++
		if source != "" {
			consumed = append(consumed, source)
		}
	}
	if err = ctx.Err(); err != nil {
		return false, count, err
	}
	if count == 0 {
		return complete, 0, nil
	}
	if err = tmp.Sync(); err != nil {
		return false, count, err
	}
	if err = tmp.Close(); err != nil {
		return false, count, err
	}
	idx.File = "resources-" + filepath.Base(tmp.Name())[len(".resources-"):] + ".pack"
	final := filepath.Join(root, idx.File)
	if err = os.Rename(tmp.Name(), final); err != nil {
		return false, count, err
	}
	published := false
	defer func() {
		if !published {
			_ = os.Remove(final)
		}
	}()
	stat, err := os.Stat(final)
	if err != nil {
		return false, count, err
	}
	sys := stat.Sys().(*syscall.Stat_t)
	idx.Size = stat.Size()
	idx.MtimeNS = stat.ModTime().UnixNano()
	idx.CtimeNS = sys.Ctim.Sec*1e9 + sys.Ctim.Nsec
	idx.Inode = sys.Ino
	idx.Complete = complete
	data, err := json.Marshal(idx)
	if err != nil {
		return false, count, err
	}
	meta, err := os.CreateTemp(root, ".index-")
	if err != nil {
		return false, count, err
	}
	defer os.Remove(meta.Name())
	_, err = meta.Write(data)
	if err == nil {
		err = meta.Sync()
	}
	closeErr := meta.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return false, count, err
	}
	if err = os.Rename(meta.Name(), filepath.Join(root, "index.json")); err != nil {
		return false, count, err
	}
	published = true
	dir, err := os.Open(root)
	if err != nil {
		return false, count, err
	}
	err = dir.Sync()
	dir.Close()
	if err != nil {
		return false, count, err
	}
	// Index and pack are durable; delete only exact chunks incorporated successfully.
	for _, path := range consumed {
		_ = os.Remove(path)
	}
	if old != nil && old.index.File != idx.File {
		_ = os.Remove(filepath.Join(root, old.index.File))
	}
	return complete, count, nil
}
