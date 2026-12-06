package shader

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNAPDX11RequiresExplicitBackendAndProfile(t *testing.T) {
	root := t.TempDir()
	if ok, err := napDX11Archive(root); err != nil || ok {
		t.Fatal(ok, err)
	}
	if err := os.WriteFile(filepath.Join(root, "backend.json"), []byte(`{"version":1,"backend":"d3d11-v1","game":"nap"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if ok, err := napDX11Archive(root); err != nil || !ok {
		t.Fatal(ok, err)
	}
	p := bindingProfile()
	p.Game = "nap"
	id := Identity{Game: "nap", Backend: D3D11Backend}
	if _, err := BindProfile(p, id); err == nil {
		t.Fatal("accepted implicit API")
	}
	p.Method.Arguments = []string{"-force-d3d11"}
	if _, err := BindProfile(p, id); err != nil {
		t.Fatal(err)
	}
	p.Method.Arguments = append(p.Method.Arguments, "-use-d3d12")
	if _, err := BindProfile(p, id); err == nil {
		t.Fatal("accepted conflicting DX12 profile")
	}
}
