package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Synthetic payload fixtures prove mechanics only, NOT real game support.
func installFixture(t *testing.T) (installContent, *httptest.Server, *int) {
	t.Helper()
	calls := new(int)
	body := []byte("synthetic local payload")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { *calls++; w.Write(body) }))
	t.Cleanup(server.Close)
	p := installContent{SchemaVersion: 1, Code: "hk4e", OfficialGameID: gameMap["CNREL"]["hk4e"], Region: "cn", Branch: "main", Version: "7.2.0", PackageID: "8xfMve0uwQ", BuildID: "asDgc67wRUeO", InventoryOracleVersion: 1, SupportContract: installSupport{installRecipe, "supported", []string{"synthetic fixture, not support evidence"}, installRecipe}}
	for _, name := range []string{"game", "zh-cn", "en-us", "ja-jp", "ko-kr"} {
		p.Categories = append(p.Categories, installCategory{MatchingField: name, Checksum: strings.Repeat("a", 32)})
	}
	p.Assets = []installAsset{{Path: "data/file", Size: int64(len(body)), MD5: installMD5(body), Chunks: []installChunk{{URL: server.URL + "/chunk", MD5: installMD5(body), Size: int64(len(body)), CompressedSize: int64(len(body)), Encoding: "raw"}}}, {Path: "empty", Size: 0, MD5: installMD5(nil), Chunks: []installChunk{}}}
	p.GeneratedArtifacts = []installGenerated{installDescriptor(p)}
	installTotals(&p)
	return p, server, calls
}
func installTestRoots(t *testing.T) (*os.Root, *os.Root, *os.Root) {
	t.Helper()
	roots := []*os.Root{}
	for range 3 {
		root, e := installRoot(t.TempDir())
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { root.Close() })
		roots = append(roots, root)
	}
	return roots[0], roots[1], roots[2]
}
func installPopulate(t *testing.T, p installContent, root, scratch, spool *os.Root) {
	t.Helper()
	if _, e := installFetch(context.Background(), installClient(), p, strings.Repeat("a", 64), root, scratch, spool); e != nil {
		t.Fatal(e)
	}
}
func TestInstallFetchAndVerify(t *testing.T) {
	p, _, calls := installFixture(t)
	root, scratch, spool := installTestRoots(t)
	installPopulate(t, p, root, scratch, spool)
	r, e := installVerify(p, "digest", root)
	if e != nil || !r.Verified || r.FileCount != 3 || r.VerifiedBytes != p.InstalledBytes || len(r.InventoryDigest) != 64 {
		t.Fatalf("%+v %v", r, e)
	}
	if *calls != 1 {
		t.Fatal(*calls)
	}
	installPopulate(t, p, root, scratch, spool)
	if *calls != 1 {
		t.Fatal("retry fetched complete file")
	}
}
func TestInstallVerifyInventoryFailures(t *testing.T) {
	for _, mode := range []string{"missing", "extra", "empty-extra-directory", "truncated", "same-size-corrupt", "symlink-file", "symlink-dir", "hardlink", "fifo", "generated-tamper"} {
		t.Run(mode, func(t *testing.T) {
			p, _, _ := installFixture(t)
			root, scratch, spool := installTestRoots(t)
			installPopulate(t, p, root, scratch, spool)
			base := root.Name()
			switch mode {
			case "missing":
				_ = root.Remove("empty")
			case "extra":
				_ = os.WriteFile(filepath.Join(base, "extra"), nil, 0600)
			case "empty-extra-directory":
				_ = root.Mkdir("extra", 0700)
			case "truncated":
				_ = os.WriteFile(filepath.Join(base, "data/file"), nil, 0600)
			case "same-size-corrupt":
				_ = os.WriteFile(filepath.Join(base, "data/file"), bytes.Repeat([]byte("x"), int(p.Assets[0].Size)), 0600)
			case "generated-tamper":
				_ = os.WriteFile(filepath.Join(base, "config.ini"), bytes.ReplaceAll([]byte(p.GeneratedArtifacts[0].Content), []byte("7.2.0"), []byte("7.1.0")), 0600)
			case "symlink-file":
				_ = root.Remove("empty")
				_ = os.Symlink(filepath.Join(base, "config.ini"), filepath.Join(base, "empty"))
			case "symlink-dir":
				_ = os.Rename(filepath.Join(base, "data"), filepath.Join(base, "moved"))
				_ = os.Symlink("moved", filepath.Join(base, "data"))
			case "hardlink":
				_ = root.Remove("empty")
				_ = os.Link(filepath.Join(base, "config.ini"), filepath.Join(base, "empty"))
			case "fifo":
				_ = installTestFIFO(filepath.Join(base, "extra"))
			}
			if _, e := installVerify(p, "digest", root); e == nil {
				t.Fatal("accepted corrupt inventory")
			}
		})
	}
}
func TestInstallVerifyGeneratedArtifacts(t *testing.T) {
	for _, mode := range []string{"recipe", "inputs", "version", "identity", "content", "hash", "size", "extra", "collision", "unsafe", "unknown-oracle", "audio-omission", "chunk-gap", "file-dir"} {
		t.Run(mode, func(t *testing.T) {
			p, _, _ := installFixture(t)
			switch mode {
			case "recipe":
				p.GeneratedArtifacts[0].RecipeVersion++
			case "inputs":
				p.GeneratedArtifacts[0].Inputs["build_id"] = "wrong"
			case "version":
				p.Version = "7.1.0"
			case "identity":
				p.OfficialGameID = "wrong"
			case "content":
				p.GeneratedArtifacts[0].Content += "\n"
			case "hash":
				p.GeneratedArtifacts[0].SHA256 = strings.Repeat("a", 64)
			case "size":
				p.GeneratedArtifacts[0].Size++
			case "extra":
				p.GeneratedArtifacts = append(p.GeneratedArtifacts, p.GeneratedArtifacts[0])
			case "collision":
				p.Assets[0].Path = "config.ini"
			case "unsafe":
				p.Assets[0].Path = "../foreign"
			case "unknown-oracle":
				p.InventoryOracleVersion = 2
			case "audio-omission":
				p.Categories = p.Categories[:4]
			case "chunk-gap":
				p.Assets[0].Chunks[0].Offset = 1
			case "file-dir":
				p.Assets[1].Path = "data"
			}
			if e := installValidate(p); e == nil {
				t.Fatal("accepted drift")
			}
		})
	}
}
func TestInstallFetchRootSafety(t *testing.T) {
	p, _, _ := installFixture(t)
	root, scratch, spool := installTestRoots(t)
	outside := t.TempDir()
	sentinel := filepath.Join(outside, "sentinel")
	_ = os.WriteFile(sentinel, []byte("foreign"), 0600)
	_ = os.Symlink(outside, filepath.Join(root.Name(), "data"))
	if _, e := installFetch(context.Background(), installClient(), p, "digest", root, scratch, spool); e == nil {
		t.Fatal("followed symlink parent")
	}
	b, _ := os.ReadFile(sentinel)
	if string(b) != "foreign" {
		t.Fatal("foreign bytes changed")
	}
	if _, e := installRoot(filepath.Join(root.Name(), "data")); e == nil {
		t.Fatal("accepted symlink root")
	}
}
func TestInstallRecoveryRange(t *testing.T) {
	for _, restart := range []bool{false, true} {
		t.Run(fmt.Sprint(restart), func(t *testing.T) {
			p, server, _ := installFixture(t)
			body := []byte("synthetic local payload")
			requested := ""
			server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requested = r.Header.Get("Range")
				if !restart {
					w.Header().Set("Content-Range", fmt.Sprintf("bytes 5-%d/%d", len(body)-1, len(body)))
					w.WriteHeader(206)
					w.Write(body[5:])
				} else {
					w.Write(body)
				}
			})
			root, scratch, spool := installTestRoots(t)
			ch := p.Assets[0].Chunks[0]
			name := installDigest([]byte(ch.URL+":"+ch.MD5)) + ".chunk.partial"
			_ = os.WriteFile(filepath.Join(spool.Name(), name), body[:5], 0600)
			installPopulate(t, p, root, scratch, spool)
			if requested != "bytes=5-" {
				t.Fatal(requested)
			}
			if _, e := installVerify(p, "digest", root); e != nil {
				t.Fatal(e)
			}
		})
	}
}
func TestInstallRecoveryCacheCorruption(t *testing.T) {
	p, _, calls := installFixture(t)
	root, scratch, spool := installTestRoots(t)
	installPopulate(t, p, root, scratch, spool)
	_ = root.Remove("data/file")
	ch := p.Assets[0].Chunks[0]
	name := installDigest([]byte(ch.URL+":"+ch.MD5)) + ".chunk"
	_ = os.WriteFile(filepath.Join(spool.Name(), name), bytes.Repeat([]byte("x"), int(ch.Size)), 0600)
	installPopulate(t, p, root, scratch, spool)
	if *calls != 2 {
		t.Fatal("corrupt cache was trusted")
	}
}
func TestInstallRecoveryVerifyNoFetch(t *testing.T) {
	p, server, calls := installFixture(t)
	root, scratch, spool := installTestRoots(t)
	installPopulate(t, p, root, scratch, spool)
	server.Close()
	before := *calls
	r, e := installVerify(p, "digest", root)
	if e != nil || !r.Verified || *calls != before {
		t.Fatal(r, e)
	}
}
func TestInstallProtocol(t *testing.T) {
	p, _, _ := installFixture(t)
	root, scratch, spool := installTestRoots(t)
	req := map[string]any{"schema_version": 1, "plan": p, "plan_digest": strings.Repeat("b", 64), "payload_root": root.Name(), "scratch_root": scratch.Name(), "spool_root": spool.Name()}
	raw, _ := json.Marshal(req)
	for _, action := range []string{"fetch", "verify"} {
		var out bytes.Buffer
		if e := runInstall(context.Background(), []string{action, "--json"}, bytes.NewReader(raw), &out); e != nil {
			t.Fatal(e)
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if len(lines) != 1 {
			t.Fatal(out.String())
		}
		var r installReceipt
		if e := json.Unmarshal([]byte(lines[0]), &r); e != nil || r.Type != "install_"+map[string]string{"fetch": "fetched", "verify": "verified"}[action] || r.PlanDigest != req["plan_digest"] || !r.Verified {
			t.Fatal(r, e)
		}
	}
	// Unknown Python fields are accepted inside the saved plan.
	var data map[string]any
	_ = json.Unmarshal(raw, &data)
	data["plan"].(map[string]any)["target"] = map[string]any{"leaf": "fixture"}
	raw, _ = json.Marshal(data)
	var out bytes.Buffer
	if e := runInstall(context.Background(), []string{"verify", "--json"}, bytes.NewReader(raw), &out); e != nil {
		t.Fatal(e)
	}
	out.Reset()
	if e := runInstall(context.Background(), []string{"verify", "--json"}, strings.NewReader(string(raw)+" {}"), &out); e == nil || strings.Count(out.String(), "\n") != 1 || !strings.Contains(out.String(), "install_error") {
		t.Fatal(out.String(), e)
	}
}

// Minimal protobuf builder for offline resolver mechanics. These are explicitly
// synthetic manifests; real captured official provenance is recorded separately.
func installProtoString(field byte, s string) []byte {
	b := []byte{field<<3 | 2}
	b = append(b, installProtoVarint(uint64(len(s)))...)
	return append(b, []byte(s)...)
}
func installProtoVarint(n uint64) []byte {
	b := []byte{}
	for n >= 128 {
		b = append(b, byte(n)|128)
		n >>= 7
	}
	return append(b, byte(n))
}
func installProtoFile(p string) []byte {
	b := installProtoString(1, p)
	b = append(b, installProtoString(5, installMD5(nil))...)
	return installProtoString(1, string(b))
}
func installResolverFixture(t *testing.T) (installRequest, branchesMain, buildData, *httptest.Server) {
	t.Helper()
	data := append(append(append(installProtoFile("YuanShen.exe"), installProtoFile("YuanShen_Data/globalgamemanagers")...), installProtoFile("YuanShen_Data/boot.config")...), installProtoFile("pkg_version")...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	t.Cleanup(srv.Close)
	r := installRequest{SchemaVersion: 1, Code: "hk4e", Region: "cn", Branch: "main"}
	b := branchesMain{Branch: "main", Tag: "7.2.0", PackageID: "8xfMve0uwQ"}
	build := buildData{Tag: b.Tag, BuildID: "asDgc67wRUeO"}
	for i, name := range []string{"game", "zh-cn", "en-us", "ja-jp", "ko-kr"} {
		id := fmt.Sprint(10017 + i)
		b.Categories = append(b.Categories, branchCategory{id, name})
		build.Manifests = append(build.Manifests, manifestIdentity{CategoryID: numberString(10017 + i), MatchingField: name, Manifest: fileInfoJSON{ID: "manifest", Checksum: installMD5(data), CompressedSize: numberString(len(data)), UncompressedSize: numberString(len(data))}, ManifestDownload: urlInfoJSON{URLPrefix: srv.URL}, ChunkDownload: urlInfoJSON{URLPrefix: srv.URL}})
	}
	return r, b, build, srv
}
func TestInstallPlanCompleteResolver(t *testing.T) {
	r, b, build, _ := installResolverFixture(t)
	p, e := installResolveBuild(context.Background(), installClient(), r, gameMap["CNREL"]["hk4e"], b, build, []string{"synthetic fixture"})
	if e != nil || len(p.Categories) != 5 || len(p.Assets) != 4 || len(p.GeneratedArtifacts) != 1 {
		t.Fatal(p, e)
	}
}
func TestInstallPlanPinnedRelease(t *testing.T) {
	for _, mode := range []string{"missing-audio", "checksum", "encryption", "unknown-category", "conflict", "runtime-missing"} {
		t.Run(mode, func(t *testing.T) {
			r, b, build, srv := installResolverFixture(t)
			switch mode {
			case "missing-audio":
				b.Categories = b.Categories[:4]
			case "checksum":
				build.Manifests[0].Manifest.Checksum = strings.Repeat("a", 32)
			case "encryption":
				build.Manifests[0].ChunkDownload.Encryption = true
			case "unknown-category":
				build.Manifests[0].MatchingField = "unknown"
			case "conflict":
				build.Manifests[1].CategoryID = build.Manifests[0].CategoryID
			case "runtime-missing":
				data := installProtoFile("empty")
				srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) })
				for i := range build.Manifests {
					build.Manifests[i].Manifest.Checksum = installMD5(data)
					build.Manifests[i].Manifest.CompressedSize = numberString(len(data))
					build.Manifests[i].Manifest.UncompressedSize = numberString(len(data))
				}
			}
			if _, e := installResolveBuild(context.Background(), installClient(), r, gameMap["CNREL"]["hk4e"], b, build, []string{"fixture"}); e == nil {
				t.Fatal("accepted incomplete metadata")
			}
		})
	}
}
func TestInstallPlanUnsupportedGames(t *testing.T) {
	for _, code := range []string{"hkrpg", "nap", "bh3"} {
		r := installRequest{SchemaVersion: 1, Code: code, Region: "cn", Branch: "main"}
		_, e := installResolve(context.Background(), &http.Client{Transport: installRejectTransport{}}, r)
		if e == nil || !strings.Contains(e.Error(), "unsupported_complete_content") {
			t.Fatal(code, e)
		}
	}
}

type installRejectTransport struct{}

func (installRejectTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("network forbidden")
}

var _ io.Reader
