package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Real official metadata only, no game payloads. Resolve the entire production
// path offline; every request not covered by these fixtures is rejected.
type hygMetadataTransport struct {
	calls int
}

func (tr *hygMetadataTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	tr.calls++
	root := "testdata/hyg-cn-1.0.0"
	var file string
	switch {
	case strings.HasSuffix(r.URL.Path, "/getGameBranches"):
		if r.URL.Query().Get("game_ids[]") != gameMap["CNREL"]["hyg"] {
			return nil, fmt.Errorf("wrong game")
		}
		file = "branches.json"
	case strings.HasSuffix(r.URL.Path, "/getBuild"):
		q := r.URL.Query()
		if q.Get("branch") != "main" || q.Get("tag") != "1.0.0" || q.Get("package_id") != "tandcWuNpH" {
			return nil, fmt.Errorf("wrong release")
		}
		file = "build.json"
	default:
		b, e := os.ReadFile(filepath.Join(root, "build.json"))
		if e != nil {
			return nil, e
		}
		var build buildBranch
		json.Unmarshal(b, &build)
		for _, m := range build.Data.Manifests {
			if r.URL.String() == strings.TrimRight(m.ManifestDownload.URLPrefix, "/")+"/"+m.Manifest.ID+m.ManifestDownload.URLSuffix {
				file = m.MatchingField + ".zst"
				break
			}
		}
	}
	if file == "" {
		return nil, fmt.Errorf("unexpected request: %s", r.URL.Path)
	}
	f, e := os.Open(filepath.Join(root, file))
	if e != nil {
		return nil, e
	}
	return &http.Response{StatusCode: 200, Body: f, Header: make(http.Header), Request: r}, nil
}
func TestHygRealOfficialMetadataResolvesOffline(t *testing.T) {
	tr := &hygMetadataTransport{}
	client := &http.Client{Transport: tr}
	p, e := installResolve(context.Background(), client, installRequest{SchemaVersion: 1, Code: "hyg", Region: "cn", Branch: "main"})
	if e != nil {
		t.Fatal(e)
	}
	if tr.calls != 7 || len(p.Assets) != 2310 || len(p.Categories) != 5 || len(p.GeneratedArtifacts) != 1 {
		t.Fatal(tr.calls, len(p.Assets), len(p.Categories), p.GeneratedArtifacts)
	}
	if e = installValidate(p); e != nil {
		t.Fatal(e)
	}
	if p.GeneratedArtifacts[0].Content != "[General]\ngame_version=1.0.0\n" {
		t.Fatal(p.GeneratedArtifacts)
	}
	for _, a := range p.Assets {
		if a.Path == "PetitPlanet_Data/Persistent/audio_lang" || a.Path == "PetitPlanet_Data/Persistent/AudioLangRecord.txt" {
			t.Fatal("unexpected invented audio record")
		}
	}
	t.Logf("official files=%d network=%d installed=%d cache=%d peak=%d", len(p.Assets), p.NetworkBytes, p.InstalledBytes, p.CacheBytes, p.PeakBytes)
}

func hygInstallFixture(t *testing.T) installContent {
	p, _, _ := installFixture(t)
	return installAsHyg(p)
}
func installAsHyg(p installContent) installContent {
	profile, _ := installProfileFor("hyg", "cn")
	p.Code = "hyg"
	p.OfficialGameID = gameMap["CNREL"]["hyg"]
	p.Version = profile.version
	p.PackageID = profile.packageID
	p.BuildID = profile.buildID
	p.SupportContract = installSupport{profile.recipe, "supported", []string{"synthetic mechanics fixture, not runtime evidence"}, profile.recipe}
	for _, name := range profile.required {
		p.Assets = append(p.Assets, installAsset{Path: name, Size: 0, MD5: installMD5(nil), Chunks: []installChunk{}})
	}
	p.GeneratedArtifacts = []installGenerated{installDescriptor(p)}
	installTotals(&p)
	return p
}
func TestHygInstallVerifyAndRetryNoAudioRecordExemption(t *testing.T) {
	p := hygInstallFixture(t)
	payload, scratch, spool := installTestRoots(t)
	if _, e := installFetch(context.Background(), installClient(), p, strings.Repeat("b", 64), payload, scratch, spool); e != nil {
		t.Fatal(e)
	}
	if r, e := installVerify(p, "digest", payload); e != nil || !r.Verified {
		t.Fatal(r, e)
	}
	// Extra files still fail exact inventory: no blanket Persistent exemption.
	extra := filepath.Join(payload.Name(), "audio-record-extra.txt")
	os.WriteFile(extra, []byte("unexpected"), 0600)
	if _, e := installVerify(p, "digest", payload); e == nil {
		t.Fatal("unplanned file accepted")
	}
	os.Remove(extra)
	if _, e := installFetch(context.Background(), installClient(), p, strings.Repeat("b", 64), payload, scratch, spool); e != nil {
		t.Fatal(e)
	}
}
func TestHygProfileCannotBeUsedForOtherBuildsOrIncompleteInventory(t *testing.T) {
	for _, mode := range []string{"version", "build", "package", "region", "identity", "missing-runtime", "missing-audio", "recipe", "descriptor"} {
		t.Run(mode, func(t *testing.T) {
			p := hygInstallFixture(t)
			switch mode {
			case "version":
				p.Version = "1.0.1"
			case "build":
				p.BuildID = "other"
			case "package":
				p.PackageID = "other"
			case "region":
				p.Region = "global"
			case "identity":
				p.OfficialGameID = "other"
			case "missing-runtime":
				p.Assets = p.Assets[:len(p.Assets)-1]
			case "missing-audio":
				p.Categories = p.Categories[:4]
			case "recipe":
				p.SupportContract.RuntimeRecipe = installRecipe
			case "descriptor":
				p.GeneratedArtifacts[0].Content = "invented audio records"
			}
			if e := installValidate(p); e == nil {
				t.Fatal("unsafe plan accepted")
			}
		})
	}
}
