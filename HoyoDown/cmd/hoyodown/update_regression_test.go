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
	"strings"
	"sync"
	"testing"
)

func TestDownloadAssetsCreatesMissingOutputRoot(t *testing.T) {
	t.Setenv("HOYODOWN_SPOOL_DIR", t.TempDir())
	t.Setenv("HOYODOWN_TEMP_UPDATE_DIR", t.TempDir())
	payload := "offline fixture"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, payload)
	}))
	defer srv.Close()
	for _, files := range []int{1, 2} {
		t.Run(fmt.Sprintf("files=%d", files), func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "new", "game")
			assets := make([]asset, 0, files)
			for i := 0; i < files; i++ {
				assets = append(assets, asset{
					Name: fmt.Sprintf("data/%d.bin", i), Size: int64(len(payload)),
					Chunks:     []chunk{cacheOnlyChunk("fixture", payload, -1)},
					ChunksInfo: chunksInfo{BaseURL: srv.URL},
				})
			}
			total := int64(files * len(payload))
			if err := downloadAssets(context.Background(), srv.Client(), assets, output, 2, total, total, true); err != nil {
				t.Fatal(err)
			}
			for _, a := range assets {
				data, err := os.ReadFile(filepath.Join(output, a.Name))
				if err != nil || string(data) != payload {
					t.Fatalf("%s: %q, %v", a.Name, data, err)
				}
			}
		})
	}
}

// All workers begin with the same missing parent, as real parallel downloads do.
func TestWriteAssetsCreateSharedParentConcurrently(t *testing.T) {
	root := t.TempDir()
	start := make(chan struct{})
	errs := make(chan error, 64)
	var workers sync.WaitGroup
	for i := 0; i < cap(errs); i++ {
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			<-start
			errs <- writeAsset(context.Background(), http.DefaultClient,
				asset{Name: fmt.Sprintf("new/shared/data/%d.bin", i)}, root, func(int64) {})
		}(i)
	}
	close(start)
	workers.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
}

// A file whose chunks are all reusable is still not the same file: a reordered or
// truncated chunk list must rebuild instead of being skipped.
func TestUpdateAssetsRebuildsWhenChunksReordered(t *testing.T) {
	oldProto := []protoAsset{{Name: "data/a.bin", Size: 20, Hash: "hash-ab", Chunks: []protoChunk{
		{Name: "A", HashDecompressed: "aa", Offset: 0, SizeDecompressed: 10},
		{Name: "B", HashDecompressed: "bb", Offset: 10, SizeDecompressed: 10},
	}}}
	reordered := []protoAsset{{Name: "data/a.bin", Size: 20, Hash: "hash-ba", Chunks: []protoChunk{
		{Name: "B", HashDecompressed: "bb", Offset: 0, SizeDecompressed: 10},
		{Name: "A", HashDecompressed: "aa", Offset: 10, SizeDecompressed: 10},
	}}}
	shortened := []protoAsset{{Name: "data/a.bin", Size: 10, Hash: "hash-a", Chunks: []protoChunk{
		{Name: "A", HashDecompressed: "aa", Offset: 0, SizeDecompressed: 10},
	}}}
	fresh := []protoAsset{{Name: "data/empty.bin", Size: 0, Hash: "hash-empty"}}
	unchanged := []protoAsset{{Name: "data/a.bin", Size: 20, Hash: "hash-ab", Chunks: []protoChunk{
		{Name: "A", HashDecompressed: "aa", Offset: 0, SizeDecompressed: 10},
		{Name: "B", HashDecompressed: "bb", Offset: 10, SizeDecompressed: 10},
	}}}

	for name, next := range map[string][]protoAsset{"reordered": reordered, "shortened": shortened, "new empty file": fresh} {
		t.Run(name, func(t *testing.T) {
			assets, _, _, err := updateAssets(oldProto, next, chunksInfo{}, chunksInfo{})
			if err != nil {
				t.Fatal(err)
			}
			if len(assets) != 1 || assets[0].Name != next[0].Name {
				t.Fatalf("assets = %+v, want %s rebuilt", assets, next[0].Name)
			}
		})
	}
	t.Run("unchanged file skipped", func(t *testing.T) {
		assets, _, _, err := updateAssets(oldProto, unchanged, chunksInfo{}, chunksInfo{})
		if err != nil {
			t.Fatal(err)
		}
		if len(assets) != 0 {
			t.Fatalf("assets = %+v, want nothing to install", assets)
		}
	})
}

// Chunk hashes come from the manifest itself, so a manifest that fails its own
// published checksum must abort instead of being trusted.
func TestReadManifestProtoRejectsBadChecksum(t *testing.T) {
	payload := []byte{}
	sum := md5.Sum(payload)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()
	good := manifestInfo{BaseURL: srv.URL, ID: "manifest", ChecksumMD5: hex.EncodeToString(sum[:])}
	if _, err := readManifestProto(context.Background(), srv.Client(), good); err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}
	bad := manifestInfo{BaseURL: srv.URL, ID: "manifest", ChecksumMD5: fmt.Sprintf("%032x", 0)}
	_, err := readManifestProto(context.Background(), srv.Client(), bad)
	if err == nil || !strings.Contains(err.Error(), "md5 mismatch") {
		t.Fatalf("manifest with mismatched checksum err = %v, want md5 mismatch", err)
	}
}

// A symlinked parent inside the game directory must fail the write instead of
// redirecting it to a directory outside the install root.
func TestWriteAssetRejectsSymlinkedParent(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	err := writeAsset(context.Background(), http.DefaultClient, asset{Name: "link/evil.bin", Size: 4}, root, func(int64) {})
	if err == nil {
		t.Fatal("write through symlinked parent succeeded")
	}
	if _, statErr := os.Stat(filepath.Join(outside, "evil.bin")); statErr == nil {
		t.Fatal("file was written outside the install root")
	}
}

// Exercise the wrapper's external-temp route and a parent replaced during IO.
func TestWriteAssetExternalTempPublication(t *testing.T) {
	for _, swap := range []bool{false, true} {
		t.Run(fmt.Sprint("replace-parent=", swap), func(t *testing.T) {
			root, outside := t.TempDir(), t.TempDir()
			t.Setenv("HOYODOWN_TEMP_UPDATE_DIR", t.TempDir())
			if err := os.Mkdir(filepath.Join(root, "data"), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "data", "a.bin"), []byte("payload"), 0644); err != nil {
				t.Fatal(err)
			}
			sum := md5.Sum([]byte("payload"))
			a := asset{Name: "data/a.bin", Size: 7, Chunks: []chunk{{OldOffset: 0, SizeDecompressed: 7, HashDecompressed: sum[:]}}}
			err := writeAsset(context.Background(), http.DefaultClient, a, root, func(int64) {
				if swap {
					if err := os.Rename(filepath.Join(root, "data"), filepath.Join(root, "original")); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(outside, filepath.Join(root, "data")); err != nil {
						t.Fatal(err)
					}
				}
			})
			if swap {
				if err == nil {
					t.Fatal("publication through replaced parent succeeded")
				}
				if _, e := os.Stat(filepath.Join(outside, "a.bin")); !os.IsNotExist(e) {
					t.Fatalf("outside file: %v", e)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(filepath.Join(root, "data", "a.bin"))
				if err != nil || string(data) != "payload" {
					t.Fatalf("published %q: %v", data, err)
				}
			}
		})
	}
}
