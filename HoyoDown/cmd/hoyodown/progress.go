package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"sync"
	"time"
)

type progressKey struct{}
type progressEvent struct {
	Type      string `json:"type"`
	Phase     string `json:"phase"`
	Completed int64  `json:"completed"`
	Total     int64  `json:"total"`
	Unit      string `json:"unit"`
}

// One reporter is shared through the operation context, never a global counter.
type progressReporter struct {
	mu        sync.Mutex
	out       io.Writer
	last      time.Time
	completed int64
	phase     string
}

func withProgress(ctx context.Context) (context.Context, *progressReporter) {
	if p, ok := ctx.Value(progressKey{}).(*progressReporter); ok {
		return ctx, p
	}
	if os.Getenv("HOYODOWN_PROGRESS") != "1" {
		return ctx, nil
	}
	p := &progressReporter{out: os.Stdout}
	return context.WithValue(ctx, progressKey{}, p), p
}

func (p *progressReporter) start(phase string, total int64, unit string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.phase, p.completed, p.last = phase, 0, time.Now()
	_ = json.NewEncoder(p.out).Encode(progressEvent{"progress", phase, 0, total, unit})
}

func (p *progressReporter) emit(phase string, completed, total int64, unit string, force bool) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	// Callbacks may arrive out of order after atomic additions in worker goroutines.
	if phase == p.phase && completed < p.completed {
		completed = p.completed
	}
	if !force && phase == p.phase && time.Since(p.last) < 100*time.Millisecond {
		return
	}
	p.phase, p.completed, p.last = phase, completed, time.Now()
	_ = json.NewEncoder(p.out).Encode(progressEvent{"progress", phase, completed, total, unit})
}
