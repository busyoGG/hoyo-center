package shader

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckArchiveReadOnly(t *testing.T) {
	root := t.TempDir()
	b := fixtureStage(5)
	h := fmt.Sprintf("%x", sha256.Sum256(b))
	if e := os.WriteFile(filepath.Join(root, h+".dxbc"), b, 0600); e != nil {
		t.Fatal(e)
	}
	list := filepath.Join(root, "ordinary-stages.txt")
	if e := os.WriteFile(list, []byte("cs="+h), 0600); e != nil {
		t.Fatal(e)
	}
	before, _ := os.ReadDir(root)
	result, e := CheckArchive(root)
	if e != nil || result.Files != 1 || result.Stages["cs"] != 1 {
		t.Fatal(result, e)
	}
	var output bytes.Buffer
	t.Setenv("PATH", t.TempDir()) // No driver or Wine command can run.
	if e = CLI(context.Background(), []string{"--check-archive", root}, &output); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(output.String(), h) && !strings.Contains(output.String(), "SHA256") {
		t.Fatal(output.String())
	}
	after, _ := os.ReadDir(root)
	if len(before) != len(after) {
		t.Fatal("check wrote files")
	}
	if e = os.WriteFile(list, []byte("vs="+h), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = CheckArchive(root); e == nil {
		t.Fatal("accepted mismatched stage")
	}
	if e = os.WriteFile(list, []byte("cs="+h), 0600); e != nil {
		t.Fatal(e)
	}
	external := filepath.Join(t.TempDir(), "source")
	if e = os.Rename(filepath.Join(root, h+".dxbc"), external); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(external, filepath.Join(root, h+".dxbc")); e != nil {
		t.Fatal(e)
	}
	if _, e = CheckArchive(root); e == nil {
		t.Fatal("accepted bytecode link")
	}
}

func TestRunRejectsStageMismatchBeforeStorage(t *testing.T) {
	root := t.TempDir()
	tool := filepath.Join(root, "tool")
	for _, p := range []string{"files/bin/wine", "files/lib/wine/dxvk/x86_64-windows/d3d11.dll", "files/lib/wine/dxvk/x86_64-windows/dxgi.dll"} {
		path := filepath.Join(tool, p)
		if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(path, []byte("fixture"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	probe := filepath.Join(root, "probe")
	os.WriteFile(probe, []byte("fixture"), 0600)
	b := fixtureStage(5)
	h := fmt.Sprintf("%x", sha256.Sum256(b))
	os.WriteFile(filepath.Join(root, h+".dxbc"), b, 0600)
	os.WriteFile(filepath.Join(root, "ordinary-stages.txt"), []byte("vs="+h), 0600)
	cache := filepath.Join(root, "cache")
	data := filepath.Join(root, "data")
	_, err := Run(context.Background(), Options{Game: "hk4e", GameVersion: "7.2.0", Archive: root, Tool: tool, Probe: probe, Driver: "fixture", CacheRoot: cache, DataRoot: data}, nil)
	if err == nil || !strings.Contains(err.Error(), "阶段声明") {
		t.Fatal(err)
	}
	for _, p := range []string{cache, data} {
		if _, e := os.Stat(p); !os.IsNotExist(e) {
			t.Fatal("created storage", p, e)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := checkArchiveStages(ctx, []string{"cs=" + h}, map[string]string{h: filepath.Join(root, h+".dxbc")}); e != context.Canceled {
		t.Fatal(e)
	}
}
