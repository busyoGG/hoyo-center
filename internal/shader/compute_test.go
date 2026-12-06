package shader

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestComputeManifestAndIdentity(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "dxbc"), 0700); err != nil {
		t.Fatal(err)
	}
	code := fixtureStage(5)
	copy(code[36:], "DXIL")
	hash := fmt.Sprintf("%x", sha256.Sum256(code))
	if err := os.WriteFile(filepath.Join(root, "dxbc", hash+".dxbc"), code, 0600); err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 52)
	key[30] = 1
	key[48] = 0x42
	manifest := map[string]any{"admitted": 1, "programs": []any{map[string]any{"sha256": hash, "counts": []int{0, 1, 0, 2}, "root_key_hex": hex.EncodeToString(key)}}}
	write := func() {
		t.Helper()
		b, _ := json.Marshal(manifest)
		if err := os.WriteFile(filepath.Join(root, "roots.json"), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write()
	if err := os.WriteFile(filepath.Join(root, "list.txt"), []byte(fmt.Sprintf("root=0,1,0,2 dxbc/%s.dxbc%c", hash, 10)), 0600); err != nil {
		t.Fatal(err)
	}
	lines, files, first, err := computeArchive(root)
	if err != nil || len(lines) != 1 || len(files) != 1 {
		t.Fatal(lines, files, err)
	}
	if _, err = BytecodeStage(code); err == nil {
		t.Fatal("D3D11 path accepted DXIL")
	}
	manifest["source_evidence"] = "changed"
	write()
	_, _, second, err := computeArchive(root)
	if err != nil || first == second {
		t.Fatal("manifest not in identity", err)
	}
	id := Identity{Backend: computeBackend, Game: "nap", D3D12SHA256: "one", D3D12CoreSHA256: "core"}
	before := Key(id)
	id.D3D12CoreSHA256 = "changed"
	if Key(id) == before {
		t.Fatal("VKD3D core not in identity")
	}
	manifest["programs"].([]any)[0].(map[string]any)["counts"] = []int{0, 2, 0, 2}
	write()
	if _, _, _, err = computeArchive(root); err == nil {
		t.Fatal("root key/count mismatch accepted")
	}
}
