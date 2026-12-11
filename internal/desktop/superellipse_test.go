package desktop

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestSuperellipseGeometry(t *testing.T) {
	r := ui.Rect{X: 10, Y: 20, W: 100, H: 60}
	p := superellipsePath(r, [4]float32{12, 12, 12, 12})
	if p.Contains(10, 20) || !p.Contains(60, 50) || !p.Contains(60, 20.5) {
		t.Fatal("rounded outline does not contain the expected points")
	}
	banner := superellipsePath(r, [4]float32{12, 12, 0, 0})
	if banner.Contains(10.1, 20.1) || !banner.Contains(10.1, 79.9) {
		t.Fatal("banner must round only the top corners")
	}
	circle := superellipsePath(ui.Rect{W: 40, H: 40}, [4]float32{20, 20, 20, 20})
	if circle.Contains(1, 1) || !circle.Contains(20, 20) || !circle.Contains(20, 1) {
		t.Fatal("circular controls must remain circular")
	}
	narrow := superellipsePath(ui.Rect{W: 20, H: 10}, [4]float32{20, 20, 20, 20})
	bounds := narrow.Bounds()
	if bounds.X < -0.01 || bounds.Y < -0.01 || bounds.X+bounds.W > 20.01 || bounds.Y+bounds.H > 10.01 {
		t.Fatalf("fitted corners exceed bounds: %+v", bounds)
	}
}
