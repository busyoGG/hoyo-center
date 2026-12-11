package desktop

import (
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/busyoGG/hoyo-center/internal/shader"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestShaderPageCatalogueAndReturn(t *testing.T) {
	a := fixtureApp(t)
	a.shaderGame = "hkrpg"
	p := a.shaderState("hkrpg")
	id := shader.Identity{Game: "hkrpg", GameVersion: "4.7"}
	id.ArchiveSHA256 = strings.Repeat("a", 64)
	key := shader.Key(id)
	label := "4.7 · 12-04 12:00 · " + key[:12]
	p.published = []shader.Result{{State: "ready", Key: key, Identity: id, Directory: "/fixture-only/library", Finished: time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)}}
	tt := ui.NewTester(func() {
		a.colors()
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background)).Children(func() { a.renderShader("hkrpg") })
	}, 1100, 1000)
	for _, s := range []string{"着色器预热", "刷新已发布任务", "构建并验证", label} {
		if !tt.HasText(s) {
			t.Fatal("missing", s)
		}
	}
	if tt.HasText("选择阶段归档…") || tt.HasText("选择预热工具…") {
		t.Fatal("manual inputs should be collapsed by default")
	}
	if e := tt.Click("高级选项 ›"); e != nil {
		t.Fatal(e)
	}
	if !tt.HasText("选择阶段归档…") || !tt.HasText("选择预热工具…") {
		t.Fatal("advanced options should expose manual inputs")
	}
	if e := tt.Click("高级选项 ‹"); e != nil {
		t.Fatal(e)
	}
	if path := os.Getenv("HOYO_SHADER_PREVIEW"); path != "" {
		for _, mode := range []string{"light", "dark"} {
			a.theme.Mode = mode
			for _, width := range []int{1100, 620} {
				preview := ui.NewTester(func() {
					a.colors()
					ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background)).Children(func() { a.renderShader("hkrpg") })
				}, float32(width), 1000)
				suffix := ""
				if width == 620 {
					suffix = "-narrow"
				}
				f, e := os.Create(path + "-" + mode + suffix + ".png")
				if e != nil {
					t.Fatal(e)
				}
				e = png.Encode(f, preview.Image())
				f.Close()
				if e != nil {
					t.Fatal(e)
				}
			}
		}
	}
	if e := tt.Click(label); e != nil {
		t.Fatal(e)
	}
	if p.result.Directory != "/fixture-only/library" || !tt.HasText("检查缓存状态") || !tt.HasText("未找到该库的阶段归档；请选择对应归档后重试") {
		t.Fatal("selection must not enable or claim validation")
	}
	if e := tt.Click("检查缓存状态"); e != nil {
		t.Fatal(e)
	}
	if p.busy || !tt.HasText("未找到该库的阶段归档；请选择对应归档后重试") {
		t.Fatal("missing inputs should not start task")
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
	a.shaderState("nap").advanced = true
	tt := ui.NewTester(func() { a.renderShader("nap") }, 1100, 1000)
	if !tt.HasText("含 roots.json 的归档走计算 PSO") {
		t.Fatal("missing D3D12 state")
	}
	_ = tt.Click("构建并验证")
	if a.shaderState("nap").busy {
		t.Fatal("D3D12 entered D3D11 runner")
	}
}
