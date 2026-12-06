package ui

import (
	"github.com/egoist/mygo/internal/scene"
	"testing"
)

func TestSuperellipseRadiusCompensation(t *testing.T) {
	s := RoundedSuperellipse(Rect{W: 160, H: 80}, [4]float32{14, 14, 14, 14})
	if s.Extents != [4]float32{21, 21, 21, 21} {
		t.Fatal(s.Extents)
	}
	for _, pt := range [][2]float32{{.1, .1}, {5, 5}, {10, 2}, {40, 20}} {
		if s.Contains(pt[0], pt[1]) != s.Path().Contains(pt[0], pt[1]) {
			t.Fatal("paint/hit outline differs", pt)
		}
	}
	small := RoundedSuperellipse(Rect{W: 100, H: 20}, [4]float32{14, 14, 14, 14})
	if small.Extents[0] > 10 {
		t.Fatal("overlapping corners", small.Extents)
	}
	circle := RoundedSuperellipse(Rect{W: 40, H: 40}, [4]float32{100, 100, 100, 100})
	if !circle.IsCircle() || circle.Contains(1, 1) {
		t.Fatal("circle changed")
	}
}

// A clip bitmap doubles as a tinted image: its RGB must be premultiplied
// white, not black (alpha-only clips did not previously need RGB).
func TestSuperellipseSolidCoverageColor(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		tt := NewTester(func(c *Context) {
			theme := *c.Theme()
			theme.SuperellipseCorners = true
			c.SetTheme(&theme)
			Box(c).Size(100, 80).Radius(16).Background(Hex("#40a080")).Border(2, Hex("#f06020"))
		}, 120, 100)
		tt.SetScale(scale)
		img := tt.Image()
		center := img.RGBAAt(int(50*scale), int(40*scale))
		if center.R != 0x40 || center.G != 0xa0 || center.B != 0x80 || center.A != 255 {
			t.Fatal("tinted fill lost its color", scale, center)
		}
		border := img.RGBAAt(int(50*scale), int(scale))
		if border.R != 0xf0 || border.G != 0x60 || border.B != 0x20 {
			t.Fatal("border lost its color", scale, border)
		}
		for _, op := range tt.h.last.Ops {
			if op.Kind == scene.OpImage && op.Image != nil {
				for i := 0; i < len(op.Image.Pix); i += 4 {
					p := op.Image.Pix[i : i+4]
					if p[0] != p[3] || p[1] != p[3] || p[2] != p[3] {
						t.Fatal("coverage is not premultiplied white")
					}
				}
			}
		}
	}
}
