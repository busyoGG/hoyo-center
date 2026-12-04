package updater

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func putFile(t *testing.T, p string, b []byte) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(p), 0755))
	must(t, os.WriteFile(p, b, 0644))
}
func setup(t *testing.T) *Engine {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	must(t, atomicJSON(filepath.Join(root, "config.json"), map[string]any{"cacheDir": "cache"}))
	must(t, atomicJSON(filepath.Join(root, "games.json"), []any{map[string]any{"code": "hyg", "name": "星布谷地", "dir": nil, "config": nil, "custom": "keep"}}))
	e, err := New(root)
	must(t, err)
	return e
}
func run(t *testing.T, e *Engine, op string, adjust ...func(*Command)) []Event {
	t.Helper()
	cmd := Command{Operation: op, Code: "hyg"}
	for _, f := range adjust {
		f(&cmd)
	}
	var events []Event
	must(t, e.Run(context.Background(), cmd, func(v Event) { events = append(events, v) }))
	return events
}
func last(events []Event) Event { return events[len(events)-1] }
func synthetic(base string, data []byte) Content {
	return Content{Code: "hyg", Version: "1.0.0", Branch: "main", BuildID: "fixture", Categories: []string{"game"}, PreviousAssets: []Asset{}, Assets: []Asset{{Name: "PetitPlanet.exe", MD5: md5sum(data), Size: uint64(len(data)), Category: "game", Chunks: []Chunk{{Name: "payload", MD5: md5sum(data), Size: uint64(len(data)), CompressedSize: uint64(len(data)), URL: base + "/chunks/payload"}}}}}
}
func pbVar(tag int, v uint64) []byte {
	b := binary.AppendUvarint(nil, uint64(tag<<3))
	return binary.AppendUvarint(b, v)
}
func pbBytes(tag int, b []byte) []byte {
	out := binary.AppendUvarint(nil, uint64(tag<<3|2))
	out = binary.AppendUvarint(out, uint64(len(b)))
	return append(out, b...)
}

// A valid zstd frame with one raw block, used only to exercise compression paths.
func rawZstd(b []byte) []byte {
	out := []byte{0x28, 0xb5, 0x2f, 0xfd, 0xa0}
	out = binary.LittleEndian.AppendUint32(out, uint32(len(b)))
	n := uint32(len(b))<<3 | 1
	out = append(out, byte(n), byte(n>>8), byte(n>>16))
	return append(out, b...)
}
func encodeManifest(assets []Asset, compressedSize uint64) []byte {
	var out []byte
	for _, a := range assets {
		b := pbBytes(1, []byte(a.Name))
		for _, ch := range a.Chunks {
			c := pbBytes(1, []byte(ch.Name))
			c = append(c, pbBytes(2, []byte(ch.MD5))...)
			c = append(c, pbVar(3, ch.Offset)...)
			c = append(c, pbVar(4, compressedSize)...)
			c = append(c, pbVar(5, ch.Size)...)
			b = append(b, pbBytes(2, c)...)
		}
		if a.Directory {
			b = append(b, pbVar(3, 1)...)
		}
		b = append(b, pbVar(4, a.Size)...)
		b = append(b, pbBytes(5, []byte(a.MD5))...)
		out = append(out, pbBytes(1, b)...)
	}
	return out
}

type officialServer struct {
	server           *httptest.Server
	requests         atomic.Int64
	mu               sync.Mutex
	main, pre, build string
	categories       []string
	data, manifest   []byte
}

func official(t *testing.T, e *Engine, data []byte) *officialServer {
	t.Helper()
	s := &officialServer{main: "1.0.0", build: "MGbZdCUERe2N", categories: []string{"game", "zh-cn", "en-us", "ja-jp", "ko-kr"}, data: rawZstd(data)}
	c := synthetic("", data)
	for _, name := range []string{"GameAssembly.dll", "UnityPlayer.dll", "PetitPlanet_Data/globalgamemanagers", "PetitPlanet_Data/boot.config"} {
		a := c.Assets[0]
		a.Name = name
		c.Assets = append(c.Assets, a)
	}
	s.manifest = encodeManifest(c.Assets, uint64(len(s.data)))
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		reply := func(v any) { mustJSON(w, v) }
		switch r.URL.Path {
		case "/hyp/hyp-connect/api/getGames":
			reply(map[string]any{"data": map[string]any{"games": []any{map[string]any{"id": "fixture", "biz": "hyg_cn"}}}})
		case "/hyp/hyp-connect/api/getGameBranches":
			var pre any
			if s.pre != "" {
				pre = map[string]any{"tag": s.pre, "package_id": "fixture"}
			}
			reply(map[string]any{"data": map[string]any{"game_branches": []any{map[string]any{"game": map[string]any{"id": "fixture"}, "main": map[string]any{"tag": s.main, "package_id": "fixture"}, "pre_download": pre}}}})
		case "/downloader/sophon_chunk/api/getBuild":
			ms := []any{}
			for _, category := range s.categories {
				ms = append(ms, map[string]any{"matching_field": category, "manifest": map[string]any{"id": "main", "checksum": md5sum(s.manifest)}, "manifest_download": map[string]any{"url_prefix": s.server.URL + "/manifests", "compression": 1, "encryption": 0}, "chunk_download": map[string]any{"url_prefix": s.server.URL + "/chunks", "compression": "1", "encryption": "0"}})
			}
			reply(map[string]any{"data": map[string]any{"tag": r.URL.Query().Get("tag"), "build_id": s.build, "manifests": ms}})
		case "/manifests/main":
			w.Write(rawZstd(s.manifest))
		case "/chunks/payload":
			s.requests.Add(1)
			w.Write(s.data)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.server.Close)
	e.Catalog.API = s.server.URL
	e.Catalog.Sophon = s.server.URL
	e.Catalog.Client = s.server.Client()
	return s
}
func mustJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func TestOfficialPredownloadInstallRepairUpdate(t *testing.T) {
	e := setup(t)
	data := []byte("a complete synthetic executable")
	s := official(t, e, data)
	if !last(run(t, e, "availability")).Predownload.Available {
		t.Fatal("no predownload")
	}
	run(t, e, "precheck")
	run(t, e, "predownload")
	if s.requests.Load() != 1 {
		t.Fatal("duplicate transfer")
	}
	av := last(run(t, e, "availability"))
	if av.Predownload.Available || av.Predownload.CacheComplete == nil || !*av.Predownload.CacheComplete {
		t.Fatal("loose cache not recognized")
	}
	targetEvent := last(run(t, e, "set-path", func(c *Command) { c.Path = e.Config.Root }))
	if targetEvent.Kind != "install_target" || exists(targetEvent.Target) {
		t.Fatal(targetEvent)
	}
	for _, bad := range []string{"build", "categories", "version"} {
		s.mu.Lock()
		oldBuild, oldMain, oldCategories := s.build, s.main, s.categories
		switch bad {
		case "build":
			s.build = "wrong"
		case "version":
			s.main = "9.9.9"
		case "categories":
			s.categories = []string{"game"}
		}
		s.mu.Unlock()
		err := e.Run(context.Background(), Command{Operation: "install-preview", Code: "hyg", Path: filepath.Join(e.Config.Root, "invalid")}, nil)
		if err == nil {
			t.Fatalf("accepted invalid %s", bad)
		}
		s.mu.Lock()
		s.build, s.main, s.categories = oldBuild, oldMain, oldCategories
		s.mu.Unlock()
	}
	p := last(run(t, e, "install-preview", func(c *Command) { c.Path = targetEvent.Target }))
	confirm := func(c *Command) { c.PlanID = p.PlanID; c.PlanDigest = p.PlanDigest }
	if exists(p.Target) {
		t.Fatal("preview created target")
	}
	if last(run(t, e, "install-status")).State != "planned" {
		t.Fatal("status")
	}
	bad := Command{Operation: "install-apply", Code: "hyg", PlanID: p.PlanID, PlanDigest: "wrong"}
	if e.Run(context.Background(), bad, nil) == nil {
		t.Fatal("digest not checked")
	}
	installed := last(run(t, e, "install-apply", confirm))
	if installed.State != "registered" {
		t.Fatal(installed)
	}
	if s.requests.Load() != 1 {
		t.Fatal("cache not reused")
	}
	dir := p.Target
	putFile(t, filepath.Join(dir, "extra.txt"), []byte("keep"))
	putFile(t, filepath.Join(dir, "PetitPlanet.exe"), []byte("bad"))
	if !*last(run(t, e, "repair-check")).RepairNeeded {
		t.Fatal("missed damage")
	}
	b, err := os.ReadFile(filepath.Join(dir, "PetitPlanet.exe"))
	must(t, err)
	if string(b) != "bad" {
		t.Fatal("check modified game")
	}
	run(t, e, "repair-apply")
	b, err = os.ReadFile(filepath.Join(dir, "PetitPlanet.exe"))
	must(t, err)
	if !bytes.Equal(b, data) {
		t.Fatal("repair")
	}
	if !exists(filepath.Join(dir, "extra.txt")) {
		t.Fatal("removed extra")
	}
	entry, err := e.Config.Entry("hyg")
	must(t, err)
	if entry["custom"] != "keep" {
		t.Fatal("lost extension field")
	}
	external := filepath.Join(e.Config.Root, "external.ini")
	must(t, os.Rename(filepath.Join(dir, "config.ini"), external))
	entries, err := e.Config.Entries()
	must(t, err)
	entries[0]["config"] = "external.ini"
	must(t, atomicJSON(e.Config.GamesFile, entries))
	putFile(t, external, []byte("[Other]\nx=y\n[General]\nkeep=true\ngame_version=0.9.0\n"))
	run(t, e, "check")
	run(t, e, "apply")
	version, err := e.Config.Version("hyg")
	must(t, err)
	if version != "1.0.0" || exists(filepath.Join(dir, "config.ini")) {
		t.Fatal("external version ignored")
	}
	b, err = os.ReadFile(external + ".bak")
	must(t, err)
	if !bytes.Contains(b, []byte("0.9.0")) {
		t.Fatal("backup")
	}
	if s.requests.Load() != 1 {
		t.Fatal("complete assets re-downloaded")
	}
	run(t, e, "check")
	if last(run(t, e, "apply")).UserMessage != "已是最新版本，无需更新" {
		t.Fatal("not no-op")
	}
	must(t, e.Config.WriteVersion("hyg", "2.0.0"))
	run(t, e, "check")
	if e.Run(context.Background(), Command{Operation: "apply", Code: "hyg"}, nil) == nil {
		t.Fatal("downgrade allowed")
	}
	must(t, e.Config.WriteVersion("hyg", "1.0.0"))
	// The fallback intentionally tests config.ini in the game directory, just
	// like Rust (an external version path alone does not mark it installed).
	putFile(t, filepath.Join(dir, "config.ini"), []byte("[General]\ngame_version=1.0.0\n"))
	if e.Run(context.Background(), Command{Operation: "precheck", Code: "hyg"}, nil) == nil {
		t.Fatal("invented next predownload")
	}
	s.mu.Lock()
	s.pre = "1.1.0"
	s.mu.Unlock()
	run(t, e, "precheck")
	before := s.requests.Load()
	run(t, e, "predownload")
	if s.requests.Load() != before {
		t.Fatal("local chunks not reused")
	}
	reopened, err := New(e.Config.Root)
	must(t, err)
	events := run(t, reopened, "list")
	if len(events) < 2 || last(events).Kind != "completion" {
		t.Fatal("receipt missing")
	}
	run(t, e, "set-path", func(c *Command) { c.Path = dir })
}
func TestRangeResumeIntegrityAndAccounting(t *testing.T) {
	e := setup(t)
	data := []byte("synthetic transfer body")
	var ignore, interrupt, wrong atomic.Bool
	var requests atomic.Int64
	var rangeHeader atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		rangeHeader.Store(r.Header.Get("Range"))
		body := data
		offset := 0
		if !ignore.Load() && r.Header.Get("Range") != "" {
			fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-", &offset)
			if offset >= len(body) {
				w.WriteHeader(416)
				return
			}
			start := offset
			if wrong.Load() {
				start++
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(body)-1, len(body)))
			body = body[offset:]
			w.Header().Set("Content-Length", fmt.Sprint(len(body)))
			w.WriteHeader(206)
		} else {
			w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		}
		if interrupt.Swap(false) {
			w.Write(body[:len(body)/2])
			return
		}
		w.Write(body)
	}))
	defer server.Close()
	content := synthetic(server.URL, data)
	ch := content.Assets[0].Chunks[0]
	for _, tc := range []struct {
		name                       string
		prefix                     int
		ignore, interrupt, corrupt bool
	}{{"range", 5, false, false, false}, {"ignored", 5, true, false, false}, {"complete", len(data), false, false, false}, {"corrupt", len(data), false, false, true}, {"retry-fresh", 0, false, true, false}, {"retry-prefix", 4, false, true, false}, {"retry-restart", 4, true, true, false}, {"oversized", len(data) + 4, false, false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			content.Version = tc.name
			c, err := newCache(context.Background(), e.Config, e.Catalog, content, func(v Event) {
				if v.Completed > v.Total {
					t.Errorf("progress exceeds total: %+v", v)
				}
			})
			must(t, err)
			if tc.prefix > 0 {
				prefix := bytes.Repeat([]byte("x"), tc.prefix)
				if !tc.corrupt {
					copy(prefix, data)
				}
				putFile(t, filepath.Join(c.scope, cacheKey(ch.URL)+".part"), prefix)
			}
			ignore.Store(tc.ignore)
			interrupt.Store(tc.interrupt)
			before := requests.Load()
			b, err := c.fetch(ch)
			must(t, err)
			if !bytes.Equal(b, data) {
				t.Fatal("bad data")
			}
			reuse := c.reused
			b, err = c.fetch(ch)
			must(t, err)
			if c.reused != reuse {
				t.Fatal("double reuse credit")
			}
			expectedReuse := uint64(tc.prefix)
			if tc.ignore || tc.corrupt {
				expectedReuse = 0
			}
			if c.reused != expectedReuse {
				t.Fatalf("reuse %d want %d", c.reused, expectedReuse)
			}
			if tc.name == "complete" && requests.Load() != before {
				t.Fatal("complete part downloaded")
			}
			c.progress(true)
		})
	}
	content.Version = "bad-range"
	c, err := newCache(context.Background(), e.Config, e.Catalog, content, func(Event) {})
	must(t, err)
	part := filepath.Join(c.scope, cacheKey(ch.URL)+".part")
	putFile(t, part, data[:5])
	ignore.Store(false)
	wrong.Store(true)
	if _, err = c.fetch(ch); err == nil {
		t.Fatal("accepted wrong range")
	}
	b, err := os.ReadFile(part)
	must(t, err)
	if !bytes.Equal(b, data[:5]) {
		t.Fatal("bad range modified prefix")
	}
	wrong.Store(false)
	_, err = c.fetch(ch)
	must(t, err)
	_ = rangeHeader
}
func TestDeployReorderCrossFileAndAtomicFailure(t *testing.T) {
	e := setup(t)
	dir := filepath.Join(e.Config.Root, "game")
	must(t, os.Mkdir(dir, 0755))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected network: %s", r.URL)
		http.NotFound(w, r)
	}))
	defer server.Close()
	c := synthetic(server.URL, []byte("BA"))
	c.Assets[0].Chunks = []Chunk{{Name: "B", MD5: md5sum([]byte("B")), Size: 1, CompressedSize: 1, URL: server.URL + "/B"}, {Name: "A", MD5: md5sum([]byte("A")), Offset: 1, Size: 1, CompressedSize: 1, URL: server.URL + "/A"}}
	old := c.Assets[0]
	old.Chunks = append([]Chunk{}, old.Chunks...)
	old.Chunks[0].Offset = 1
	old.Chunks[1].Offset = 0
	c.PreviousAssets = []Asset{old}
	putFile(t, filepath.Join(dir, "PetitPlanet.exe"), []byte("AB"))
	must(t, e.deploy(context.Background(), c, dir, func(Event) {}, false, ""))
	b, err := os.ReadFile(filepath.Join(dir, "PetitPlanet.exe"))
	must(t, err)
	if string(b) != "BA" {
		t.Fatal("reorder")
	}
	swap := synthetic(server.URL, []byte("Y"))
	swap.Assets[0].Name = "A"
	swap.Assets[0].Chunks[0].URL = server.URL + "/Y"
	other := synthetic(server.URL, []byte("X")).Assets[0]
	other.Name = "B"
	other.Chunks[0].URL = server.URL + "/X"
	swap.Assets = append(swap.Assets, other)
	oldA, oldB := other, swap.Assets[0]
	oldA.Name = "A"
	oldB.Name = "B"
	swap.PreviousAssets = []Asset{oldA, oldB}
	for i := 0; i < 150; i++ {
		data := binary.LittleEndian.AppendUint64(nil, uint64(i))
		a := synthetic(server.URL, data).Assets[0]
		a.Name = fmt.Sprintf("source-%d", i)
		putFile(t, filepath.Join(dir, a.Name), data)
		swap.PreviousAssets = append(swap.PreviousAssets, a)
	}
	putFile(t, filepath.Join(dir, "A"), []byte("X"))
	putFile(t, filepath.Join(dir, "B"), []byte("Y"))
	must(t, e.deploy(context.Background(), swap, dir, func(Event) {}, false, ""))
	for name, want := range map[string]string{"A": "Y", "B": "X"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		must(t, err)
		if string(b) != want {
			t.Fatal("cross-file source replaced")
		}
	}
	c.Assets[0].MD5 = md5sum([]byte("invalid"))
	if e.deploy(context.Background(), c, dir, func(Event) {}, false, "") == nil {
		t.Fatal("bad final hash accepted")
	}
	b, err = os.ReadFile(filepath.Join(dir, "PetitPlanet.exe"))
	must(t, err)
	if string(b) != "BA" {
		t.Fatal("failed write destroyed original")
	}
}
func TestDestinationRejectsLinksAndTraversal(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	must(t, os.Symlink(outside, filepath.Join(dir, "escape")))
	d, err := openDirectory(dir)
	must(t, err)
	defer d.Close()
	for _, name := range []string{"escape/file", "../file", "/file", "a/../file", "a\\file"} {
		if d.replace(name, []byte("bad")) == nil {
			t.Fatalf("unsafe path %s accepted", name)
		}
	}
	must(t, d.replace("safe/file", []byte("original")))
	s, err := d.stage("safe/file")
	must(t, err)
	_, err = s.file.WriteString("uncommitted")
	must(t, err)
	s.close()
	b, err := os.ReadFile(filepath.Join(dir, "safe/file"))
	must(t, err)
	if string(b) != "original" {
		t.Fatal("uncommitted write")
	}
	must(t, os.Symlink("safe/file", filepath.Join(dir, "link")))
	if d.replace("link", []byte("bad")) == nil {
		t.Fatal("leaf symlink accepted")
	}
	if exists(filepath.Join(outside, "file")) {
		t.Fatal("escaped root")
	}
	if _, err = openDirectory(filepath.Join(dir, "escape")); err == nil {
		t.Fatal("root symlink accepted")
	}
}
func TestConfigDefaultsAndSchema(t *testing.T) {
	root := t.TempDir()
	e, err := New(root)
	must(t, err)
	home, err := os.UserHomeDir()
	must(t, err)
	if e.Config.Spool != filepath.Join(home, ".cache/hoyo_center/chunks") {
		t.Fatal("default cache")
	}
	games, err := e.List()
	must(t, err)
	if len(games) != 5 {
		t.Fatal(games)
	}
	for _, g := range games {
		if g.Dir != "" || g.Version != "" {
			t.Fatal(g)
		}
		if _, err = e.Config.Directory(g.Code); err == nil {
			t.Fatal("invented install path")
		}
	}
	putFile(t, filepath.Join(root, "versions.ini"), []byte("[gEnErAl]\r\nother=keep\r\nGAME_VERSION = 1.2.3\r\n[Other]\r\nx=y\r\n"))
	entries, err := e.Config.Entries()
	must(t, err)
	entries[0]["dir"] = "game"
	entries[0]["config"] = "versions.ini"
	entries[0]["unknown"] = map[string]any{"large": json.Number("18446744073709551615")}
	must(t, atomicJSON(e.Config.GamesFile, entries))
	e, err = New(root)
	must(t, err)
	version, err := e.Config.Version("hk4e")
	must(t, err)
	if version != "1.2.3" {
		t.Fatal(version)
	}
	must(t, e.Config.WriteVersion("hk4e", "1.2.4"))
	b, err := os.ReadFile(filepath.Join(root, "versions.ini"))
	must(t, err)
	if !strings.Contains(string(b), "other=keep") || !strings.Contains(string(b), "[Other]\nx=y") {
		t.Fatal(string(b))
	}
	for _, v := range []string{"../1", "1/2", ""} {
		if _, err = e.Config.Scope("hyg", v); err == nil {
			t.Fatal("unsafe scope")
		}
	}
}
