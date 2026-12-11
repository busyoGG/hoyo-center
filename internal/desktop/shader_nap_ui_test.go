package desktop

import (
	"image/png"
	"os"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/shader"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestShaderPageNapComputeRouteReadyWithoutEnable(t *testing.T) {
	a := fixtureApp(t)
	a.shaderGame = "nap"
	a.shaderState("nap").advanced = true
	p := a.shaderState("nap")
	p.archive = "/fixture/roots"
	p.probe = "/fixture/compile_compute.exe"
	p.result = shader.Result{State: "ready", Key: "compute-key", Directory: "/fixture/compute-library", Identity: shader.Identity{Game: "nap", GameVersion: "3.4.0"}}
	tt := ui.NewTester(func() {
		a.colors()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() { a.renderShader("nap") })
	}, 1100, 1000)
	for _, want := range []string{"含 roots.json 的归档走计算 PSO", "构建并验证", "检查缓存状态"} {
		if !tt.HasText(want) {
			t.Fatal("missing", want)
		}
	}
	for _, forbidden := range []string{"启用到当前方案…", "停用当前方案"} {
		if tt.HasText(forbidden) {
			t.Fatal("compute-only nap page must not offer activation:", forbidden)
		}
	}
	if e := tt.Click("构建并验证"); e != nil {
		t.Fatal(e)
	}
	if p.confirmEnable {
		t.Fatal("compute-only page offered activation")
	}
	if path := os.Getenv("HOYO_SHADER_PREVIEW"); path != "" {
		f, e := os.Create(path)
		if e != nil {
			t.Fatal(e)
		}
		if e = png.Encode(f, tt.Image()); e != nil {
			t.Fatal(e)
		}
		f.Close()
	}
}

func TestShaderPageNapGraphicsRouteOffersActivationWithCoverageNote(t *testing.T) {
	a := fixtureApp(t)
	a.shaderGame = "nap"
	a.shaderState("nap").advanced = true
	p := a.shaderState("nap")
	p.archive = "/fixture/graphics"
	p.probe = "/fixture/compile_graphics.exe"
	p.result = shader.Result{State: "ready", Key: "graphics-key", Directory: "/fixture/graphics-library",
		Identity: shader.Identity{Game: "nap", GameVersion: "3.0.0", Backend: "d3d12-graphics-v1"},
		Coverage: "graphics PSO from a read-only runtime capture; pipelines absent from the capture stay uncovered"}
	tt := ui.NewTester(func() {
		a.colors()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() { a.renderShader("nap") })
	}, 1100, 1400)
	for _, want := range []string{"含 graphics.json 的归档走图形 PSO", "未抓取的管线保持未覆盖", "启用到当前方案…"} {
		if !tt.HasText(want) {
			t.Fatal("missing", want)
		}
	}
	if path := os.Getenv("HOYO_SHADER_PREVIEW"); path != "" {
		f, e := os.Create(path)
		if e != nil {
			t.Fatal(e)
		}
		if e = png.Encode(f, tt.Image()); e != nil {
			t.Fatal(e)
		}
	}
}

func TestShaderPageNapDX11Route(t *testing.T) {
	a := fixtureApp(t)
	a.shaderGame = "nap"
	a.shaderState("nap").advanced = true
	p := a.shaderState("nap")
	p.archive = "/fixture/dx11"
	p.probe = "/fixture/compile_pairs.exe"
	p.result = shader.Result{State: "ready", Directory: "/fixture/library", Identity: shader.Identity{Game: "nap", Backend: shader.D3D11Backend, GameVersion: "3.4.0"}}
	tt := ui.NewTester(func() {
		a.colors()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { a.renderShader("nap") })
	}, 1100, 1400)
	for _, want := range []string{"不依赖游玩录制", "启用到当前方案…", "检查缓存状态"} {
		if !tt.HasText(want) {
			t.Fatal("missing", want)
		}
	}
	if p.busy || p.confirmEnable {
		t.Fatal("rendering activated a task")
	}
}
