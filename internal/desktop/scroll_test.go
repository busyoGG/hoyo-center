package desktop

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Check actual native paint/input: idle hides, wheel reveals, fade hides again,
// and approaching the edge enables the native draggable thumb.
func TestQuietScrollNativeIndicator(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(map[bool]string{false: "light", true: "dark"}[dark], func(t *testing.T) {
			var pos ui.ScrollState
			var bar ui.Element
			tt := ui.NewTester(func(c *ui.Context) {
				theme := ui.LightTheme()
				if dark {
					theme = ui.DarkTheme()
				}
				c.SetTheme(theme)
				ui.Box(c).Fill().Background(theme.Background).Children(func() {
					bar = desktopScroll(c, &pos).Fill()
					bar.Children(func() { ui.Box(c).Width(200).Height(1200).Background(theme.Background) })
				})
			}, 320, 240)
			copyImage := func() *image.RGBA {
				img := tt.Image()
				clone := image.NewRGBA(img.Bounds())
				copy(clone.Pix, img.Pix)
				return clone
			}
			idle := copyImage()
			changed := func(img *image.RGBA) bool {
				for y := 25; y < 210; y++ {
					for x := 303; x < 317; x++ {
						if img.RGBAAt(x, y) != idle.RGBAAt(x, y) {
							return true
						}
					}
				}
				return false
			}
			tt.Move(100, 100)
			if changed(copyImage()) {
				t.Fatal("hovering page revealed scrollbar")
			}
			tt.Scroll(100, 100, 0, 100)
			if pos.Y <= 0 || !changed(copyImage()) {
				t.Fatal("scroll did not move content and reveal indicator")
			}
			tt.Advance(1100 * time.Millisecond)
			if changed(copyImage()) {
				t.Fatal("indicator did not fade out")
			}
			tt.Move(312, 80)
			tt.Advance(150 * time.Millisecond)
			if !changed(copyImage()) {
				t.Fatal("approaching edge did not reveal thumb")
			}
			before := pos.Y
			tt.Press(310, 75)
			tt.Move(310, 150)
			tt.Release(310, 150)
			if pos.Y <= before {
				t.Fatal("native thumb no longer drags")
			}
			_ = bar
		})
	}
}
