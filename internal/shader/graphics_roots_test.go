package shader

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// newGraphicsRootsFixture 构造一个使用真实根签名 blob（rs=）而非虚构 root= 的图形归档。
func newGraphicsRootsFixture(t *testing.T, mutate func(root string, roots map[string]string) string) graphicsFixture {
	t.Helper()
	f := newGraphicsFixture(t, nil, 1)
	blob := []byte("DXBC-root-signature-blob")
	hash := fmt.Sprintf("%x", sha256.Sum256(blob))
	if err := os.WriteFile(filepath.Join(f.root, "dxbc", hash+".rs"), blob, 0600); err != nil {
		t.Fatal(err)
	}
	roots := map[string]string{hash: ".rs"}
	// 用真实探测到的 code 哈希重建行
	var vsh, psh string
	for h := range f.code {
		if vsh == "" {
			vsh = h
		} else {
			psh = h
		}
	}
	line := fmt.Sprintf("rt=10;samples=1;blend=0,0,0,0,0,0,0,15;vs=dxbc/%s.dxbc;ps=dxbc/%s.dxbc;rs=dxbc/%s.rs", vsh, psh, hash)
	if mutate != nil {
		line = mutate(f.root, roots)
	}
	text := line + string(rune(10))
	if err := os.WriteFile(filepath.Join(f.root, "graphics.txt"), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(text))
	manifest := map[string]any{
		"version": 1, "backend": graphicsBackend,
		"capture_sha256":  fmt.Sprintf("%x", sha256.Sum256([]byte("capture"))),
		"captured_states": 1, "emitted": 1,
		"skipped": map[string]int{}, "code": f.code, "roots": roots,
		"lines_sha256": fmt.Sprintf("%x", sum),
	}
	blobJSON, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.root, "graphics.json"), blobJSON, 0600); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestGraphicsArchiveAcceptsRootSignatureBlob(t *testing.T) {
	f := newGraphicsRootsFixture(t, nil)
	lines, files, hash, err := graphicsArchive(f.root)
	if err != nil {
		t.Fatalf("归档校验失败：%v", err)
	}
	if len(lines) != 1 || len(files) != 3 {
		t.Fatalf("期望 1 行 3 份文件，实际 %d 行 %d 份", len(lines), len(files))
	}
	found := false
	for _, p := range files {
		if filepath.Ext(p) == ".rs" {
			found = true
		}
	}
	if !found {
		t.Fatal("根签名文件未进入归档文件清单")
	}
	if hash == "" {
		t.Fatal("缺少归档哈希")
	}
}

func TestGraphicsArchiveRejectsUnregisteredRoot(t *testing.T) {
	f := newGraphicsRootsFixture(t, nil)
	// 把 roots 清空但行里仍引用 rs=
	raw, err := os.ReadFile(filepath.Join(f.root, "graphics.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err = json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	m["roots"] = map[string]string{}
	blob, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(f.root, "graphics.json"), blob, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = graphicsArchive(f.root); err == nil {
		t.Fatal("未登记的根签名应被拒绝")
	}
}

func TestGraphicsArchiveRejectsMixedRootSpec(t *testing.T) {
	f := newGraphicsRootsFixture(t, func(root string, roots map[string]string) string {
		var hash string
		for h := range roots {
			hash = h
		}
		var vsh, psh string
		entries, err := os.ReadDir(filepath.Join(root, "dxbc"))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if filepath.Ext(e.Name()) != ".dxbc" {
				continue
			}
			if vsh == "" {
				vsh = e.Name()[:64]
			} else {
				psh = e.Name()[:64]
			}
		}
		return fmt.Sprintf("rt=10;samples=1;blend=0,0,0,0,0,0,0,15;vs=dxbc/%s.dxbc;ps=dxbc/%s.dxbc;root=64,64,32,16;rs=dxbc/%s.rs", vsh, psh, hash)
	})
	if _, _, _, err := graphicsArchive(f.root); err == nil {
		t.Fatal("同时给出两种根签名应被拒绝")
	}
}
