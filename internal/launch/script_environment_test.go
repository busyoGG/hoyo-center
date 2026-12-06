package launch

import (
	"path/filepath"
	"testing"
)

func TestCompatibilityScriptsReceiveWineEnvironment(t *testing.T) {
	for _, runner := range []Runner{Wine, Proton} {
		for _, layout := range []string{"files", "dist"} {
			t.Run(string(runner)+"/"+layout, func(t *testing.T) {
				root := t.TempDir()
				wine := putFile(t, filepath.Join(root, layout, "bin", "wine"), "fixture", 0700)
				hook := putFile(t, filepath.Join(root, "hook.sh"), "#!/bin/sh\nexit 0\n", 0700)
				c := NewCompatibility()
				c.Runner = runner
				c.Tool = wine
				if runner == Proton {
					c.Tool = root
					putFile(t, filepath.Join(root, "proton"), "fixture", 0700)
					c.Umu = putFile(t, filepath.Join(root, "umu-run"), "fixture", 0700)
				}
				c.Executable = putFile(t, filepath.Join(root, "Game.exe"), "fixture", 0600)
				c.Prefix = filepath.Join(root, "prefix")
				c.PreScript = &hook
				c.PostScript = &hook
				c.Environment["SCRIPT_TEST"] = "kept"
				t.Setenv("WINE", "unrelated-runner")
				snap, err := BuildSnapshot(Profile{Method: Method{Kind: "compatibility", Compatibility: c}})
				if err != nil {
					t.Fatal(err)
				}
				for _, stage := range []*Command{&snap.Command, snap.Pre, snap.Post} {
					if stage.Environment["WINE"] != wine || stage.Environment["WINEPREFIX"] != c.Prefix || stage.Environment["SCRIPT_TEST"] != "kept" {
						t.Fatal(stage.Environment["WINE"], stage.Environment["WINEPREFIX"])
					}
				}
				snap.Pre.Environment["WINE"] = "changed"
				if snap.Post.Environment["WINE"] != wine || snap.Command.Environment["WINE"] != wine {
					t.Fatal("stage environments share a map")
				}
			})
		}
	}
}
