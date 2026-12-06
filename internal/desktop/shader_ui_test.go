package desktop

import (
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/busyoGG/hoyo-center/internal/shader"
	"github.com/egoist/mygo/ui"
)

func TestShaderPageCatalogueAndReturn(t *testing.T) {
	a := fixtureApp(t)
	a.shaderGame = "hkrpg"
	p := a.shaderState("hkrpg")
	id := shader.Identity{Game: "hkrpg", GameVersion: "4.7"}
	p.published = []shader.Result{{State: "ready", Key: "demo-key", Identity: id, Directory: "/fixture-only/library", Finished: time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)}}
	tt := ui.NewTester(func(c *ui.Context) {
		a.colors(c)
		ui.Column(c).Fill().Background(c.Theme().Background).Children(func() { a.renderShader(c, "hkrpg") })
	}, 1100, 1000)
	for _, s := range []string{"着色器预热", "刷新已发布任务", "构建并验证", "4.7 · 12-04 12:00 · demo-key"} {
		if !tt.HasText(s) {
			t.Fatal("missing", s)
		}
	}
	if e := tt.Click("4.7 · 12-04 12:00 · demo-key"); e != nil {
		t.Fatal(e)
	}
	if p.result.Directory != "/fixture-only/library" || !tt.HasText("检查缓存状态") || !tt.HasText("已选历史任务 · 尚未检查当前兼容性，未启用") {
		t.Fatal("selection must not enable or claim validation")
	}
	if e := tt.Click("检查缓存状态"); e != nil {
		t.Fatal(e)
	}
	if p.busy || !tt.HasText("请先选择对应归档与预热工具，以核对当前身份") {
		t.Fatal("missing inputs should not start task")
	}
	if path := os.Getenv("HOYO_SHADER_PREVIEW"); path != "" {
		for _, mode := range []string{"light", "dark"} {
			a.theme.Mode = mode
			tt.Frame()
			f, e := os.Create(path + "-" + mode + ".png")
			if e != nil {
				t.Fatal(e)
			}
			e = png.Encode(f, tt.Image())
			f.Close()
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	if e := tt.Click("‹ 返回游戏详情"); e != nil {
		t.Fatal(e)
	}
	if a.shaderGame != "" {
		t.Fatal("return did not close page")
	}
}
func TestShaderPageD3D12ComputeScope(t *testing.T) {
	a := fixtureApp(t)
	a.shaderGame = "nap"
	tt := ui.NewTester(func(c *ui.Context) { a.renderShader(c, "nap") }, 1100, 1000)
	if !tt.HasText("含 roots.json 的归档走计算 PSO") {
		t.Fatal("missing D3D12 state")
	}
	_ = tt.Click("构建并验证")
	if a.shaderState("nap").busy {
		t.Fatal("D3D12 entered D3D11 runner")
	}
}
