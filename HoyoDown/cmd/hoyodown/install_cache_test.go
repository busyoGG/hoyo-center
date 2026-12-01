package main

import (
	"context"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func TestInstallReusesPredownloadBundleWithoutPayloadRequests(t *testing.T) {
	for _, game := range []string{"hk4e", "hyg"} {
		for _, compressed := range []bool{false, true} {
			for _, packed := range []bool{false, true} {
				name := game + "-raw"
				if compressed {
					name = game + "-zstd"
				}
				if packed {
					name += "-packed"
				} else {
					name += "-loose"
				}
				t.Run(name, func(t *testing.T) {
					p, srv, calls := installFixture(t)
					if game == "hyg" {
						p = installAsHyg(p)
					}
					root := t.TempDir()
					t.Setenv("HOYODOWN_INSTALL_CACHE_ROOT", root)
					t.Setenv("HOYODOWN_SPOOL_DIR", root)
					t.Setenv("HOYODOWN_LEGACY_SPOOL_DIR", "")
					ch := p.Assets[0].Chunks[0]
					raw := []byte("synthetic local payload")
					if compressed {
						enc, _ := zstd.NewWriter(nil)
						raw = enc.EncodeAll(raw, nil)
						enc.Close()
						p.Assets[0].Chunks[0].Encoding = "zstd"
						p.Assets[0].Chunks[0].CompressedSize = int64(len(raw))
					}
					os.WriteFile(filepath.Join(root, urlSpoolBase(ch.URL)), raw, 0600)
					if packed {
						hash, _ := hex.DecodeString(ch.MD5)
						assets := []asset{{Name: "data/file", ChunksInfo: chunksInfo{BaseURL: srv.URL, UseCompression: compressed}, Chunks: []chunk{{Name: "chunk", OldOffset: -1, SizeDecompressed: ch.Size, HashDecompressed: hash}}}}
						if ok, _, err := packCachedChunks(context.Background(), assets); err != nil || !ok {
							t.Fatal(ok, err)
						}
					}
					payload, scratch, spool := installTestRoots(t)
					if _, err := installFetch(context.Background(), installClient(), p, strings.Repeat("a", 64), payload, scratch, spool); err != nil {
						t.Fatal(err)
					}
					if *calls != 0 {
						t.Fatal("installation re-downloaded cached payload", *calls)
					}
					if _, err := installVerify(p, "digest", payload); err != nil {
						t.Fatal(err)
					}
					if packed {
						if b := readBundleAt(root, false); b == nil {
							t.Fatal("installation modified source pack")
						} else {
							b.file.Close()
						}
					}
				})
			}
		}
	}

}
func TestInstallBadCachedChunkFallsBackAndNeverPublishesCorruptBytes(t *testing.T) {
	p, _, calls := installFixture(t)
	root := t.TempDir()
	t.Setenv("HOYODOWN_INSTALL_CACHE_ROOT", root)
	t.Setenv("HOYODOWN_LEGACY_SPOOL_DIR", "")
	ch := p.Assets[0].Chunks[0]
	path := filepath.Join(root, urlSpoolBase(ch.URL))
	bad := strings.Repeat("X", int(ch.CompressedSize))
	os.WriteFile(path, []byte(bad), 0600)
	payload, scratch, spool := installTestRoots(t)
	if _, err := installFetch(context.Background(), installClient(), p, strings.Repeat("a", 64), payload, scratch, spool); err != nil {
		t.Fatal(err)
	}
	if *calls != 1 {
		t.Fatal("missing fallback request", *calls)
	}
	if got, _ := os.ReadFile(filepath.Join(payload.Name(), "data/file")); string(got) != "synthetic local payload" {
		t.Fatal("bad cache published")
	}
	if got, _ := os.ReadFile(path); string(got) != bad {
		t.Fatal("read-only input cache modified")
	}
}

func TestInstallCacheDoesNotAcceptWrongMetadata(t *testing.T) {
	p, srv, _ := installFixture(t)
	root := t.TempDir()
	t.Setenv("HOYODOWN_INSTALL_CACHE_ROOT", root)
	t.Setenv("HOYODOWN_SPOOL_DIR", root)
	t.Setenv("HOYODOWN_LEGACY_SPOOL_DIR", "")
	ch := p.Assets[0].Chunks[0]
	os.WriteFile(filepath.Join(root, urlSpoolBase(ch.URL)), []byte("synthetic local payload"), 0600)
	hash, _ := hex.DecodeString(ch.MD5)
	packCachedChunks(context.Background(), []asset{{ChunksInfo: chunksInfo{BaseURL: srv.URL}, Chunks: []chunk{{Name: "chunk", OldOffset: -1, SizeDecompressed: ch.Size, HashDecompressed: hash}}}})
	ctx, close := withInstallSourceCache(context.Background())
	defer close()
	cache := ctx.Value(installCacheKey{}).(*installSourceCache)
	ch.MD5 = strings.Repeat("a", 32)
	if r, ok := cache.open(ch); ok {
		r.Close()
		t.Fatal("wrong hash accepted")
	}
}
