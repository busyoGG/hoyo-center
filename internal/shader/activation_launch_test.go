package shader

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/launch"
)

func TestActivatedLaunchRecomputesIdentity(t *testing.T) {
	dir, _ := mountFixture(t)
	base := t.TempDir()
	tool := filepath.Join(base, "proton")
	archiveRoot := filepath.Join(base, "archive")
	probe := filepath.Join(base, "probe.exe")
	write := func(path string, b []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"files/bin/wine", "files/lib/wine/dxvk/x86_64-windows/d3d11.dll", "files/lib/wine/dxvk/x86_64-windows/dxgi.dll"} {
		write(filepath.Join(tool, p), []byte(p))
	}
	write(probe, []byte("fixture-probe"))
	data := []byte("fixture-code")
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	write(filepath.Join(archiveRoot, hash+".dxbc"), data)
	write(filepath.Join(archiveRoot, "ordinary-stages.txt"), []byte("vs="+hash))
	o := Options{Game: "bh3", GameVersion: "8.0.0", Tool: tool, Archive: archiveRoot, Probe: probe, Driver: "driver-one"}
	_, id, _, _, err := normalize(o)
	if err != nil {
		t.Fatal(err)
	}
	files, err := LibraryHashes(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = atomicJSON(filepath.Join(dir, "ready.json"), Result{State: "ready", Key: Key(id), Identity: id, LibraryFiles: files}); err != nil {
		t.Fatal(err)
	}
	cacheRoot := filepath.Join(base, "cache")
	installed, err := InstallMount(context.Background(), dir, cacheRoot, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := bindingProfile()
	p.Game = id.Game
	p.Method.Tool = tool
	snapshot := launch.Snapshot{Profile: p, Command: launch.Command{Argv: []string{"not-run"}, Environment: map[string]string{}}}
	records := filepath.Join(base, "records")
	if _, err = SaveActivation(records, snapshot, installed, dir, cacheRoot, id, ActivationInputs{Archive: archiveRoot, Probe: probe}); err != nil {
		t.Fatal(err)
	}
	version := "8.0.0"
	driver := "driver-one"
	run := func() (launch.Snapshot, error) {
		return prepareActivatedLaunch(context.Background(), records, snapshot, func(game string) (string, error) {
			if game != "bh3" {
				return "", fmt.Errorf("wrong game")
			}
			return version, nil
		}, func(context.Context) (string, error) { return driver, nil })
	}
	got, err := run()
	if err != nil || got.Command.Environment["MESA_SHADER_CACHE_DIR"] != cacheRoot {
		t.Fatal(got, err)
	}
	// Restore missing copies without replacing copies that survived.
	if err = os.Remove(installed.Created[0].Path); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(installed.Created[1].Path)
	if err != nil {
		t.Fatal(err)
	}
	got, err = run()
	if err != nil || got.Command.Environment["MESA_DISK_CACHE_READ_ONLY_FOZ_DBS"] != installed.Plan.Name {
		t.Fatal("failed to restore the prewarm cache", got, err)
	}
	for _, file := range installed.Created {
		if hash, err := digest(file.Path); err != nil || hash != file.SHA256 {
			t.Fatal("restored cache does not match the enabled library", file.Path, err)
		}
	}
	after, err := os.Stat(installed.Created[1].Path)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("replaced a cache file that was already present", err)
	}
	// Restore the whole cache after its directory has been deleted.
	if err = os.RemoveAll(cacheRoot); err != nil {
		t.Fatal(err)
	}
	got, err = run()
	if err != nil || got.Command.Environment["MESA_SHADER_CACHE_DIR"] != cacheRoot {
		t.Fatal("failed to restore the cleared cache", got, err)
	}
	for _, file := range installed.Created {
		if hash, err := digest(file.Path); err != nil || hash != file.SHA256 {
			t.Fatal("missing restored cache", file.Path, err)
		}
	}
	version = "8.1.0"
	if _, err = run(); err == nil {
		t.Fatal("trusted saved game version")
	}
	version = "8.0.0"
	driver = "driver-two"
	if _, err = run(); err == nil {
		t.Fatal("trusted saved driver")
	}
	driver = "driver-one"
	write(filepath.Join(tool, "files/bin/wine"), []byte("updated"))
	if _, err = run(); err == nil {
		t.Fatal("trusted saved tool hash")
	}
}

func TestRestoreMountKeepsConflictingFiles(t *testing.T) {
	dir, id := mountFixture(t)
	root := filepath.Join(t.TempDir(), "cache")
	installed, err := InstallMount(context.Background(), dir, root, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(installed.Created[0].Path); err != nil {
		t.Fatal(err)
	}
	conflict := installed.Created[1].Path
	if err = os.Chmod(conflict, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(conflict, []byte("modified"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = restoreMount(context.Background(), dir, root, id, nil, installed); err == nil {
		t.Fatal("accepted a modified cache file")
	}
	if _, err = os.Stat(installed.Created[0].Path); !os.IsNotExist(err) {
		t.Fatal("left a partial restoration behind", err)
	}
	if data, err := os.ReadFile(conflict); err != nil || string(data) != "modified" {
		t.Fatal("overwrote the existing file", err)
	}
}

func TestUnactivatedLaunchSkipsIdentityDiscovery(t *testing.T) {
	snap := launch.Snapshot{Profile: bindingProfile()}
	got, err := prepareActivatedLaunch(context.Background(), filepath.Join(t.TempDir(), "absent"), snap, nil, nil)
	if err != nil || got.Profile.ID != snap.Profile.ID {
		t.Fatal(got, err)
	}
}
