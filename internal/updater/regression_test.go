package updater

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestInterruptedInstallResumesAndWriterExcludesConcurrentChanges(t *testing.T) {
	e := setup(t)
	data := []byte("interrupted install content")
	s := official(t, e, data)
	target := filepath.Join(e.Config.Root, "game")
	p := last(run(t, e, "install-preview", func(c *Command) { c.Path = target }))
	ctx, cancel := context.WithCancel(context.Background())
	canceled := false
	cmd := Command{Operation: "install-apply", Code: "hyg", PlanID: p.PlanID, PlanDigest: p.PlanDigest}
	err := e.Run(ctx, cmd, func(v Event) {
		if v.Kind == "progress" && !canceled {
			canceled = true
			cancel()
			if !e.Writing() {
				t.Error("writer not held")
			}
			if e.Run(context.Background(), Command{Operation: "set-path", Code: "hyg", Path: e.Config.Root}, nil) == nil {
				t.Error("concurrent config mutation allowed")
			}
		}
	})
	if err == nil || !canceled || exists(target) {
		t.Fatal("cancellation must retain unpublished job", err)
	}
	if !exists(filepath.Join(e.jobs(), p.PlanID+".json")) {
		t.Fatal("journal lost")
	}
	reopened, err := New(e.Config.Root)
	must(t, err)
	reopened.Catalog = e.Catalog
	res := last(run(t, reopened, "install-retry", func(c *Command) { c.PlanID = p.PlanID; c.PlanDigest = p.PlanDigest }))
	if res.State != "registered" || s.requests.Load() != 1 {
		t.Fatal("resume did not use retained cache", res, s.requests.Load())
	}
}
func TestConcurrentChunkTransferDeduplicatesAndCancellationKeepsPrefix(t *testing.T) {
	e := setup(t)
	data := []byte("one transfer shared by many files")
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.Write(data) }))
	defer server.Close()
	content := synthetic(server.URL, data)
	c, err := newCache(context.Background(), e.Config, e.Catalog, content, func(Event) {})
	must(t, err)
	ch := content.Assets[0].Chunks[0]
	all := []Chunk{}
	for i := 0; i < 20; i++ {
		all = append(all, ch)
	}
	must(t, e.fetchAll(c, all))
	if requests.Load() != 1 || c.completed != uint64(len(data)) || c.reused != 0 {
		t.Fatal("shared chunk double counted", requests.Load(), c.completed, c.reused)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	content.Version = "cancel-transfer"
	var canceledCache *cache
	canceledCache, err = newCache(ctx, e.Config, e.Catalog, content, func(Event) {})
	must(t, err)
	cancel()
	if _, err = canceledCache.fetch(ch); err == nil {
		t.Fatal("cancel ignored")
	}
	if exists(canceledCache.scope) {
		t.Fatal("canceled fetch created data")
	}
}
func TestRepairConfirmationRejectsVersionOrDirectoryChange(t *testing.T) {
	e := setup(t)
	s := official(t, e, []byte("repair fixture"))
	_ = s
	dir := filepath.Join(e.Config.Root, "game")
	must(t, os.Mkdir(dir, 0755))
	must(t, writeVersionFile(filepath.Join(dir, "config.ini"), "1.0.0"))
	must(t, e.Config.Register("hyg", dir))
	checked := last(run(t, e, "repair-check"))
	if checked.RepairNeeded == nil || !*checked.RepairNeeded {
		t.Fatal("missing assets not found")
	}
	must(t, e.Config.WriteVersion("hyg", "1.0.1"))
	if e.Run(context.Background(), Command{Operation: "repair-apply", Code: "hyg"}, nil) == nil {
		t.Fatal("repair upgraded version")
	}
	must(t, e.Config.WriteVersion("hyg", "1.0.0"))
	must(t, os.Rename(dir, dir+"-old"))
	must(t, os.Mkdir(dir, 0755))
	must(t, writeVersionFile(filepath.Join(dir, "config.ini"), "1.0.0"))
	if e.Run(context.Background(), Command{Operation: "repair-apply", Code: "hyg"}, nil) == nil {
		t.Fatal("repair used changed inode")
	}
}
func TestManifestRejectsCorruptionEncryptionConflictsAndUnsafePaths(t *testing.T) {
	e := setup(t)
	s := official(t, e, []byte("synthetic"))
	s.mu.Lock()
	original := append([]byte{}, s.manifest...)
	s.manifest = []byte("invalid protobuf")
	s.mu.Unlock()
	if _, err := e.Catalog.Content(context.Background(), "hyg", "", false); err == nil {
		t.Fatal("malformed protobuf accepted")
	}
	s.mu.Lock()
	s.manifest = original
	s.mu.Unlock()
	base := synthetic(s.server.URL, []byte("synthetic"))
	for _, modify := range []func(*Content){func(c *Content) { c.Assets[0].Name = "../outside" }, func(c *Content) { c.Assets[0].Chunks[0].Offset = 1 }, func(c *Content) { c.Assets[0].Chunks[0].Name = "../bad" }, func(c *Content) { c.Assets[0].Chunks[0].Size = 0 }, func(c *Content) { c.Assets[0].Size++ }, func(c *Content) { a := c.Assets[0]; a.Size++; c.Assets = append(c.Assets, a) }, func(c *Content) { c.Assets[0].Category = "en-us" }} {
		c := cloneContent(base)
		modify(&c)
		if validateContent(&c) == nil {
			t.Fatal("invalid layout accepted")
		}
	}
	// Corrupt only the official build response, over local HTTP.
	origin := s.server.Client().Transport
	for _, failure := range []string{"checksum", "manifest-encryption", "chunk-encryption"} {
		e.Catalog.Client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			res, err := origin.RoundTrip(r)
			if err != nil {
				return nil, err
			}
			if strings.HasSuffix(r.URL.Path, "getBuild") {
				var v map[string]any
				err = json.NewDecoder(res.Body).Decode(&v)
				res.Body.Close()
				if err != nil {
					return nil, err
				}
				manifest := obj(arr(obj(v["data"])["manifests"])[0])
				switch failure {
				case "checksum":
					obj(manifest["manifest"])["checksum"] = "wrong"
				case "manifest-encryption":
					obj(manifest["manifest_download"])["encryption"] = 1
				case "chunk-encryption":
					obj(manifest["chunk_download"])["encryption"] = "yes"
				}
				b, _ := json.Marshal(v)
				res.Body = io.NopCloser(bytes.NewReader(b))
			}
			return res, nil
		})}
		if _, err := e.Catalog.Content(context.Background(), "hyg", "", false); err == nil {
			t.Fatalf("accepted %s", failure)
		}
	}
	e.Catalog.Client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		res, err := origin.RoundTrip(r)
		if err != nil {
			return nil, err
		}
		if strings.HasSuffix(r.URL.Path, "getBuild") {
			res.Body.Close()
			res.Body = http.NoBody
			res.StatusCode = 500
		}
		return res, nil
	})}
	if _, err := e.Catalog.Content(context.Background(), "hyg", "", false); err == nil {
		t.Fatal("HTTP failure accepted")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
