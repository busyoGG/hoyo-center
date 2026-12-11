package desktop

import (
	"image"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Check actual native paint/input: idle hides, wheel reveals, fade hides again,
// and approaching the edge enables the native draggable thumb.
func TestQuietScrollNativeIndicator(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(map[bool]string{false: "light", true: "dark"}[dark], func(t *testing.T) {
			// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
			var pos *ui.ScrollState
			var bar ui.Element
			tt := ui.NewTester(func() {
				c := ui.Current()
				theme := ui.LightTheme()
				if dark {
					theme = ui.DarkTheme()
				}
				c.SetTheme(theme)
				// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Background)).Children(func() {
					bar = desktopScroll(&pos).Style(s.Width(s.Fill), s.Height(s.Fill))
					bar.Children(func() {
						// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(s.Width(200), s.Height(1200), s.Background(theme.Background))
					})
				})
			}, 320, 240)
			copyImage := func() *image.RGBA {
				img := tt.Image()
				clone := image.NewRGBA(img.Bounds())
				copy(clone.Pix, img.Pix)
				return clone
			}
			tt.Advance(1100 * time.Millisecond)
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
			tt.MoveTo(ui.Point{X: 100, Y: 100})
			if changed(copyImage()) {
				t.Fatal("hovering page revealed scrollbar")
			}
			tt.Scroll(ui.Point{X: 100, Y: 100}, 0, 100)
			tt.Advance(20 * time.Millisecond)
			if pos.Y() <= 0 || !changed(copyImage()) {
				t.Fatalf("scroll did not move content and reveal indicator: y=%v changed=%v", pos.Y(), changed(copyImage()))
			}
			tt.Advance(1100 * time.Millisecond)
			if changed(copyImage()) {
				t.Fatal("indicator did not fade out")
			}
			tt.MoveTo(ui.Point{X: 312, Y: 80})
			tt.Advance(150 * time.Millisecond)
			if !changed(copyImage()) {
				t.Fatal("approaching edge did not reveal thumb")
			}
			before := pos.Y()
			tt.Press(ui.Point{X: 310, Y: 75}, 0)
			tt.MoveTo(ui.Point{X: 310, Y: 150})
			tt.Release(ui.Point{X: 310, Y: 150})
			if pos.Y() <= before {
				t.Fatal("native thumb no longer drags")
			}
			_ = bar
		})
	}
}
