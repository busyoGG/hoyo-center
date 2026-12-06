package gpu

import (
	"github.com/egoist/mygo/internal/scene"
	"testing"
)

func TestDirectClipMask(t *testing.T) {
	mask := scene.NewImageRGBA(40, 30, make([]byte, 40*30*4))
	base := []scene.ClipShape{{Rect: scene.Rect{W: 100, H: 100}}, {Rect: scene.Rect{X: 10, Y: 20, W: 40, H: 30}, Mask: mask, MaskSrc: scene.Rect{W: 40, H: 30}, MaskVersion: mask.Version()}}
	b := Builder{clipShapes: base}
	img, area, ok := b.directClipMask()
	if !ok || img != mask || area != ([4]float32{10, 20, 40, 30}) {
		t.Fatal(img, area, ok)
	}
	for _, name := range []string{"fractional-scissor", "fractional-mask", "rounded", "two-masks", "scale", "cropped-source", "gradient"} {
		t.Run(name, func(t *testing.T) {
			shapes := append([]scene.ClipShape(nil), base...)
			switch name {
			case "fractional-scissor":
				shapes[0].Rect.X = .25
			case "fractional-mask":
				shapes[1].Rect.Y += .5
			case "rounded":
				shapes[0].Radii[0] = 8
			case "two-masks":
				shapes = append(shapes, shapes[1])
			case "scale":
				shapes[1].Transform = scene.Scaling(2, 2)
			case "cropped-source":
				shapes[1].MaskSrc.W = 20
			case "gradient":
				shapes[0].Paint = scene.PaintLinear
			}
			b.clipShapes = shapes
			if _, _, ok := b.directClipMask(); ok {
				t.Fatal("must use composite coverage")
			}
		})
	}
	b.clipShapes = append([]scene.ClipShape(nil), base...)
	b.clipShapes[1].Transform = scene.Translation(0, -10)
	_, area, ok = b.directClipMask()
	if !ok || area[1] != 10 {
		t.Fatal(area, ok)
	}
}
