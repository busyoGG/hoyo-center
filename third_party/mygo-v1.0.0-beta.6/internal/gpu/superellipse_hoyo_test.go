//go:build linux && !android && (amd64 || arm64)

package gpu_test

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/gpu/gl"
	"github.com/egoist/mygo/internal/gpu/vulkan"
	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/scene"
)

// The same fitted superellipse must reach the GPU for card fills, clipped
// content, borders and images. Compare each backend with the CPU renderer.
func TestHoyoSuperellipseRenderers(t *testing.T) {
	white := scene.Color{R: 255, G: 255, B: 255, A: 255}
	black := scene.Color{A: 255}
	r := scene.Uniform(20)
	image := make([]byte, 8*8*4)
	for i := range image {
		image[i] = 255
	}
	s := &scene.Scene{Width: 400, Height: 220, Clear: black}
	fill := scene.Rect{X: 16, Y: 16, W: 160, H: 80}
	clip := scene.Rect{X: 216, Y: 16, W: 160, H: 80}
	border := scene.Rect{X: 16, Y: 120, W: 160, H: 80}
	picture := scene.Rect{X: 216, Y: 120, W: 160, H: 80}
	s.Ops = []scene.Op{
		{Kind: scene.OpFill, Rect: fill, Radii: r, Continuous: true, Color: white},
		{Kind: scene.OpPushClip, Rect: clip, Radii: r, Continuous: true},
		{Kind: scene.OpFill, Rect: clip, Color: white},
		{Kind: scene.OpPopClip},
		{Kind: scene.OpFill, Rect: border, Radii: r, Continuous: true, Color: black, Border: scene.Uniform(3), BorderColor: white},
		{Kind: scene.OpImage, Rect: picture, Radii: r, Continuous: true, Image: scene.NewImageRGBA(8, 8, image), Src: scene.Rect{W: 8, H: 8}},
	}
	want := raster.NewImage(s.Width, s.Height)
	raster.Render(want, s)
	compare := func(t *testing.T, got []byte) {
		t.Helper()
		if len(got) != len(want.Pix) {
			t.Fatalf("unexpected pixel length %d", len(got))
		}
		worst, wrong, at := 0, 0, 0
		for i := 0; i < len(got); i += 4 {
			delta := 0
			for j := 0; j < 4; j++ {
				d := int(got[i+j]) - int(want.Pix[i+j])
				if d < 0 {
					d = -d
				}
				if d > delta {
					delta = d
				}
			}
			if delta > worst {
				worst, at = delta, i/4
			}
			if delta > 2 {
				wrong++
			}
		}
		if worst > 24 || wrong*200 > s.Width*s.Height {
			t.Fatalf("GPU differs from CPU: max=%d at (%d,%d), %d pixels differ by more than 2", worst, at%s.Width, at/s.Width, wrong)
		}
	}
	t.Run("Vulkan", func(t *testing.T) {
		out, err := vulkan.NewOffscreen()
		if err != nil {
			t.Skipf("Vulkan unavailable: %v", err)
		}
		defer out.Release()
		t.Log(out.Info())
		pix, err := out.Render(s)
		if err != nil {
			t.Fatal(err)
		}
		compare(t, pix)
	})
	for _, es := range []bool{false, true} {
		name := "OpenGL"
		if es {
			name = "OpenGL ES"
		}
		t.Run(name, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			out, err := gl.NewOffscreen(es, s.Width, s.Height)
			if err != nil {
				t.Skipf("OpenGL unavailable: %v", err)
			}
			defer out.Release()
			t.Log(out.Info())
			pix, err := out.Render(s)
			if err != nil {
				t.Fatal(err)
			}
			compare(t, pix)
		})
	}
}
