package main

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCacheStatusReadOnly(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOYODOWN_SPOOL_DIR", root)
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		fmt.Fprint(w, "payload")
	}))
	defer server.Close()
	hash := md5.Sum([]byte("payload"))
	ch := chunk{Name: "new", SizeDecompressed: 7, HashDecompressed: hash[:], OldOffset: -1}
	a := asset{Name: "game", ChunksInfo: chunksInfo{BaseURL: server.URL}, Chunks: []chunk{ch}}
	if ok, _ := cachedAssetsComplete([]asset{a}); ok {
		t.Fatal("missing cache marked complete")
	}
	if _, _, err := cacheMissingChunks(context.Background(), server.Client(), []asset{a}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if ok, count := cachedAssetsComplete([]asset{a, a}); !ok || count != 1 {
			t.Fatalf("complete=%v count=%d", ok, count)
		}
	}
	sum := md5.Sum([]byte(server.URL + "/new"))
	path := filepath.Join(root, hex.EncodeToString(sum[:])+".chunk")
	if err := os.WriteFile(path, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if ok, _ := cachedAssetsComplete([]asset{a}); ok {
		t.Fatal("corruption marked complete")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "bad" {
		t.Fatal("status query changed cache")
	}
	if requests != 1 {
		t.Fatalf("status downloaded payload, requests=%d", requests)
	}
	cfg, err := parseArgs([]string{"update", "GID", "game", "1.0", "2.0", "game-dir", "--branch", "predownload", "--cache-status", "--silent"})
	if err != nil || !cfg.CacheStatus || !cfg.CacheOnly {
		t.Fatalf("%+v %v", cfg, err)
	}
}
