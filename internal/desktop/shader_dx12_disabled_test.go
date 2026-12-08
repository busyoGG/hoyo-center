package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/busyoGG/hoyo-center/internal/shader"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestNapDX12DisablesPrecompile(t *testing.T) {
	a, s := launchFixture(t)
	profile := launch.ScriptProfile("nap")
	profile.Method = launch.Method{Kind: "compatibility", Compatibility: launch.NewCompatibility()}
	profile.Method.Arguments = []string{"-use-d3d12"}
	s.profiles["nap"] = []launch.Profile{profile}
	s.defaults["nap"] = profile.ID
	a.shaderGame = "nap"
	a.shaderState("nap").advanced = true
	p := a.shaderState("nap")
	p.result = shader.Result{State: "ready", Identity: shader.Identity{Game: "nap", Backend: shader.D3D11Backend}}
	tt := ui.NewTester(func(c *ui.Context) { a.renderShader(c, "nap") }, 1100, 1400)
	if !tt.HasText(napDX12PrecompileDisabled) {
		t.Fatal(tt.Texts())
	}
	for _, label := range []string{"构建并验证", "启用到当前方案…"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		if p.busy || p.confirmEnable {
			t.Fatal("DX12 started prewarm")
		}
	}
	a.startShader("nap")
	a.enableShader("nap")
	if p.busy || p.confirmEnable || p.message != napDX12PrecompileDisabled {
		t.Fatal("handler bypassed DX12 block")
	}
	s.profiles["nap"][0].Method.Arguments = []string{"-force-d3d11"}
	if a.shaderPrecompileBlocked("nap") {
		t.Fatal("DX11 blocked")
	}
	s.profiles["nap"][0].Method.Arguments = []string{"-force-d3d12"}
	if !a.shaderPrecompileBlocked("nap") || a.shaderPrecompileBlocked("hk4e") {
		t.Fatal("wrong game/API detection")
	}
}
