package main

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type networkKey struct{}
type networkEntry struct{ size, done, reused int64 }
type networkProgress struct {
	mu          sync.Mutex
	reporter    *progressReporter
	entries     map[string]*networkEntry
	last        time.Time
	transferred int64
}

func networkFrom(ctx context.Context) *networkProgress {
	n, _ := ctx.Value(networkKey{}).(*networkProgress)
	return n
}
func spoolName(requestURL string) string {
	sum := md5.Sum([]byte(requestURL))
	return filepath.Join(chunkSpoolDir(), hex.EncodeToString(sum[:])+".chunk")
}
func withNetworkProgress(ctx context.Context, assets []asset) (context.Context, *networkProgress) {
	ctx, p := withProgress(ctx)
	if p == nil {
		return ctx, nil
	}
	n := &networkProgress{reporter: p, entries: make(map[string]*networkEntry), last: time.Now()}
	for _, a := range assets {
		for _, ch := range a.Chunks {
			if ch.OldOffset != -1 {
				continue
			}
			u := strings.TrimRight(a.ChunksInfo.BaseURL, "/") + "/" + ch.Name
			if _, ok := n.entries[u]; ok {
				continue
			}
			size := ch.Size
			if !a.ChunksInfo.UseCompression {
				size = ch.SizeDecompressed
			}
			e := &networkEntry{size: size}
			if r, size, ok := bundleFrom(ctx).open(chunkNeed{u, a.ChunksInfo, ch}); ok {
				r.Close()
				e.done = size
				e.reused = size
				if size > e.size {
					e.size = size
				}
			}
			paths := looseCandidates(u)
			for _, p := range looseCandidates(u) {
				paths = append(paths, p+".part")
			}
			for _, path := range paths {
				if e.done > 0 {
					break
				}
				if stat, err := os.Stat(path); err == nil {
					e.done = stat.Size()
					e.reused = e.done
					if e.done > e.size {
						e.size = e.done
					}
					break
				}
			}
			n.entries[u] = e
		}
	}
	n.publish(true)
	return context.WithValue(ctx, networkKey{}, n), n
}
func (n *networkProgress) position(u string, done, total int64) {
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	e := n.entries[u]
	if e == nil {
		e = &networkEntry{reused: done}
		n.entries[u] = e
	}
	if total >= 0 {
		e.size = total
	}
	if done > e.size {
		e.size = done
	}
	e.done = done
	if e.reused > done {
		e.reused = done
	}
	n.publishLocked(true)
}
func (n *networkProgress) add(u string, count int64) {
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	e := n.entries[u]
	if e == nil {
		e = &networkEntry{}
		n.entries[u] = e
	}
	e.done += count
	if e.done > e.size {
		e.size = e.done
	}
	n.transferred += count
	n.publishLocked(false)
}
func (n *networkProgress) publish(force bool) {
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.publishLocked(force)
}
func (n *networkProgress) publishLocked(force bool) {
	elapsed := time.Since(n.last).Seconds()
	if !force && elapsed < 0.1 {
		return
	}
	var done, total, reused int64
	for _, e := range n.entries {
		done += e.done
		total += e.size
		reused += e.reused
	}
	speed := float64(0)
	if elapsed > 0 {
		speed = float64(n.transferred) / elapsed
	}
	n.reporter.mu.Lock()
	_ = json.NewEncoder(n.reporter.out).Encode(map[string]interface{}{"type": "progress", "phase": "download", "completed": done, "total": total, "unit": "bytes", "speed_bps": speed, "reused_bytes": reused})
	n.reporter.mu.Unlock()
	n.last = time.Now()
	n.transferred = 0
}

type networkReader struct {
	io.Reader
	progress *networkProgress
	url      string
}

func (r networkReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.progress.add(r.url, int64(n))
	return n, err
}
