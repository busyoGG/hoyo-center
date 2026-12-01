package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestSpoolPartialResume(t *testing.T) {
	t.Setenv("HOYODOWN_SPOOL_DIR", t.TempDir())
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if requests == 1 {
			w.Header().Set("Content-Length", "10")
			fmt.Fprint(w, "abcde")
			return
		}
		if r.Header.Get("Range") != "bytes=5-" {
			t.Errorf("Range = %q", r.Header.Get("Range"))
		}
		w.Header().Set("Content-Range", "bytes 5-9/10")
		w.WriteHeader(http.StatusPartialContent)
		fmt.Fprint(w, "fghij")
	}))
	defer srv.Close()
	if _, err := spoolChunk(context.Background(), srv.Client(), srv.URL); err == nil {
		t.Fatal("truncated response accepted")
	}
	path, err := spoolChunk(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "abcdefghij" {
		t.Fatalf("got %q", got)
	}
	if _, err := spoolChunk(context.Background(), srv.Client(), srv.URL); err != nil || requests != 2 {
		t.Fatalf("cache reuse: requests=%d err=%v", requests, err)
	}
}

func TestSpoolPartialResponses(t *testing.T) {
	for _, tc := range []struct {
		name, contentRange, body string
		status                   int
		wantErr                  bool
		requests                 int
	}{
		{"ignored", "", "abcdefghij", 200, false, 1},
		{"wrong-start", "bytes 4-9/10", "fghij", 206, true, 1},
		{"wrong-end", "bytes 5-8/10", "fghi", 206, true, 1},
		{"wrong-total", "bytes 5-10/10", "fghij", 206, true, 1},
		{"wrong-length", "bytes 5-9/10", "fghi", 206, true, 1},
		{"truncated", "bytes 5-9/10", "fg", 206, true, 1},
		{"416-full", "", "", 416, false, 2},
		{"416-once", "", "", 416, true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("HOYODOWN_SPOOL_DIR", dir)
			requests := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				if requests == 2 {
					if r.Header.Get("Range") != "" {
						t.Error("fallback still has Range")
					}
					if tc.name == "416-once" {
						w.WriteHeader(416)
						return
					}
					fmt.Fprint(w, "abcdefghij")
					return
				}
				if r.Header.Get("Range") != "bytes=5-" {
					t.Errorf("Range = %q", r.Header.Get("Range"))
				}
				if tc.contentRange != "" {
					w.Header().Set("Content-Range", tc.contentRange)
				}
				if tc.name == "truncated" {
					w.Header().Set("Content-Length", "5")
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			sum := md5.Sum([]byte(srv.URL))
			name := filepath.Join(dir, hex.EncodeToString(sum[:])+".chunk")
			if err := os.WriteFile(name+".part", []byte("abcde"), 0600); err != nil {
				t.Fatal(err)
			}
			path, err := spoolChunk(context.Background(), srv.Client(), srv.URL)
			if (err != nil) != tc.wantErr || requests != tc.requests {
				t.Fatalf("err=%v requests=%d", err, requests)
			}
			if tc.wantErr {
				if _, err := os.Stat(name); !os.IsNotExist(err) {
					t.Fatal("invalid response promoted to cache")
				}
				if tc.name == "truncated" {
					b, _ := os.ReadFile(name + ".part")
					if string(b) != "abcdefg" {
						t.Fatalf("partial lost: %q", b)
					}
				}
			} else {
				b, _ := os.ReadFile(path)
				if string(b) != "abcdefghij" {
					t.Fatalf("got %q", b)
				}
			}
		})
	}
}

func readProgress(t *testing.T, b *bytes.Buffer) []progressEvent {
	t.Helper()
	dec := json.NewDecoder(b)
	var result []progressEvent
	for {
		var e progressEvent
		err := dec.Decode(&e)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		result = append(result, e)
	}
	return result
}

func TestProgressCounters(t *testing.T) {
	t.Setenv("HOYODOWN_PROGRESS", "1")
	t.Setenv("HOYODOWN_SPOOL_DIR", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "abc") }))
	defer srv.Close()
	a := asset{Name: "game", Size: 3, ChunksInfo: chunksInfo{BaseURL: srv.URL}, Chunks: []chunk{cacheOnlyChunk("one", "abc", -1)}}
	var out bytes.Buffer
	p := &progressReporter{out: &out}
	ctx := context.WithValue(context.Background(), progressKey{}, p)
	for i := 0; i < 2; i++ {
		out.Reset()
		if _, _, err := cacheMissingChunks(ctx, srv.Client(), []asset{a, a}); err != nil {
			t.Fatal(err)
		}
		events := readProgress(t, &out)
		if len(events) < 2 || events[0].Unit != "bytes" || events[0].Total != 3 || events[len(events)-1] != (progressEvent{"progress", "download", 3, 3, "bytes"}) {
			t.Fatalf("cache progress=%+v", events)
		}
	}
	out.Reset()
	dir := t.TempDir()
	// Reused installed bytes must count toward the same uncompressed denominator.
	if err := os.WriteFile(filepath.Join(dir, "game"), []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	a.Chunks[0].OldOffset = 0
	if err := downloadAssets(ctx, srv.Client(), []asset{a}, dir, 2, 3, 0, true); err != nil {
		t.Fatal(err)
	}
	events := readProgress(t, &out)
	var installs []progressEvent
	for _, event := range events {
		if event.Phase == "install" {
			installs = append(installs, event)
		}
	}
	if len(installs) < 2 || installs[0] != (progressEvent{"progress", "install", 0, 3, "bytes"}) || installs[len(installs)-1] != (progressEvent{"progress", "install", 3, 3, "bytes"}) {
		t.Fatalf("install progress=%+v", events)
	}
}

func TestProgressDisabledAndConcurrent(t *testing.T) {
	t.Setenv("HOYODOWN_PROGRESS", "")
	_, p := withProgress(context.Background())
	if p != nil {
		t.Fatal("progress enabled by default")
	}
	p.emit("prepare", 0, 0, "chunks", true)
	t.Setenv("HOYODOWN_PROGRESS", "1")
	ctx, p := withProgress(context.Background())
	if p == nil {
		t.Fatal("progress not enabled")
	}
	_, again := withProgress(ctx)
	if again != p {
		t.Fatal("context reporter replaced")
	}
	var out bytes.Buffer
	p.out = &out
	p.emit("prepare", 0, 0, "chunks", true)
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) { defer wg.Done(); p.emit("install", int64(i), 50, "bytes", true) }(i)
	}
	wg.Wait()
	p.emit("install", 50, 50, "bytes", true)
	events := readProgress(t, &out)
	if len(events) != 52 || events[0] != (progressEvent{"progress", "prepare", 0, 0, "chunks"}) || events[len(events)-1].Completed != 50 {
		t.Fatalf("events=%+v", events)
	}
	for i := 2; i < len(events); i++ {
		if events[i].Completed < events[i-1].Completed {
			t.Fatal("counter regressed")
		}
	}
}
