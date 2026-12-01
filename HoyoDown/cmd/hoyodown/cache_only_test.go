package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func TestCacheOnlyParse(t *testing.T) {
	cfg, err := parseArgs([]string{"update", "GID", "game", "1.0", "2.0", "game-dir", "--region", "CNREL", "--branch", "predownload", "--cache-only", "--dry-run", "--silent"})
	if err != nil || !cfg.CacheOnly || !cfg.DryRun || !cfg.Silent || cfg.UpdateTo != "2.0.0" || cfg.Region != "CNREL" {
		t.Fatalf("parse = %+v, %v", cfg, err)
	}
	for _, args := range [][]string{
		{"update", "GID", "game", "1", "2", "dir", "--cache-only"},
		{"full", "GID", "game", "1", "dir", "--branch", "predownload", "--cache-only"},
	} {
		if _, err := parseArgs(args); err == nil {
			t.Fatalf("accepted invalid combination: %v", args)
		}
	}
}

func cacheOnlySophon(base string) sophonURL {
	r := branchesRoot{Data: branchesData{GameBranches: []branchesGameBranch{{
		Main:        branchesMain{PackageID: "main-package", Password: "main-password", Tag: "1.0.0"},
		PreDownload: branchesMain{PackageID: "pre-package", Password: "pre-password", Tag: "2.0.0"},
	}}}}
	return sophonURL{apiBase: base + "/branches", sophonBase: base + "/build?tag=stale", branch: branchPreDownload, packageID: "pre-package", password: "pre-password", branchBackup: r}
}

func TestCacheOnlyURL(t *testing.T) {
	s := cacheOnlySophon("https://example.test")
	for _, tc := range []struct {
		name, version, branch, tag, pkg string
		target                          bool
	}{
		{"old", "1.0.0", "main", "1.0.0", "main-package", false},
		{"new", "2.0.0", "predownload", "", "pre-package", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := s.buildURL(tc.version, true, tc.target)
			if err != nil {
				t.Fatal(err)
			}
			u, _ := url.Parse(raw)
			q := u.Query()
			if q.Get("branch") != tc.branch || q.Get("tag") != tc.tag || q.Get("package_id") != tc.pkg {
				t.Fatal(q)
			}
			if tc.target && q.Has("tag") {
				t.Fatal("predownload must omit tag")
			}
		})
	}
	if _, err := s.buildURL("3.0.0", true, true); err == nil || !strings.Contains(err.Error(), "advanced") {
		t.Fatalf("mismatch: %v", err)
	}
	s.branch = branchMain
	for _, target := range []bool{false, true} {
		raw, err := s.buildURL("historic", true, target)
		if err != nil {
			t.Fatal(err)
		}
		u, _ := url.Parse(raw)
		if u.Query().Get("tag") != "historic" {
			t.Fatal("main tag behavior changed")
		}
	}
}

func cacheOnlyChunk(name, data string, oldOffset int64) chunk {
	h := md5.Sum([]byte(data))
	return chunk{Name: name, HashDecompressed: h[:], Size: int64(len(data)), SizeDecompressed: int64(len(data)), OldOffset: oldOffset}
}

func TestCacheOnlyMissingReuse(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("HOYODOWN_SPOOL_DIR", cache)
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/new/fresh" {
			t.Errorf("unexpected source: %s", r.URL)
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, "fresh-data")
	}))
	defer srv.Close()
	old := chunksInfo{BaseURL: srv.URL + "/old"}
	fresh := cacheOnlyChunk("fresh", "fresh-data", -1)
	a := asset{Name: "game", ChunksInfo: chunksInfo{BaseURL: srv.URL + "/new/"}, AltChunks: &old, Chunks: []chunk{cacheOnlyChunk("old", "old-data", 0), fresh, fresh}}
	for i := 0; i < 2; i++ {
		n, size, err := cacheMissingChunks(context.Background(), srv.Client(), []asset{a, a})
		if err != nil || n != 1 || size != 10 {
			t.Fatalf("cache: %d, %d, %v", n, size, err)
		}
	}
	if requests != 1 {
		t.Fatalf("requests=%d, want 1", requests)
	}
	// Eventual normal updates use the identical spool URL and do not redownload.
	out, err := os.CreateTemp(t.TempDir(), "normal-output")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if err := streamChunk(context.Background(), srv.Client(), a, fresh, out); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(out.Name())
	if string(data) != "fresh-data" || requests != 1 {
		t.Fatalf("reuse data=%q requests=%d", data, requests)
	}
}

func TestCacheOnlyCorruption(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		compressed bool
	}{
		{"hash", "wrong", false},
		{"short", "ok", false},
		{"long", "ok-data-extra", false},
		{"compressed-hash", "wrong!!", true},
		{"compressed-valid", "ok-data", true},
		{"invalid-zstd", "invalid", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOYODOWN_SPOOL_DIR", t.TempDir())
			payload := []byte(tc.data)
			if tc.compressed && tc.name != "invalid-zstd" {
				enc, err := zstd.NewWriter(nil)
				if err != nil {
					t.Fatal(err)
				}
				payload = enc.EncodeAll(payload, nil)
				enc.Close()
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(payload) }))
			defer srv.Close()
			info := chunksInfo{BaseURL: srv.URL, UseCompression: tc.compressed}
			a := asset{ChunksInfo: info, Chunks: []chunk{cacheOnlyChunk("chunk", "ok-data", -1)}}
			// Preexisting bad entries must fail, be removed, and not be silently repaired.
			path, err := spoolChunk(context.Background(), srv.Client(), srv.URL+"/chunk")
			if err != nil {
				t.Fatal(err)
			}
			_, _, err = cacheMissingChunks(context.Background(), srv.Client(), []asset{a})
			if tc.name == "compressed-valid" {
				if err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(path); err != nil {
					t.Fatal(err)
				}
			} else {
				if err == nil {
					t.Fatal("accepted corrupt cache")
				}
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("corrupt cache retained: %v", err)
				}
			}
		})
	}
}

func TestCacheOnlyHTTPFailure(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("HOYODOWN_SPOOL_DIR", cache)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	a := asset{ChunksInfo: chunksInfo{BaseURL: srv.URL}, Chunks: []chunk{cacheOnlyChunk("chunk", "data", -1)}}
	if _, _, err := cacheMissingChunks(context.Background(), srv.Client(), []asset{a}); err == nil {
		t.Fatal("HTTP failure accepted")
	}
	entries, _ := os.ReadDir(cache)
	if len(entries) != 0 {
		t.Fatalf("HTTP failure left files: %v", entries)
	}
}

// Minimal Sophon protobuf encoding keeps the integration fixtures offline.
func cacheOnlyProtoBytes(field int, value []byte) []byte {
	out := binary.AppendUvarint(nil, uint64(field<<3|2))
	out = binary.AppendUvarint(out, uint64(len(value)))
	return append(out, value...)
}
func cacheOnlyProtoInt(field int, value int64) []byte {
	return binary.AppendUvarint(binary.AppendUvarint(nil, uint64(field<<3)), uint64(value))
}
func cacheOnlyManifest(data string) []byte {
	ch := cacheOnlyChunk("chunk", data, -1)
	var c, a []byte
	c = append(c, cacheOnlyProtoBytes(1, []byte(ch.Name))...)
	c = append(c, cacheOnlyProtoBytes(2, []byte(hex.EncodeToString(ch.HashDecompressed)))...)
	c = append(c, cacheOnlyProtoInt(4, ch.Size)...)
	c = append(c, cacheOnlyProtoInt(5, ch.SizeDecompressed)...)
	a = append(a, cacheOnlyProtoBytes(1, []byte("game.bin"))...)
	a = append(a, cacheOnlyProtoBytes(2, c)...)
	a = append(a, cacheOnlyProtoInt(4, ch.SizeDecompressed)...)
	a = append(a, cacheOnlyProtoBytes(5, []byte("asset-hash"))...)
	return cacheOnlyProtoBytes(1, a)
}

func TestCacheOnlyRunNoGameWrites(t *testing.T) {
	for _, mode := range []int{0, 1, 2} {
		dry := mode == 0
		status := mode == 2
		t.Run(fmt.Sprintf("mode=%d", mode), func(t *testing.T) {
			root := t.TempDir()
			cache := filepath.Join(root, "cache")
			tempUpdate := filepath.Join(root, "temp-update")
			t.Setenv("HOYODOWN_SPOOL_DIR", cache)
			t.Setenv("HOYODOWN_TEMP_UPDATE_DIR", tempUpdate)
			chunkRequests, buildRequests, manifestRequests := 0, 0, 0
			var srv *httptest.Server
			srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/branches":
					_ = json.NewEncoder(w).Encode(cacheOnlySophon(srv.URL).branchBackup)
				case "/build":
					buildRequests++
					id := "old"
					q := r.URL.Query()
					if q.Get("branch") == "predownload" {
						id = "new"
						if q.Has("tag") {
							t.Error("new build has tag")
						}
					} else if q.Get("tag") != "1.0.0" {
						t.Error("old build missing FROM tag")
					}
					_ = json.NewEncoder(w).Encode(buildBranch{Data: buildData{Manifests: []manifestIdentity{{MatchingField: "game", Manifest: fileInfoJSON{ID: id}, ManifestDownload: urlInfoJSON{URLPrefix: srv.URL + "/manifest"}, ChunkDownload: urlInfoJSON{URLPrefix: srv.URL + "/chunks"}}}}})
				case "/manifest/old":
					manifestRequests++
					_, _ = w.Write(cacheOnlyManifest("old-data"))
				case "/manifest/new":
					manifestRequests++
					_, _ = w.Write(cacheOnlyManifest("new-data"))
				case "/chunks/chunk":
					chunkRequests++
					fmt.Fprint(w, "new-data")
				default:
					t.Errorf("unexpected URL %s", r.URL)
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			// Existing game directory/config must be untouched; absent output stays absent.
			game := filepath.Join(root, "game")
			if err := os.Mkdir(game, 0o755); err != nil {
				t.Fatal(err)
			}
			original := []byte("installed-data")
			for _, name := range []string{"game.bin", "config.ini"} {
				if err := os.WriteFile(filepath.Join(game, name), original, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for _, output := range []string{game, filepath.Join(root, "absent-game")} {
				cfg := config{Action: "update", Matching: "game", UpdateFrom: "1.0.0", UpdateTo: "2.0.0", OutputDir: output, Branch: "predownload", CacheOnly: true, CacheStatus: status, DryRun: dry, Silent: true, Handles: 1}
				if err := runWithSophon(context.Background(), cfg, cacheOnlySophon(srv.URL)); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range []string{"game.bin", "config.ini"} {
				data, err := os.ReadFile(filepath.Join(game, name))
				if err != nil || !bytes.Equal(data, original) {
					t.Fatalf("game file changed: %s, %v", name, err)
				}
			}
			entries, _ := os.ReadDir(game)
			if len(entries) != 2 {
				t.Fatalf("game writes: %v", entries)
			}
			for _, path := range []string{filepath.Join(root, "absent-game"), tempUpdate} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("unexpected write %s: %v", path, err)
				}
			}
			if !dry && !status {
				cfg := config{Action: "update", Matching: "game", UpdateFrom: "1.0.0", UpdateTo: "2.0.0", OutputDir: game, Branch: "predownload", CacheOnly: true, CacheStatus: true, Silent: true, Handles: 1}
				if err := runWithSophon(context.Background(), cfg, cacheOnlySophon(srv.URL)); err != nil {
					t.Fatal(err)
				}
				if buildRequests != 4 || manifestRequests != 4 || chunkRequests != 1 {
					t.Fatal("fast cache check fetched manifests or payloads")
				}
			}
			if buildRequests != 4 || manifestRequests != 4 {
				t.Fatalf("manifests not fetched: builds=%d manifests=%d", buildRequests, manifestRequests)
			}
			if dry || status {
				if chunkRequests != 0 {
					t.Fatal("dry-run downloaded chunk")
				}
				if _, err := os.Stat(cache); !os.IsNotExist(err) {
					t.Fatal("dry-run wrote cache")
				}
			} else if chunkRequests != 1 {
				t.Fatalf("chunk requests=%d, want cached reuse", chunkRequests)
			}
		})
	}
}
