package shader

import (
	"context"
	"github.com/busyoGG/hoyo-center/internal/launch"
	"testing"
)

func TestNapDX12SkipsOldPrewarmActivation(t *testing.T) {
	p := bindingProfile()
	p.Game = "nap"
	p.Method.Arguments = []string{"-use-d3d12"}
	for _, backend := range []string{D3D11Backend, "d3d12-graphics-v1", "d3d12-compute-v1"} {
		if err := CheckProfileAPI(p, Identity{Game: "nap", Backend: backend}); err == nil {
			t.Fatal("DX12 activation accepted", backend)
		}
	}
	snap := launch.Snapshot{Profile: p, Command: launch.Command{Environment: map[string]string{"EXAMPLE": "unchanged"}}}
	got, err := prepareActivatedLaunch(context.Background(), t.TempDir(), snap, nil, nil)
	if err != nil || got.Command.Environment["EXAMPLE"] != "unchanged" || len(got.Command.Environment) != 1 {
		t.Fatal(got, err)
	}
}
