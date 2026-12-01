package main

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestFullResourceCacheAllCategoriesNoInstall(t *testing.T) {
	for _, branch := range []string{"main", "predownload"} {
		t.Run(branch, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("HOYODOWN_SPOOL_DIR", filepath.Join(root, "cache"))
			target := filepath.Join(root, "not-installed")
			requests := map[string]int{}
			var srv *httptest.Server
			srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests[r.URL.Path]++
				switch r.URL.Path {
				case "/branches":
					backup := cacheOnlySophon(srv.URL).branchBackup
					backup.Data.GameBranches[0].Main.Tag = "1.0.0"
					json.NewEncoder(w).Encode(backup)
				case "/build":
					var manifests []manifestIdentity
					for _, cat := range []string{"game", "zh-cn", "en-us", "ja-jp", "ko-kr"} {
						manifests = append(manifests, manifestIdentity{MatchingField: cat, Manifest: fileInfoJSON{ID: cat}, ManifestDownload: urlInfoJSON{URLPrefix: srv.URL + "/manifest"}, ChunkDownload: urlInfoJSON{URLPrefix: srv.URL + "/chunks"}})
					}
					json.NewEncoder(w).Encode(buildBranch{Data: buildData{Manifests: manifests}})
				case "/manifest/game", "/manifest/zh-cn", "/manifest/en-us", "/manifest/ja-jp", "/manifest/ko-kr":
					w.Write(cacheOnlyManifest("payload"))
				case "/chunks/chunk":
					fmt.Fprint(w, "payload")
				default:
					t.Errorf("unexpected resource %s", r.URL)
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			cfg := config{Action: "full", GameID: "fixture", Matching: "all", UpdateFrom: "1.0.0", OutputDir: target, Branch: branch, CacheOnly: true, DryRun: true, Silent: true, Handles: 1}
			if branch == "predownload" {
				cfg.UpdateFrom = "2.0.0"
			}
			for i := 0; i < 3; i++ {
				cfg.DryRun = i == 0
				cfg.CacheStatus = i == 2
				sophon := cacheOnlySophon(srv.URL)
				if branch == "main" {
					sophon.branch = branchMain
				}
				if err := runWithSophon(context.Background(), cfg, sophon); err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(target); !os.IsNotExist(err) {
					t.Fatal("resource caching created installation target")
				}
				if i == 0 && requests["/chunks/chunk"] != 0 {
					t.Fatal("precheck downloaded payload")
				}
			}
			if requests["/chunks/chunk"] != 1 {
				t.Fatal("shared category chunk downloaded multiple times")
			}
			if requests["/build"] != 2 {
				t.Fatal("fast full cache status fetched manifests")
			}
			b := loadBundle()
			if b == nil || !b.index.Complete {
				t.Fatal("full cache not packaged")
			}
			b.file.Close()
			cfg.CacheStatus = false
			cfg.UpdateFrom = "9.9.9"
			if err := runWithSophon(context.Background(), cfg, cacheOnlySophon(srv.URL)); err == nil {
				t.Fatal("advanced branch bypassed pinned target")
			}
		})
	}
}

func TestFullCacheRequiresBaseCategoryAndValidCategoryMetadata(t *testing.T) {
	for _, mode := range []string{"no-game", "duplicate", "bad-hash", "empty"} {
		t.Run(mode, func(t *testing.T) {
			var srv *httptest.Server
			srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/build" {
					m := manifestIdentity{MatchingField: "game", Manifest: fileInfoJSON{ID: "m"}, ManifestDownload: urlInfoJSON{URLPrefix: srv.URL}, ChunkDownload: urlInfoJSON{URLPrefix: srv.URL}}
					manifests := []manifestIdentity{m}
					switch mode {
					case "no-game":
						manifests[0].MatchingField = "zh-cn"
					case "duplicate":
						manifests = append(manifests, m)
					case "bad-hash":
						sum := md5.Sum([]byte("other"))
						manifests[0].Manifest.Checksum = hex.EncodeToString(sum[:])
					case "empty":
						manifests = nil
					}
					json.NewEncoder(w).Encode(buildBranch{Data: buildData{Manifests: manifests}})
				} else {
					w.Write(cacheOnlyManifest("payload"))
				}
			}))
			defer srv.Close()
			if _, _, _, err := getAllCacheAssets(context.Background(), srv.Client(), srv.URL+"/build"); err == nil {
				t.Fatal("invalid complete resource list accepted")
			}
		})
	}
}
