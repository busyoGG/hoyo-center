package desktop

import (
	"github.com/egoist/mygo/ui"
	"math"
)

// superellipsePath retains the previous n=3.5 corner geometry. Radii are
// conventional widget radii in top-left, top-right, bottom-right, bottom-left order.
func superellipsePath(r ui.Rect, radii [4]float32) *ui.Path {
	if r.W == r.H && r.W > 0 && radii[0] >= r.W/2 && radii[1] >= r.W/2 && radii[2] >= r.W/2 && radii[3] >= r.W/2 {
		return (&ui.Path{}).Circle(r.X+r.W/2, r.Y+r.H/2, r.W/2)
	}
	for i := range radii {
		radii[i] *= 1.5
	}
	factor := float32(1)
	for _, side := range [...]struct{ sum, limit float32 }{
		{radii[0] + radii[1], r.W}, {radii[3] + radii[2], r.W},
		{radii[0] + radii[3], r.H}, {radii[1] + radii[2], r.H},
	} {
		if side.sum > side.limit && side.sum > 0 {
			factor = min(factor, side.limit/side.sum)
		}
	}
	for i := range radii {
		radii[i] = max(radii[i]*factor, 0)
	}
	centers := [4][2]float32{{r.X + r.W - radii[1], r.Y + radii[1]}, {r.X + r.W - radii[2], r.Y + r.H - radii[2]}, {r.X + radii[3], r.Y + r.H - radii[3]}, {r.X + radii[0], r.Y + radii[0]}}
	p := &ui.Path{}
	for corner, center := range centers {
		e := radii[[4]int{1, 2, 3, 0}[corner]]
		for i := 0; i <= 64; i++ {
			theta := -math.Pi/2 + float64(corner)*math.Pi/2 + float64(i)*math.Pi/128
			co, si := math.Cos(theta), math.Sin(theta)
			x := center[0] + e*float32(math.Copysign(math.Pow(math.Abs(co), 2/3.5), co))
			y := center[1] + e*float32(math.Copysign(math.Pow(math.Abs(si), 2/3.5), si))
			if corner == 0 && i == 0 {
				p.MoveTo(x, y)
			} else {
				p.LineTo(x, y)
			}
		}
	}
	return p.Close()
}
