package updater

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

type CacheEntry struct {
	Offset      uint64 `json:"offset"`
	Size        uint64 `json:"size"`
	DecodedSize uint64 `json:"decoded_size"`
	MD5         string `json:"md5"`
	Compressed  bool   `json:"compressed"`
}
type CacheIndex struct {
	Schema      uint32                `json:"schema"`
	Game        string                `json:"game"`
	GameName    string                `json:"game_name"`
	Region      string                `json:"region"`
	From        string                `json:"from"`
	Version     string                `json:"version"`
	File        string                `json:"file"`
	Fingerprint string                `json:"fingerprint"`
	ManifestKey string                `json:"manifest_key"`
	Complete    bool                  `json:"complete"`
	Size        uint64                `json:"size"`
	MtimeNS     int64                 `json:"mtime_ns"`
	CtimeNS     int64                 `json:"ctime_ns"`
	Inode       uint64                `json:"inode"`
	Entries     map[string]CacheEntry `json:"entries"`
}
type cache struct {
	scope, legacy, installSpool string
	client                      *http.Client
	ctx                         context.Context
	sink                        func(Event)
	total                       uint64
	mu                          sync.Mutex
	network, reused, completed  uint64
	acquired                    map[string]uint64
	credited                    map[string]bool
	transfers                   map[string]*sync.Mutex
	window                      time.Time
	windowBytes                 uint64
}

func cacheKey(u string) string { return md5sum([]byte(u)) + ".chunk" }
func chunkAmount(c Chunk) uint64 {
	if c.Compressed {
		return c.CompressedSize
	}
	return c.Size
}
func decoded(b []byte, c Chunk) ([]byte, error) {
	var e error
	if c.Compressed {
		b, e = decompress(b)
		if e != nil {
			return nil, e
		}
	}
	if uint64(len(b)) != c.Size || !strings.EqualFold(md5sum(b), c.MD5) {
		return nil, fmt.Errorf("资源分片校验失败")
	}
	return b, nil
}
func newCache(ctx context.Context, conf Config, cat Catalog, c Content, sink func(Event)) (*cache, error) {
	scope, e := conf.Scope(c.Code, c.Version)
	if e != nil {
		return nil, e
	}
	return &cache{scope: scope, legacy: conf.Spool, client: cat.Client, ctx: ctx, sink: sink, total: amount(chunks(c)), acquired: map[string]uint64{}, credited: map[string]bool{}, transfers: map[string]*sync.Mutex{}, window: time.Now()}, nil
}
func readIndex(scope string) *CacheIndex {
	var i CacheIndex
	if readJSON(filepath.Join(scope, "index.json"), &i) != nil || i.Schema != 1 || !strings.HasPrefix(i.File, "resources-") || !strings.HasSuffix(i.File, ".pack") || relative(i.File) != nil || strings.Contains(i.File, "/") {
		return nil
	}
	return &i
}
func trusted(scope string, i *CacheIndex) bool {
	m, e := os.Stat(filepath.Join(scope, i.File))
	if e != nil || !m.Mode().IsRegular() {
		return false
	}
	s := m.Sys().(*syscall.Stat_t)
	return uint64(m.Size()) == i.Size && s.Ino == i.Inode && s.Mtim.Sec*1e9+s.Mtim.Nsec == i.MtimeNS && s.Ctim.Sec*1e9+s.Ctim.Nsec == i.CtimeNS
}
func (c *cache) fastCompleteFor(code, version, region, from string) bool {
	for _, scope := range []string{c.scope, filepath.Join(c.scope, "full")} {
		i := readIndex(scope)
		if i != nil && i.Complete && trusted(scope, i) && i.Game == code && i.Version == version && i.Region == region && (i.From == "" || i.From == from) && (scope == c.scope || i.From == "") {
			return true
		}
	}
	return false
}
func packed(scope string, ch Chunk) ([]byte, error) {
	i := readIndex(scope)
	if i == nil {
		return nil, nil
	}
	e, ok := i.Entries[cacheKey(ch.URL)]
	if !ok {
		e, ok = i.Entries[ch.URL]
	}
	if !ok || e.DecodedSize != ch.Size || e.MD5 != ch.MD5 || e.Compressed != ch.Compressed {
		return nil, nil
	}
	f, err := os.Open(filepath.Join(scope, i.File))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	m, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if e.Offset > uint64(m.Size()) || e.Size > uint64(m.Size())-e.Offset {
		return nil, nil
	}
	b, err := io.ReadAll(io.NewSectionReader(f, int64(e.Offset), int64(e.Size)))
	if err != nil {
		return nil, err
	}
	if _, err = decoded(b, ch); err != nil {
		return nil, nil
	}
	return b, nil
}
func (c *cache) local(ch Chunk) ([]byte, error) {
	full := filepath.Join(c.scope, "full")
	if b, e := packed(full, ch); e != nil || b != nil {
		return b, e
	}
	if b, e := os.ReadFile(filepath.Join(full, cacheKey(ch.URL))); e == nil {
		if _, e = decoded(b, ch); e == nil {
			return b, nil
		}
	}
	if b, e := packed(c.scope, ch); e != nil || b != nil {
		return b, e
	}
	paths := []string{}
	if c.installSpool != "" {
		paths = append(paths, filepath.Join(c.installSpool, sha256sum([]byte(ch.URL+":"+ch.MD5))+".chunk"))
	}
	for _, base := range []string{c.scope, c.legacy} {
		paths = append(paths, filepath.Join(base, cacheKey(ch.URL)))
	}
	for _, p := range paths {
		if b, e := os.ReadFile(p); e == nil {
			if _, e = decoded(b, ch); e == nil {
				return b, nil
			}
		}
	}
	return nil, nil
}
func (c *cache) setCompletedLocked(ch Chunk, n uint64) {
	old := c.acquired[ch.URL]
	c.acquired[ch.URL] = n
	if n >= old {
		c.completed += n - old
	} else {
		c.completed -= old - n
	}
}
func (c *cache) setCompleted(ch Chunk, n uint64) {
	c.mu.Lock()
	c.setCompletedLocked(ch, n)
	c.mu.Unlock()
}
func (c *cache) credit(ch Chunk, n uint64) {
	c.mu.Lock()
	if !c.credited[ch.URL] {
		c.credited[ch.URL] = true
		c.reused += n
	}
	c.mu.Unlock()
}
func (c *cache) progress(force bool) {
	c.mu.Lock()
	elapsed := time.Since(c.window).Seconds()
	if elapsed < 0.1 && !force {
		c.mu.Unlock()
		return
	}
	speed := float64(c.network-c.windowBytes) / elapsed
	c.window = time.Now()
	c.windowBytes = c.network
	e := Event{Kind: "progress", Phase: "download", Completed: c.completed, Total: c.total, Unit: "bytes", SpeedBPS: speed, ReusedBytes: c.reused}
	c.mu.Unlock()
	c.sink(e)
}
func (c *cache) fetch(ch Chunk) ([]byte, error) {
	if e := c.ctx.Err(); e != nil {
		return nil, e
	}
	c.mu.Lock()
	lock := c.transfers[ch.URL]
	if lock == nil {
		lock = &sync.Mutex{}
		c.transfers[ch.URL] = lock
	}
	c.mu.Unlock()
	lock.Lock()
	defer lock.Unlock()
	if b, e := c.local(ch); e != nil {
		return nil, e
	} else if b != nil {
		c.credit(ch, uint64(len(b)))
		c.setCompleted(ch, uint64(len(b)))
		c.progress(false)
		return decoded(b, ch)
	}
	if e := os.MkdirAll(c.scope, 0755); e != nil {
		return nil, e
	}
	dest := filepath.Join(c.scope, cacheKey(ch.URL))
	part := dest + ".part"
	if !exists(part) {
		candidates := []string{filepath.Join(c.scope, "full", cacheKey(ch.URL)+".part"), filepath.Join(c.legacy, cacheKey(ch.URL)+".part")}
		if c.installSpool != "" {
			candidates = append(candidates, filepath.Join(c.installSpool, sha256sum([]byte(ch.URL+":"+ch.MD5))+".chunk.partial"))
		}
		for _, p := range candidates {
			if b, e := os.ReadFile(p); e == nil {
				if e = os.WriteFile(part, b, 0644); e != nil {
					return nil, e
				}
				break
			}
		}
	}
	expected := chunkAmount(ch)
	prefix := uint64(0)
	if m, e := os.Stat(part); e == nil {
		prefix = uint64(m.Size())
	}
	if prefix > expected {
		prefix = 0
	}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if e := c.ctx.Err(); e != nil {
			return nil, e
		}
		if e := c.transfer(ch, part, expected, &prefix); e != nil {
			last = e
			continue
		}
		b, e := os.ReadFile(part)
		if e != nil {
			return nil, e
		}
		data, e := decoded(b, ch)
		if e != nil {
			os.Remove(part)
			prefix = 0
			c.setCompleted(ch, 0)
			last = e
			continue
		}
		if e = os.Rename(part, dest); e != nil {
			return nil, e
		}
		c.credit(ch, prefix)
		c.setCompleted(ch, expected)
		c.progress(false)
		return data, nil
	}
	return nil, last
}
func (c *cache) transfer(ch Chunk, part string, expected uint64, prefix *uint64) error {
	offset := uint64(0)
	if m, e := os.Stat(part); e == nil {
		offset = uint64(m.Size())
	}
	if offset == expected && expected > 0 {
		return nil
	}
	if offset > expected && expected > 0 {
		if e := os.Remove(part); e != nil {
			return e
		}
		offset = 0
		*prefix = 0
	}
	req, e := http.NewRequestWithContext(c.ctx, "GET", ch.URL, nil)
	if e != nil {
		return e
	}
	req.Header.Set("Accept-Encoding", "identity")
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	res, e := c.client.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode == 416 {
		os.Remove(part)
		*prefix = 0
		c.setCompleted(ch, 0)
		return fmt.Errorf("服务器拒绝断点，重新下载此分片")
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("HTTP %s", res.Status)
	}
	appendMode := offset > 0 && res.StatusCode == 206
	if appendMode && !strings.HasPrefix(res.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", offset)) {
		return fmt.Errorf("续传范围不匹配")
	}
	flags := os.O_CREATE | os.O_WRONLY
	size := offset
	if appendMode {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
		size = 0
		*prefix = 0
	}
	f, e := os.OpenFile(part, flags, 0644)
	if e != nil {
		return e
	}
	defer f.Close()
	c.setCompleted(ch, size)
	buf := make([]byte, 128*1024)
	for {
		if e = c.ctx.Err(); e != nil {
			return e
		}
		n, readErr := res.Body.Read(buf)
		if n > 0 {
			size += uint64(n)
			if expected > 0 && size > expected {
				return fmt.Errorf("响应超过清单大小")
			}
			if _, e = f.Write(buf[:n]); e != nil {
				return e
			}
			c.mu.Lock()
			c.network += uint64(n)
			c.setCompletedLocked(ch, size)
			c.mu.Unlock()
			c.progress(false)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if expected > 0 && size != expected {
		return fmt.Errorf("下载未完成，断点已保留")
	}
	return nil
}
func (c *cache) pack(all []Chunk, code, version, region, from string) error {
	if e := c.ctx.Err(); e != nil {
		return e
	}
	unique := map[string]Chunk{}
	for _, ch := range all {
		unique[cacheKey(ch.URL)] = ch
	}
	if len(unique) < 128 {
		return nil
	}
	if i := readIndex(c.scope); i != nil && i.Complete && trusted(c.scope, i) {
		ok := true
		for _, ch := range unique {
			e, has := i.Entries[ch.URL]
			if !has || e.DecodedSize != ch.Size || e.MD5 != ch.MD5 || e.Compressed != ch.Compressed {
				ok = false
				break
			}
		}
		if ok {
			return nil
		}
	}
	if e := os.MkdirAll(c.scope, 0755); e != nil {
		return e
	}
	name := "resources-" + uuid() + ".pack"
	temp := filepath.Join(c.scope, name+".tmp")
	out, e := os.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if e != nil {
		return e
	}
	defer out.Close()
	keys := make([]string, 0, len(unique))
	for k := range unique {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	entries := map[string]CacheEntry{}
	offset := uint64(0)
	var fp strings.Builder
	for _, k := range keys {
		if e = c.ctx.Err(); e != nil {
			return e
		}
		ch := unique[k]
		b, e := c.local(ch)
		if e != nil {
			return e
		}
		if b == nil {
			return fmt.Errorf("部分分片尚未完成，无法打包")
		}
		if _, e = decoded(b, ch); e != nil {
			return e
		}
		if _, e = out.Write(b); e != nil {
			return e
		}
		entries[ch.URL] = CacheEntry{Offset: offset, Size: uint64(len(b)), DecodedSize: ch.Size, MD5: ch.MD5, Compressed: ch.Compressed}
		offset += uint64(len(b))
		fmt.Fprintf(&fp, "%s\x00%d\x00%s\x00%t\n", ch.URL, ch.Size, ch.MD5, ch.Compressed)
	}
	if e = out.Sync(); e != nil {
		return e
	}
	if e = out.Close(); e != nil {
		return e
	}
	if e = os.Rename(temp, filepath.Join(c.scope, name)); e != nil {
		return e
	}
	m, e := os.Stat(filepath.Join(c.scope, name))
	if e != nil {
		return e
	}
	s := m.Sys().(*syscall.Stat_t)
	in, e := info(code)
	if e != nil {
		return e
	}
	index := CacheIndex{Schema: 1, Game: code, GameName: in[1], Region: region, From: from, Version: version, File: name, Fingerprint: sha256sum([]byte(fp.String())), Complete: true, Size: uint64(m.Size()), MtimeNS: s.Mtim.Sec*1e9 + s.Mtim.Nsec, CtimeNS: s.Ctim.Sec*1e9 + s.Ctim.Nsec, Inode: s.Ino, Entries: entries}
	if e = atomicJSON(filepath.Join(c.scope, "index.json"), index); e != nil {
		return e
	}
	for _, k := range keys {
		os.Remove(filepath.Join(c.scope, k))
	}
	return nil
}
func chunks(c Content) []Chunk {
	seen := map[string]bool{}
	out := []Chunk{}
	for _, a := range c.Assets {
		for _, ch := range a.Chunks {
			if !seen[ch.URL] {
				seen[ch.URL] = true
				out = append(out, ch)
			}
		}
	}
	return out
}
func amount(all []Chunk) uint64 {
	n := uint64(0)
	for _, ch := range all {
		n += chunkAmount(ch)
	}
	return n
}
