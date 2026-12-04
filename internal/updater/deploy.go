package updater

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type sourceChunk struct {
	path         string
	offset, size uint64
}
type stableChunk struct{ offset, size uint64 }

func filterInstalled(c *Content, dir string) {
	selected := map[string]bool{}
	for _, a := range c.Assets {
		if a.Category != "game" {
			if m, e := os.Stat(filepath.Join(dir, a.Name)); e == nil && m.Mode().IsRegular() {
				selected[a.Category] = true
			}
		}
	}
	out := make([]Asset, 0, len(c.Assets))
	for _, a := range c.Assets {
		if a.Category == "game" || a.Category == "asb" || selected[a.Category] {
			out = append(out, a)
		}
	}
	c.Assets = out
}
func reusable(c Content, dir string) (map[string]sourceChunk, error) {
	out := map[string]sourceChunk{}
	root, e := openDirectory(dir)
	if e != nil {
		return nil, e
	}
	defer root.Close()
	assets := append(append([]Asset{}, c.PreviousAssets...), c.Assets...)
	for _, a := range assets {
		if a.Directory {
			continue
		}
		f, e := root.read(a.Name)
		if e != nil {
			continue
		}
		for _, ch := range a.Chunks {
			data := make([]byte, ch.Size)
			if _, e = f.ReadAt(data, int64(ch.Offset)); e == nil && strings.EqualFold(md5sum(data), ch.MD5) {
				out[ch.MD5] = sourceChunk{a.Name, ch.Offset, ch.Size}
			}
		}
		f.Close()
	}
	return out, nil
}
func removeReusable(c *Content, dir string) error {
	r, e := reusable(*c, dir)
	if e != nil {
		return e
	}
	for i := range c.Assets {
		a := &c.Assets[i]
		out := make([]Chunk, 0, len(a.Chunks))
		for _, ch := range a.Chunks {
			if _, ok := r[ch.MD5]; !ok {
				out = append(out, ch)
			}
		}
		a.Chunks = out
	}
	return nil
}
func (e *Engine) withPrevious(ctx context.Context, c *Content) error {
	v, err := e.Config.Version(c.Code)
	if err != nil {
		return err
	}
	if v != c.Version {
		prev, err := e.Catalog.Content(ctx, c.Code, v, false)
		if err != nil {
			return err
		}
		c.PreviousAssets = prev.Assets
	}
	return nil
}
func (e *Engine) fetchAll(c *cache, all []Chunk) error {
	ctx, cancel := context.WithCancel(c.ctx)
	defer cancel()
	oldCtx := c.ctx
	c.ctx = ctx
	defer func() { c.ctx = oldCtx }()
	jobs := make(chan Chunk)
	var wg sync.WaitGroup
	var once sync.Once
	var first error
	n := e.Config.Threads
	if n > len(all) {
		n = len(all)
	}
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ch := range jobs {
				if _, err := c.fetch(ch); err != nil {
					once.Do(func() { first = err; cancel() })
					return
				}
			}
		}()
	}
send:
	for _, ch := range all {
		select {
		case jobs <- ch:
		case <-ctx.Done():
			break send
		}
	}
	close(jobs)
	wg.Wait()
	if first != nil {
		return first
	}
	if err := oldCtx.Err(); err != nil {
		return err
	}
	c.progress(true)
	return nil
}
func (e *Engine) deploy(ctx context.Context, c Content, dir string, sink func(Event), repair bool, spool string) error {
	root, err := openDirectory(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	reuse, err := reusable(c, dir)
	if err != nil {
		return err
	}
	cache, err := newCache(ctx, e.Config, e.Catalog, c, sink)
	if err != nil {
		return err
	}
	cache.installSpool = spool
	damaged := c
	damaged.Assets = nil
	for _, a := range c.Assets {
		if !a.Directory && !valid(root, a) {
			damaged.Assets = append(damaged.Assets, a)
		}
	}
	all := chunks(damaged)
	// Snapshot every source before the first replacement. A single unlinked file
	// avoids descriptor growth while preserving cross-file swaps and reordering.
	tempName := ".hoyo-" + uuid()
	source, err := root.OpenFile(tempName, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer source.Close()
	if err = root.Remove(tempName); err != nil {
		return err
	}
	stable := map[string]stableChunk{}
	position := uint64(0)
	for _, ch := range all {
		if err = ctx.Err(); err != nil {
			return err
		}
		if _, ok := stable[ch.MD5]; ok {
			continue
		}
		if src, ok := reuse[ch.MD5]; ok {
			f, err := root.read(src.path)
			if err != nil {
				return err
			}
			data := make([]byte, src.size)
			_, err = f.ReadAt(data, int64(src.offset))
			f.Close()
			if err != nil {
				return err
			}
			if _, err = source.Write(data); err != nil {
				return err
			}
			stable[ch.MD5] = stableChunk{position, src.size}
			position += src.size
		}
	}
	needed := []Chunk{}
	for _, ch := range all {
		if _, ok := reuse[ch.MD5]; ok {
			cache.setCompleted(ch, chunkAmount(ch))
			cache.credit(ch, chunkAmount(ch))
		} else {
			needed = append(needed, ch)
		}
	}
	if err = e.fetchAll(cache, needed); err != nil {
		return err
	}
	total, done := uint64(0), uint64(0)
	for _, a := range c.Assets {
		total += a.Size
	}
	phase := "install"
	if repair {
		phase = "repair"
	}
	for _, a := range c.Assets {
		if err = ctx.Err(); err != nil {
			return err
		}
		if a.Directory {
			if err = root.mkdir(a.Name); err != nil {
				return err
			}
			continue
		}
		if !valid(root, a) {
			if err = assembleAsset(root, a, source, stable, cache); err != nil {
				return err
			}
		}
		done += a.Size
		sink(Event{Kind: "progress", Phase: phase, Completed: done, Total: total, Unit: "bytes"})
	}
	for _, a := range c.Assets {
		if !a.Directory && !valid(root, a) {
			return fmt.Errorf("最终文件校验失败: %s", a.Name)
		}
	}
	return nil
}
func assembleAsset(root *directory, a Asset, source *os.File, stable map[string]stableChunk, cache *cache) error {
	s, err := root.stage(a.Name)
	if err != nil {
		return err
	}
	defer s.close()
	for _, ch := range a.Chunks {
		if err = cache.ctx.Err(); err != nil {
			return err
		}
		var data []byte
		if old, ok := stable[ch.MD5]; ok {
			data = make([]byte, old.size)
			if _, err = source.ReadAt(data, int64(old.offset)); err != nil {
				return err
			}
			if uint64(len(data)) != ch.Size || !strings.EqualFold(md5sum(data), ch.MD5) {
				data, err = cache.fetch(ch)
			}
		} else {
			data, err = cache.fetch(ch)
		}
		if err != nil {
			return err
		}
		if _, err = s.file.WriteAt(data, int64(ch.Offset)); err != nil {
			return err
		}
	}
	if err = s.file.Truncate(int64(a.Size)); err != nil {
		return err
	}
	if _, err = s.file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	size, hash, err := hashFile(s.file)
	if err != nil {
		return err
	}
	if size != a.Size || !strings.EqualFold(hash, a.MD5) {
		return fmt.Errorf("目标文件校验失败: %s", a.Name)
	}
	return s.commit()
}
func verifyPayload(path string, c Content) error {
	root, err := openDirectory(path)
	if err != nil {
		return err
	}
	defer root.Close()
	expected := map[string]bool{"config.ini": true}
	for _, a := range c.Assets {
		if err = relative(a.Name); err != nil {
			return err
		}
		for p := a.Name; p != "."; p = filepath.Dir(p) {
			expected[p] = true
		}
		if !a.Directory && !valid(root, a) {
			return fmt.Errorf("安装文件校验失败: %s", a.Name)
		}
	}
	var walk func(string) error
	walk = func(dir string) error {
		f, err := root.Open(dir)
		if err != nil {
			return err
		}
		entries, err := f.ReadDir(-1)
		f.Close()
		if err != nil {
			return err
		}
		for _, entry := range entries {
			p := filepath.Join(dir, entry.Name())
			if !expected[p] {
				if strings.HasPrefix(entry.Name(), ".hoyo-") && isUUID(strings.TrimPrefix(entry.Name(), ".hoyo-")) && entry.Type().IsRegular() {
					if err = root.Remove(p); err != nil {
						return err
					}
					continue
				}
				return fmt.Errorf("安装暂存目录包含清单外内容: %s", p)
			}
			if entry.IsDir() {
				if err = walk(p); err != nil {
					return err
				}
			} else if !entry.Type().IsRegular() {
				return fmt.Errorf("安装暂存内容不是普通文件")
			}
		}
		return nil
	}
	return walk(".")
}
