package shader

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

type graphicsFixture struct {
	root    string
	line    string
	code    map[string]string
	skipped map[string]int
}

func newGraphicsFixture(t *testing.T, skipped map[string]int, captured int) graphicsFixture {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "dxbc"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(stage uint32) string {
		code := fixtureStage(stage)
		copy(code[36:], "DXIL")
		hash := fmt.Sprintf("%x", sha256.Sum256(code))
		if err := os.WriteFile(filepath.Join(root, "dxbc", hash+".dxbc"), code, 0600); err != nil {
			t.Fatal(err)
		}
		return hash
	}
	vs, ps := write(1), write(0)
	f := graphicsFixture{
		root:    root,
		code:    map[string]string{vs: ".dxbc", ps: ".dxbc"},
		skipped: skipped,
		line:    fmt.Sprintf("rt=10;samples=1;blend=0,0,0,0,0,0,0,15;vs=dxbc/%s.dxbc;ps=dxbc/%s.dxbc;root=64,64,32,16", vs, ps),
	}
	text := f.line + string(rune(10))
	if err := os.WriteFile(filepath.Join(root, "graphics.txt"), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(text))
	f.write(t, captured, 1, fmt.Sprintf("%x", sum))
	return f
}

func (f graphicsFixture) write(t *testing.T, captured, emitted int, linesSHA string) {
	t.Helper()
	manifest := map[string]any{
		"version": 1, "backend": graphicsBackend,
		"capture_sha256":  fmt.Sprintf("%x", sha256.Sum256([]byte("capture"))),
		"captured_states": captured, "emitted": emitted,
		"skipped": f.skipped, "code": f.code, "lines_sha256": linesSHA,
	}
	blob, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.root, "graphics.json"), blob, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestGraphicsArchiveRecordsUncoveredPipelines(t *testing.T) {
	f := newGraphicsFixture(t, map[string]int{"unresolved-stage": 2, "unknown-rt-format": 1}, 4)
	lines, files, hash, err := graphicsArchive(f.root)
	if err != nil || len(lines) != 1 || len(files) != 2 {
		t.Fatal(lines, files, err)
	}
	if stages := graphicsStages(lines); stages["vs"] != 1 || stages["ps"] != 1 || stages["gs"] != 0 {
		t.Fatal(stages)
	}
	if check, err := CheckArchive(f.root); err != nil || check.SHA256 != hash || check.Stages["ps"] != 1 {
		t.Fatal(check, err)
	}
	// Skipped counts are the record of uncovered work, so they must add up.
	f.skipped = map[string]int{"unresolved-stage": 1}
	f.write(t, 4, 1, hashOfFile(t, filepath.Join(f.root, "graphics.txt")))
	if _, _, _, err = graphicsArchive(f.root); err == nil {
		t.Fatal("unrecorded uncovered pipelines accepted")
	}
}

func TestGraphicsArchiveRejectsUnregisteredCode(t *testing.T) {
	f := newGraphicsFixture(t, nil, 1)
	text := f.line + string(rune(10))
	sum := sha256.Sum256([]byte(text))
	f.write(t, 1, 1, fmt.Sprintf("%x", sum))
	delete(f.code, f.codeHash(t, 0))
	f.write(t, 1, 1, fmt.Sprintf("%x", sum))
	if _, _, _, err := graphicsArchive(f.root); err == nil {
		t.Fatal("pipeline referencing unregistered code accepted")
	}
}

func (f graphicsFixture) codeHash(t *testing.T, i int) string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(f.root, "dxbc"))
	if err != nil || len(entries) <= i {
		t.Fatal(entries, err)
	}
	name := entries[i].Name()
	return name[:len(name)-len(".dxbc")]
}

func TestGraphicsArchiveRejectsChangedCodeAndLines(t *testing.T) {
	f := newGraphicsFixture(t, nil, 1)
	if err := os.WriteFile(filepath.Join(f.root, "graphics.txt"), []byte(f.line+"rt=10;samples=1;vs=dxbc/x;root=1,0,0,0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := graphicsArchive(f.root); err == nil {
		t.Fatal("line content changed after packaging accepted")
	}
}

func hashOfFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
