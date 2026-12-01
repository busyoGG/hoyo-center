package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

func bundleFixture(t *testing.T, count int, compressed bool) ([]asset, []chunkNeed, string) {
	t.Helper()
	root := t.TempDir()
	legacy := filepath.Join(root, "chunks")
	t.Setenv("HOYODOWN_LEGACY_SPOOL_DIR", legacy)
	t.Setenv("HOYODOWN_SPOOL_DIR", filepath.Join(legacy, "nap", "3.4.0", "CNREL"))
	t.Setenv("HOYODOWN_CACHE_GAME", "nap")
	t.Setenv("HOYODOWN_CACHE_VERSION", "3.4.0")
	t.Setenv("HOYODOWN_CACHE_REGION", "CNREL")
	if err := os.MkdirAll(legacy, 0755); err != nil {
		t.Fatal(err)
	}
	enc, _ := zstd.NewWriter(nil)
	defer enc.Close()
	var assets []asset
	for i := 0; i < count; i++ {
		payload := []byte(fmt.Sprintf("test payload %04d", i))
		raw := payload
		if compressed {
			raw = enc.EncodeAll(payload, nil)
		}
		hash := md5.Sum(payload)
		ch := chunk{Name: fmt.Sprint(i), Size: int64(len(raw)), SizeDecompressed: int64(len(payload)), HashDecompressed: hash[:], OldOffset: -1}
		a := asset{Name: fmt.Sprint(i), Size: int64(len(payload)), ChunksInfo: chunksInfo{BaseURL: "http://127.0.0.1:1", UseCompression: compressed}, Chunks: []chunk{ch}}
		assets = append(assets, a)
		path := looseCandidates(a.ChunksInfo.BaseURL + "/" + ch.Name)[1]
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	needs, _, err := cacheNeeds(assets)
	if err != nil {
		t.Fatal(err)
	}
	return assets, needs, legacy
}

func TestAutoBundleLegacyAndFastStatus(t *testing.T) {
	for _, compressed := range []bool{false, true} {
		t.Run(fmt.Sprint(compressed), func(t *testing.T) {
			assets, needs, legacy := bundleFixture(t, 128, compressed)
			unrelated := filepath.Join(legacy, "unrelated.chunk")
			os.WriteFile(unrelated, []byte("keep"), 0600)
			partial := looseCandidates(needs[0].URL)[1] + ".part"
			os.WriteFile(partial, []byte("resume"), 0600)
			complete, count, err := automaticCacheStatus(context.Background(), assets)
			if err != nil || !complete || count != 128 {
				t.Fatalf("complete=%v count=%d err=%v", complete, count, err)
			}
			b := loadBundle()
			if b == nil {
				t.Fatal("no published bundle")
			}
			defer b.file.Close()
			if b.index.Game != "nap" || b.index.Version != "3.4.0" || b.index.Region != "CNREL" {
				t.Fatal("missing manifest identity")
			}
			for _, n := range needs {
				if _, e := os.Stat(looseCandidates(n.URL)[1]); !os.IsNotExist(e) {
					t.Fatal("packaged loose file remains")
				}
				r, _, ok := b.open(n)
				if !ok {
					t.Fatal("missing packed range")
				}
				_, e := inspectChunkReader(r, n.Info, n.Chunk)
				r.Close()
				if e != nil {
					t.Fatal(e)
				}
			}
			for _, p := range []string{unrelated, partial} {
				if _, e := os.Stat(p); e != nil {
					t.Fatal("unrelated or partial cache removed")
				}
			}
			indexBefore, _ := os.ReadFile(filepath.Join(chunkSpoolDir(), "index.json"))
			st, _ := b.file.Stat()
			// Fast status does not rewrite/repack the cache or re-read payloads.
			for i := 0; i < 3; i++ {
				ok, n, e := automaticCacheStatus(context.Background(), assets)
				if !ok || n != 128 || e != nil {
					t.Fatal(ok, n, e)
				}
			}
			after, _ := os.ReadFile(filepath.Join(chunkSpoolDir(), "index.json"))
			newStat, _ := b.file.Stat()
			if !bytes.Equal(indexBefore, after) || !st.ModTime().Equal(newStat.ModTime()) {
				t.Fatal("fast status changed cache")
			}
		})
	}
}

func TestBundleTamperSameSizeCannotKeepCompletedBadge(t *testing.T) {
	assets, _, _ := bundleFixture(t, 128, false)
	if _, _, err := packCachedChunks(context.Background(), assets); err != nil {
		t.Fatal(err)
	}
	b := loadBundle()
	path := b.file.Name()
	stat, _ := b.file.Stat()
	b.file.Close()
	time.Sleep(time.Millisecond)
	f, _ := os.OpenFile(path, os.O_WRONLY, 0600)
	f.WriteAt([]byte("X"), 0)
	f.Close()
	os.Chtimes(path, stat.ModTime(), stat.ModTime()) // mtime reset cannot hide ctime change.
	if got := loadBundle(); got != nil {
		got.file.Close()
		t.Fatal("changed pack was trusted")
	}
	ok, count, err := automaticCacheStatus(context.Background(), assets)
	if err != nil || ok || count != 127 {
		t.Fatalf("complete=%v count=%d err=%v", ok, count, err)
	}
	b = loadBundle()
	if b == nil {
		t.Fatal("valid ranges not salvaged")
	}
	defer b.file.Close()
	if b.index.Complete || len(b.index.Entries) != 127 {
		t.Fatal("corrupt range marked complete")
	}
}

func TestBundleCancellationPreservesLooseAndPriorIndex(t *testing.T) {
	assets, needs, _ := bundleFixture(t, 128, true)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := packCachedChunks(ctx, assets); err == nil {
		t.Fatal("cancellation ignored")
	}
	for _, n := range needs {
		if _, err := os.Stat(looseCandidates(n.URL)[1]); err != nil {
			t.Fatal("input removed before publish")
		}
	}
	if hasBundleIndex() {
		t.Fatal("cancelled pack published")
	}
}

func TestPartialBundleResumesAndPackedStreamNeedsNoNetwork(t *testing.T) {
	assets, needs, _ := bundleFixture(t, 129, true)
	missing := needs[0]
	os.Remove(looseCandidates(missing.URL)[1])
	complete, n, err := packCachedChunks(context.Background(), assets)
	if complete || n != 128 || err != nil {
		t.Fatal(complete, n, err)
	}
	payload := []byte("test payload 0000")
	// Sorted URL order starts with /0.
	if missing.Chunk.Name != "0" {
		t.Fatal("fixture order changed")
	}
	enc, _ := zstd.NewWriter(nil)
	raw := enc.EncodeAll(payload, nil)
	enc.Close()
	os.WriteFile(looseCandidates(missing.URL)[1], raw, 0600)
	complete, n, err = automaticCacheStatus(context.Background(), assets)
	if !complete || n != 129 || err != nil {
		t.Fatal(complete, n, err)
	}
	b := loadBundle()
	if b == nil {
		t.Fatal("no bundle")
	}
	defer b.file.Close()
	ctx := context.WithValue(context.Background(), bundleKey{}, b)
	out, err := os.CreateTemp(t.TempDir(), "installed")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if err = streamChunkFrom(ctx, &http.Client{Timeout: time.Second}, missing.Info, missing.Chunk, out); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(out.Name())
	if !bytes.Equal(got, payload) {
		t.Fatalf("wrong decoded content: %q", got)
	}
}

func TestBundleRejectsInvalidIndexAndMetadata(t *testing.T) {
	assets, needs, _ := bundleFixture(t, 128, false)
	packCachedChunks(context.Background(), assets)
	b := loadBundle()
	if b == nil {
		t.Fatal("no bundle")
	}
	modified := needs[0]
	modified.Chunk.SizeDecompressed++
	if r, _, ok := b.open(modified); ok {
		r.Close()
		t.Fatal("wrong metadata accepted")
	}
	idx := b.index
	b.file.Close()
	idx.Entries[needs[0].URL] = bundleEntry{Offset: idx.Size + 1, Size: 1}
	data, _ := json.Marshal(idx)
	os.WriteFile(filepath.Join(chunkSpoolDir(), "index.json"), data, 0600)
	if got := loadBundle(); got != nil {
		got.file.Close()
		t.Fatal("out-of-bounds range accepted")
	}
	idx.File = "../resources-escape.pack"
	data, _ = json.Marshal(idx)
	os.WriteFile(filepath.Join(chunkSpoolDir(), "index.json"), data, 0600)
	if got := loadBundle(); got != nil {
		got.file.Close()
		t.Fatal("path traversal accepted")
	}
}

func TestBundleReusesCacheAndDownloadCompletionPackages(t *testing.T) {
	assets, _, _ := bundleFixture(t, 128, true)
	if _, _, err := packCachedChunks(context.Background(), assets); err != nil {
		t.Fatal(err)
	}
	n, _, err := cacheMissingChunks(context.Background(), &http.Client{Timeout: time.Second}, assets)
	if err != nil || n != 128 {
		t.Fatal(n, err)
	} // localhost:1 unavailable: any request would fail.
	if ok, n := cachedAssetsComplete(assets); !ok || n != 128 {
		t.Fatal(ok, n)
	}
}

func TestBundlePublishFailureRetainsAllInputs(t *testing.T) {
	assets, needs, _ := bundleFixture(t, 128, false)
	if err := os.MkdirAll(filepath.Join(chunkSpoolDir(), "index.json"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := packCachedChunks(context.Background(), assets); err == nil {
		t.Fatal("failed publication accepted")
	}
	for _, n := range needs {
		if _, err := os.Stat(looseCandidates(n.URL)[1]); err != nil {
			t.Fatal("input removed before publication")
		}
	}
	packs, _ := filepath.Glob(filepath.Join(chunkSpoolDir(), "resources-*.pack"))
	if len(packs) != 0 {
		t.Fatal("failed publication left orphan pack")
	}
}

func TestBundleInvalidationKeepsOtherRanges(t *testing.T) {
	assets, needs, _ := bundleFixture(t, 128, true)
	packCachedChunks(context.Background(), assets)
	b := loadBundle()
	if b == nil {
		t.Fatal("no bundle")
	}
	b.invalidate(needs[0].URL)
	b.file.Close()
	b = loadBundle()
	if b == nil {
		t.Fatal("other ranges lost")
	}
	defer b.file.Close()
	if b.index.Complete || len(b.index.Entries) != 127 {
		t.Fatal("wrong invalidated index")
	}
	if r, _, ok := b.open(needs[1]); !ok {
		t.Fatal("valid range lost")
	} else {
		r.Close()
	}
}

func TestManifestFastPathRejectsChangedIdentity(t *testing.T) {
	assets, _, _ := bundleFixture(t, 128, false)
	cfg := config{GameID: "nap", Region: "CNREL", Matching: "game", UpdateFrom: "3.3.0", UpdateTo: "3.4.0"}
	ctx := withBundleManifest(context.Background(), cfg, "old", "new")
	if _, _, err := packCachedChunks(ctx, assets); err != nil {
		t.Fatal(err)
	}
	if ok, n := fastBundleStatus(ctx); !ok || n != 128 {
		t.Fatal(ok, n)
	}
	for _, changed := range []config{
		{GameID: "nap", Region: "OSREL", Matching: "game", UpdateFrom: "3.3.0", UpdateTo: "3.4.0"},
		{GameID: "nap", Region: "CNREL", Matching: "game", UpdateFrom: "3.2.0", UpdateTo: "3.4.0"},
		{GameID: "nap", Region: "CNREL", Matching: "game", UpdateFrom: "3.3.0", UpdateTo: "3.5.0"},
	} {
		if ok, _ := fastBundleStatus(withBundleManifest(context.Background(), changed, "old", "new")); ok {
			t.Fatal("wrong task identity accepted")
		}
	}
	if ok, _ := fastBundleStatus(withBundleManifest(context.Background(), cfg, "old", "new-build")); ok {
		t.Fatal("changed build accepted")
	}
}

func TestLegacyPartContinuesInPlace(t *testing.T) {
	t.Setenv("HOYODOWN_SPOOL_DIR", t.TempDir())
	legacy := t.TempDir()
	t.Setenv("HOYODOWN_LEGACY_SPOOL_DIR", legacy)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "bytes=3-" {
			t.Errorf("Range=%q", r.Header.Get("Range"))
		}
		w.Header().Set("Content-Range", "bytes 3-5/6")
		w.WriteHeader(206)
		io.WriteString(w, "def")
	}))
	defer srv.Close()
	path := looseCandidates(srv.URL)[1]
	os.WriteFile(path+".part", []byte("abc"), 0600)
	got, err := spoolChunk(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(got)
	if string(raw) != "abcdef" {
		t.Fatalf("got=%q", raw)
	}
}
