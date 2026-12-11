//go:build linux && !android && (amd64 || arm64)

package ui

import (
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/gpu/gl"
	"github.com/egoist/mygo/internal/gpu/vulkan"
	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// The reveal uses two cached GPU canvases and an expanding circular clip.
// Render real animation frames on both backends and compare against software.
func TestThemeRevealGPU(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const size = 160
	var begin func()
	tt := NewTester(func() {
		light := NewSignal(false)
		ctx := Current()
		begin = func() { ctx.RevealTheme(24, 140, 900*time.Millisecond, func() { light.Set(true) }) }
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(func() style.Color {
			if light.Get() {
				return style.RGB(230, 220, 210)
			}
			return style.RGB(20, 30, 40)
		}))
	}, size, size)
	begin()
	tt.Frame()
	tt.Frame()
	reveal, ok := tt.e.themeReveal.(*themeReveal)
	if !ok || reveal.old == nil || reveal.target == nil {
		t.Fatal("two snapshots were not created")
	}
	old, target := reveal.old, reveal.target
	oldVersion, targetVersion := old.Version(), target.Version()
	layouts := tt.e.stats.Frames

	type renderer interface {
		Render(*scene.Scene) ([]byte, error)
		Release()
	}
	renderers := make(map[string]renderer)
	vk, err := vulkan.NewOffscreen()
	if err != nil {
		t.Logf("Vulkan unavailable: %v", err)
	} else {
		renderers["Vulkan"] = vk
		defer vk.Release()
	}
	ogl, err := gl.NewOffscreen(false, size, size)
	if err != nil {
		t.Logf("OpenGL unavailable: %v", err)
	} else {
		renderers["OpenGL"] = ogl
		defer ogl.Release()
	}
	if len(renderers) == 0 {
		t.Skip("no GPU renderer available")
	}

	for _, elapsed := range []time.Duration{150 * time.Millisecond, 210 * time.Millisecond} {
		tt.Advance(elapsed)
		if reveal.old != old || reveal.target != target || old.Version() != oldVersion || target.Version() != targetVersion {
			t.Fatal("snapshots changed during the transition")
		}
		if tt.e.stats.Frames != layouts {
			t.Fatal("underlying UI repainted during the transition")
		}
		frame := tt.h.last
		want := raster.NewImage(size, size)
		raster.Render(want, frame)
		for name, out := range renderers {
			got, err := out.Render(frame)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			for y := 8; y < size; y += 16 {
				for x := 8; x < size; x += 16 {
					p := 4 * (y*size + x)
					for c := 0; c < 4; c++ {
						d := int(got[p+c]) - int(want.Pix[p+c])
						if d < 0 {
							d = -d
						}
						if d > 12 {
							t.Fatalf("%s frame %s pixel (%d,%d) channel %d differs by %d", name, elapsed, x, y, c, d)
						}
					}
				}
			}
		}
	}
	tt.Advance(800 * time.Millisecond)
	if tt.e.themeReveal != nil {
		t.Fatal("transition did not finish")
	}
}
