package shader

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublishedInputsRestoreLocations(t *testing.T) {
	for _, backend := range []string{"", D3D11Backend, graphicsBackend, computeBackend} {
		for _, legacy := range []bool{false, true} {
			t.Run(backend+"/"+map[bool]string{false: "default", true: "legacy"}[legacy], func(t *testing.T) {
				root := t.TempDir()
				id := Identity{Game: "nap", GameVersion: "3.4.0", Backend: backend, ArchiveSHA256: strings.Repeat("a", 64)}
				r := Result{State: "ready", Identity: id, Key: Key(id), Directory: filepath.Join(root, "shaders", "task")}
				data := filepath.Join(root, "data", "shaders")
				base := data
				if legacy {
					base = filepath.Join(root, "state", "shader-research", "old-data")
				}
				archive := filepath.Join(base, id.Game, id.GameVersion, id.ArchiveSHA256)
				name, probe := "pre-raster-chains.txt", "compile_pairs.exe"
				if backend == graphicsBackend {
					name, probe = "graphics.json", "compile_graphics.exe"
				}
				if backend == computeBackend {
					name, probe = "roots.json", "compile_compute.exe"
				}
				for path, blob := range map[string]string{filepath.Join(archive, name): "fixture", filepath.Join(r.Directory, probe): "probe"} {
					if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, []byte(blob), 0600); err != nil {
						t.Fatal(err)
					}
				}
				got, err := PublishedInputs(r, data)
				if err != nil || got.Archive != archive || got.Probe != filepath.Join(r.Directory, probe) {
					t.Fatal(got, err)
				}
				// Restoration does not bless arbitrary files as a compatible library.
				if _, _, _, _, err := normalize(Options{Game: "nap", Archive: got.Archive, Probe: got.Probe, GameVersion: id.GameVersion}); err == nil {
					t.Fatal("unverified inputs accepted")
				}
				if err := os.Remove(got.Probe); err != nil {
					t.Fatal(err)
				}
				partial, err := PublishedInputs(r, data)
				if err == nil || partial.Archive != archive || partial.Probe != "" {
					t.Fatal(partial, err)
				}
			})
		}
	}
}

// Optional read-only integration check against existing local libraries.
func TestPublishedInputsLocalLibraries(t *testing.T) {
	if os.Getenv("HOYO_VERIFY_LOCAL_SHADER_INPUTS") != "1" {
		t.Skip("local libraries not requested")
	}
	root, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	root = filepath.Join(root, ".cache", "hoyo_center")
	for _, game := range []string{"hk4e", "hkrpg", "bh3", "hyg", "nap"} {
		rows, err := Published(filepath.Join(root, "shaders"), game)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if game == "nap" && r.Identity.Backend != D3D11Backend {
				continue
			} // DX12 prewarm is disabled.
			in, err := PublishedInputs(r, filepath.Join(root, "data", "shaders"))
			if err != nil {
				t.Fatal(game, r.Key, err)
			}
			_, id, _, _, err := normalize(Options{Game: game, GameVersion: r.Identity.GameVersion, Tool: r.Identity.Tool, Driver: r.Identity.Driver, Archive: in.Archive, Probe: in.Probe})
			if err != nil {
				t.Fatal(game, err)
			}
			if Key(id) != r.Key {
				t.Fatal(game, "restored inputs differ from published identity")
			}
			t.Log(game, r.Key[:12], "input identity matches")
		}
	}
}
