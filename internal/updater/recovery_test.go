package updater

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
)

func TestLegacyInstallJournalRecovery(t *testing.T) {
	for _, stage := range []string{"empty-job", "payload", "spool", "partial-spool", "stale-temp", "extra-file", "published", "registered-before-receipt", "foreign-target", "removed-empty", "replaced-parent", "replaced-job", "replaced-payload", "changed-registration"} {
		t.Run(stage, func(t *testing.T) {
			e := setup(t)
			root := e.Config.Root
			data := []byte("offline complete existing payload")
			var downloads atomic.Int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				downloads.Add(1)
				if stage != "partial-spool" {
					http.NotFound(w, r)
					return
				}
				if r.Header.Get("Range") != "bytes=5-" {
					t.Errorf("missing old spool resume: %s", r.Header.Get("Range"))
				}
				w.Header().Set("Content-Range", fmt.Sprintf("bytes 5-%d/%d", len(data)-1, len(data)))
				w.WriteHeader(206)
				w.Write(data[5:])
			}))
			defer server.Close()
			id := uuid()
			target := filepath.Join(root, "PetitPlanet Game")
			job := filepath.Join(root, ".hoyo-install-"+id)
			url := server.URL + "/never-request"
			pid, err := identity(root)
			must(t, err)
			snapshot := map[string]any{"code": "hyg", "dir": nil, "config": nil}
			plan := map[string]any{"schema_version": 1, "plan_id": id, "code": "hyg", "region": "cn", "version": "1.0.0", "build_id": "fixture", "categories": []string{"game"}, "assets": []any{map[string]any{"path": "PetitPlanet.exe", "size": len(data), "md5": md5sum(data), "chunks": []any{map[string]any{"url": url, "size": len(data), "compressed_size": len(data), "offset": 0, "encoding": "raw", "md5": md5sum(data)}}}}, "target": map[string]any{"absolute": target, "parent": root, "leaf": "PetitPlanet Game", "parent_identity": pid, "initial_identity": nil}, "registration_snapshot": snapshot}
			if stage == "removed-empty" {
				must(t, os.Mkdir(target, 0755))
				tid, err := identity(target)
				must(t, err)
				obj(plan["target"])["initial_identity"] = tid
				must(t, os.Remove(target))
			}
			digest, err := digestPlan(plan)
			must(t, err)
			plan["plan_digest"] = digest
			j := map[string]any{"state": "verifying"}
			must(t, os.Mkdir(job, 0755))
			if stage != "empty-job" {
				must(t, os.Mkdir(filepath.Join(job, "payload"), 0755))
				putFile(t, filepath.Join(job, "payload/PetitPlanet.exe"), data)
				putFile(t, filepath.Join(job, "payload/config.ini"), []byte("[General]\ngame_version=1.0.0\n"))
				j["job_identity"], err = identity(job)
				must(t, err)
				j["payload_identity"], err = identity(filepath.Join(job, "payload"))
				must(t, err)
			}
			stale := ".hoyo-" + uuid()
			if stage == "stale-temp" {
				putFile(t, filepath.Join(job, "payload", stale), []byte("crashed"))
			}
			if stage == "extra-file" {
				putFile(t, filepath.Join(job, "payload/unknown.exe"), []byte("preserve"))
			}
			if stage == "spool" || stage == "partial-spool" {
				must(t, os.Remove(filepath.Join(job, "payload/PetitPlanet.exe")))
				name := sha256sum([]byte(url+":"+md5sum(data))) + ".chunk"
				b := data
				if stage == "partial-spool" {
					name += ".partial"
					b = data[:5]
				}
				putFile(t, filepath.Join(job, "spool", name), b)
			}
			if stage == "published" || stage == "registered-before-receipt" {
				must(t, os.Rename(filepath.Join(job, "payload"), target))
				j["state"] = "publishing"
			}
			if stage == "registered-before-receipt" {
				must(t, e.Config.Register("hyg", target))
			}
			if stage == "foreign-target" {
				putFile(t, filepath.Join(target, "keep"), []byte("untouched"))
			}
			if stage == "replaced-parent" {
				obj(plan["target"])["parent_identity"] = []uint64{0, 0}
				digest, err = digestPlan(plan)
				must(t, err)
				plan["plan_digest"] = digest
			}
			if stage == "replaced-job" {
				j["job_identity"] = []uint64{0, 0}
			}
			if stage == "replaced-payload" {
				j["payload_identity"] = []uint64{0, 0}
			}
			if stage == "changed-registration" {
				entries, err := e.Config.Entries()
				must(t, err)
				entries[0]["dir"] = "elsewhere"
				must(t, atomicJSON(e.Config.GamesFile, entries))
			}
			must(t, atomicJSON(filepath.Join(e.jobs(), id+".json"), map[string]any{"plan": plan, "journal": j}))
			err = e.Run(context.Background(), Command{Operation: "install-retry", Code: "hyg", PlanID: id, PlanDigest: digest}, nil)
			switch stage {
			case "empty-job":
				if err == nil || !exists(filepath.Join(job, "identity.json")) {
					t.Fatal("empty job not retryable", err)
				}
			case "extra-file", "foreign-target", "removed-empty", "replaced-parent", "replaced-job", "replaced-payload", "changed-registration":
				if err == nil {
					t.Fatal("accepted foreign state")
				}
				if stage == "extra-file" && !exists(filepath.Join(job, "payload/unknown.exe")) {
					t.Fatal("deleted extra file")
				}
				if stage == "foreign-target" {
					b, err := os.ReadFile(filepath.Join(target, "keep"))
					must(t, err)
					if string(b) != "untouched" {
						t.Fatal("overwrote target")
					}
				}
			default:
				must(t, err)
				b, err := os.ReadFile(filepath.Join(target, "PetitPlanet.exe"))
				must(t, err)
				if !bytes.Equal(b, data) {
					t.Fatal("payload changed")
				}
				dir, err := e.Config.Directory("hyg")
				must(t, err)
				if dir != target || exists(filepath.Join(target, stale)) {
					t.Fatal("registration/temp cleanup")
				}
				reopened, err := New(root)
				must(t, err)
				if last(run(t, reopened, "install-status")).State != "registered" {
					t.Fatal("status lost")
				}
				run(t, reopened, "install-retry", func(c *Command) { c.PlanID = id; c.PlanDigest = digest })
			}
			if stage != "empty-job" && stage != "partial-spool" && downloads.Load() != 0 {
				t.Fatal("offline recovery accessed network")
			}
			if stage == "partial-spool" && downloads.Load() != 1 {
				t.Fatal("spool not resumed")
			}
		})
	}
}
func indexFor(t *testing.T, scope string, ch Chunk, data []byte, hashed bool) CacheIndex {
	t.Helper()
	name := "resources-fixture.pack"
	putFile(t, filepath.Join(scope, name), data)
	m, err := os.Stat(filepath.Join(scope, name))
	must(t, err)
	s := m.Sys().(*syscall.Stat_t)
	key := ch.URL
	if hashed {
		key = cacheKey(ch.URL)
	}
	i := CacheIndex{Schema: 1, Game: "hyg", Region: "CNREL", Version: "1.0.0", File: name, Complete: true, Size: uint64(m.Size()), MtimeNS: s.Mtim.Sec*1e9 + s.Mtim.Nsec, CtimeNS: s.Ctim.Sec*1e9 + s.Ctim.Nsec, Inode: s.Ino, Entries: map[string]CacheEntry{key: {Size: uint64(len(data)), DecodedSize: ch.Size, MD5: ch.MD5, Compressed: ch.Compressed}}}
	must(t, atomicJSON(filepath.Join(scope, "index.json"), i))
	return i
}
func TestExistingPackLooseAndLegacyPartialCaches(t *testing.T) {
	e := setup(t)
	data := []byte("old Go bundle data")
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Range") == "bytes=5-" {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes 5-%d/%d", len(data)-1, len(data)))
			w.WriteHeader(206)
			w.Write(data[5:])
			return
		}
		w.Write(data)
	}))
	defer server.Close()
	content := synthetic(server.URL, data)
	ch := content.Assets[0].Chunks[0]
	c, err := newCache(context.Background(), e.Config, e.Catalog, content, func(Event) {})
	must(t, err)
	for _, hashed := range []bool{false, true} {
		indexFor(t, c.scope, ch, data, hashed)
		if !c.fastCompleteFor("hyg", "1.0.0", "CNREL", "") {
			t.Fatal("pack not trusted")
		}
		b, err := c.fetch(ch)
		must(t, err)
		if !bytes.Equal(b, data) || requests.Load() != 0 {
			t.Fatal("bundle missed")
		}
		putFile(t, filepath.Join(c.scope, "resources-fixture.pack"), bytes.Repeat([]byte("!"), len(data)))
		if c.fastCompleteFor("hyg", "1.0.0", "CNREL", "") {
			t.Fatal("modified pack trusted")
		}
		b, err = c.local(ch)
		must(t, err)
		if b != nil {
			t.Fatal("corrupt pack accepted")
		}
		must(t, os.Remove(filepath.Join(c.scope, "resources-fixture.pack")))
		b, err = c.local(ch)
		must(t, err)
		if b != nil {
			t.Fatal("missing pack accepted")
		}
	}
	full := filepath.Join(c.scope, "full")
	i := indexFor(t, full, ch, data, false)
	i.From = "0.9.0"
	must(t, atomicJSON(filepath.Join(full, "index.json"), i))
	if c.fastCompleteFor("hyg", "1.0.0", "CNREL", "0.9.0") {
		t.Fatal("delta full bundle trusted")
	}
	i.From = ""
	must(t, atomicJSON(filepath.Join(full, "index.json"), i))
	if !c.fastCompleteFor("hyg", "1.0.0", "CNREL", "") {
		t.Fatal("full pack missed")
	}
	must(t, os.Remove(filepath.Join(full, i.File)))
	putFile(t, filepath.Join(full, cacheKey(ch.URL)), data)
	_, err = c.fetch(ch)
	must(t, err)
	must(t, os.Remove(filepath.Join(full, cacheKey(ch.URL))))
	for _, base := range []string{full, c.legacy} {
		ch.URL = server.URL + "/" + filepath.Base(base)
		old := filepath.Join(base, cacheKey(ch.URL)+".part")
		putFile(t, old, data[:5])
		_, err = c.fetch(ch)
		must(t, err)
		b, err := os.ReadFile(old)
		must(t, err)
		if !bytes.Equal(b, data[:5]) {
			t.Fatal("legacy prefix changed")
		}
	}
	if requests.Load() != 2 {
		t.Fatal("legacy resume requests", requests.Load())
	}
	ch.URL = server.URL + "/install-spool"
	c.installSpool = filepath.Join(e.Config.Root, "old-spool")
	putFile(t, filepath.Join(c.installSpool, sha256sum([]byte(ch.URL+":"+ch.MD5))+".chunk"), data)
	_, err = c.fetch(ch)
	must(t, err)
	if requests.Load() != 2 {
		t.Fatal("complete install spool missed")
	}
}
func TestPackCreationRoundTripAndCancellation(t *testing.T) {
	e := setup(t)
	content := synthetic("http://127.0.0.1:9", []byte("data"))
	c, err := newCache(context.Background(), e.Config, e.Catalog, content, func(Event) {})
	must(t, err)
	all := []Chunk{}
	for i := 0; i < 128; i++ {
		ch := content.Assets[0].Chunks[0]
		ch.URL = fmt.Sprintf("http://127.0.0.1:9/%d", i)
		all = append(all, ch)
		putFile(t, filepath.Join(c.scope, cacheKey(ch.URL)), []byte("data"))
	}
	must(t, c.pack(all, "hyg", "1.0.0", "CNREL", "0.9.0"))
	if !c.fastCompleteFor("hyg", "1.0.0", "CNREL", "0.9.0") || c.fastCompleteFor("hyg", "1.0.0", "CNREL", "0.8.0") {
		t.Fatal("from constraint")
	}
	i := readIndex(c.scope)
	if i == nil || len(i.Entries) != 128 {
		t.Fatal("index")
	}
	for _, ch := range all {
		if exists(filepath.Join(c.scope, cacheKey(ch.URL))) {
			t.Fatal("loose retained")
		}
		b, err := c.fetch(ch)
		must(t, err)
		if string(b) != "data" {
			t.Fatal("packed bytes")
		}
	}
	old := i.File
	must(t, c.pack(all, "hyg", "1.0.0", "CNREL", "0.9.0"))
	if readIndex(c.scope).File != old {
		t.Fatal("unnecessary repack")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c.ctx = ctx
	if _, err = c.fetch(all[0]); err == nil {
		t.Fatal("cancel ignored")
	}
	if err = c.pack(all, "hyg", "1.0.0", "CNREL", ""); err == nil {
		t.Fatal("pack cancellation ignored")
	}
}
func TestOfficialMetadataSnapshot(t *testing.T) {
	e := setup(t)
	fixture := "../../hoyo-center-core/tests/fixtures/hyg-cn-1.0.0"
	var build, branches map[string]any
	must(t, readJSON(filepath.Join(fixture, "build.json"), &build))
	must(t, readJSON(filepath.Join(fixture, "branches.json"), &branches))
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hyp/hyp-connect/api/getGames":
			mustJSON(w, map[string]any{"data": map[string]any{"games": []any{map[string]any{"id": "ERYDdvf0w8", "biz": "hyg_cn"}}}})
		case "/hyp/hyp-connect/api/getGameBranches":
			mustJSON(w, branches)
		case "/downloader/sophon_chunk/api/getBuild":
			mustJSON(w, build)
		default:
			if strings.HasPrefix(r.URL.Path, "/manifests/") {
				b, err := os.ReadFile(filepath.Join(fixture, strings.TrimPrefix(r.URL.Path, "/manifests/")+".zst"))
				if err != nil {
					t.Error(err)
					http.NotFound(w, r)
					return
				}
				w.Write(b)
				return
			}
			t.Errorf("unexpected snapshot request %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	for _, v := range arr(obj(build["data"])["manifests"]) {
		m := obj(v)
		obj(m["manifest_download"])["url_prefix"] = server.URL + "/manifests"
		obj(m["manifest"])["id"] = str(m["matching_field"])
		obj(m["chunk_download"])["url_prefix"] = server.URL + "/chunks"
	}
	e.Catalog.API = server.URL
	e.Catalog.Sophon = server.URL
	e.Catalog.Client = server.Client()
	c, err := e.Catalog.Content(context.Background(), "hyg", "", false)
	must(t, err)
	counts := map[string]int{}
	sizes := map[string]uint64{}
	for _, a := range c.Assets {
		counts[a.Category]++
		sizes[a.Category] += a.Size
	}
	for cat, want := range map[string]int{"game": 2244, "zh-cn": 14, "en-us": 15, "ja-jp": 20, "ko-kr": 17} {
		if counts[cat] != want {
			t.Fatalf("%s assets %d want %d", cat, counts[cat], want)
		}
	}
	if sizes["game"] != number(obj(obj(arr(obj(build["data"])["manifests"])[0])["stats"])["uncompressed_size"]) {
		t.Fatal("wrong installed size", sizes)
	}
	var peak uint64
	var largest uint64
	for _, a := range c.Assets {
		peak += a.Size
		if a.Size > largest {
			largest = a.Size
		}
	}
	peak += amount(chunks(c)) + largest + 128*1024*1024
	available, err := freeSpace(e.Config.Root)
	must(t, err)
	target := filepath.Join(e.Config.Root, "game")
	var events []Event
	err = e.Run(context.Background(), Command{Operation: "install-preview", Code: "hyg", Path: target}, func(v Event) { events = append(events, v) })
	if available < peak {
		if err == nil || !strings.Contains(err.Error(), "空间不足") {
			t.Fatalf("space check: %v", err)
		}
	} else {
		must(t, err)
		if last(events).Version != "1.0.0" {
			t.Fatal("snapshot preview")
		}
	}
	if exists(target) {
		t.Fatal("preview modified target")
	}
}
func TestPlanDigestMatchesRustValueOrder(t *testing.T) {
	p := map[string]any{"content": Content{Code: "hyg", Assets: []Asset{{Name: "<&>", Size: 18446744073709551615}}, Categories: []string{}, PreviousAssets: []Asset{}}, "schema_version": 2}
	digest, err := digestPlan(p)
	must(t, err)
	b, err := canonicalJSON(p)
	must(t, err)
	if strings.Index(string(b), `"assets"`) > strings.Index(string(b), `"branch"`) {
		t.Fatal("not sorted")
	}
	var decoded map[string]any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	must(t, dec.Decode(&decoded))
	other, err := digestPlan(decoded)
	must(t, err)
	if digest != other || !bytes.Contains(b, []byte("18446744073709551615")) || !bytes.Contains(b, []byte("<&>")) {
		t.Fatal("plan digest roundtrip")
	}
}
