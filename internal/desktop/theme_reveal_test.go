package desktop

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func saveThemeFrame(t *testing.T, name string, img image.Image) {
	t.Helper()
	dir := os.Getenv("HOYO_DESKTOP_TEST_SCREENSHOTS")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func themeColorDistance(a, b color.RGBA) int {
	abs := func(x int) int {
		if x < 0 {
			return -x
		}
		return x
	}
	return abs(int(a.R)-int(b.R)) + abs(int(a.G)-int(b.G)) + abs(int(a.B)-int(b.B))
}

// Compare real rendered pixels against the two settled appearances. The
// changing area must grow from the actual appearance button in both directions.
func assertRevealFrame(t *testing.T, before, mid, after *image.RGBA, button ui.Rect) {
	t.Helper()
	x0, y0 := float64(button.X+button.W/2), float64(button.Y+button.H/2)
	far := math.Hypot(math.Max(x0, float64(before.Bounds().Dx())-x0), math.Max(y0, float64(before.Bounds().Dy())-y0))
	nearNew, farOld := 0, 0
	for y := 20; y < before.Bounds().Dy()-20; y += 13 {
		for x := 20; x < before.Bounds().Dx()-20; x += 13 {
			a, b, m := before.RGBAAt(x, y), after.RGBAAt(x, y), mid.RGBAAt(x, y)
			if themeColorDistance(a, b) < 50 {
				continue
			}
			d := math.Hypot(float64(x)-x0, float64(y)-y0) / far
			if d < 0.28 && themeColorDistance(m, b) < 15 {
				nearNew++
			}
			if d > 0.55 && themeColorDistance(m, a) < 15 {
				farOld++
			}
		}
	}
	if nearNew < 10 || farOld < 10 {
		t.Fatalf("reveal did not expand from button: %d nearby pixels reached new theme, %d distant pixels retained old theme", nearNew, farOld)
	}
}

func TestThemeReveal(t *testing.T) {
	a := fixtureApp(t)
	a.theme.Mode = "dark"
	builds := 0
	tt := ui.NewTester(func() { builds++; a.View() }, 1200, 1000)
	button, ok := tt.Find("外观设置")
	if !ok {
		t.Fatal("appearance button missing")
	}
	for _, step := range []struct{ label, mode string }{{"浅色", "light"}, {"深色", "dark"}} {
		before := tt.Image()
		if err := tt.Click("外观设置"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click(step.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame() // paint the target appearance into the second snapshot
		tt.Advance(150 * time.Millisecond)
		mid := tt.Image()
		saveThemeFrame(t, step.mode+"-transition", mid)
		if a.theme.Mode != step.mode {
			t.Fatalf("mode = %q, want %q", a.theme.Mode, step.mode)
		}
		tt.Advance(800 * time.Millisecond)
		after := tt.Image()
		saveThemeFrame(t, step.mode+"-settled", after)
		assertRevealFrame(t, before, mid, after, button)
	}
	if builds != 1 {
		t.Fatalf("appearance transition rebuilt the view %d times", builds)
	}
}

func TestThemeRevealReducedMotionAndResize(t *testing.T) {
	a := fixtureApp(t)
	tt := ui.NewTester(func() { a.View() }, 1200, 1000)
	tt.SetReduceMotion(true)
	if err := tt.Click("外观设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("浅色"); err != nil {
		t.Fatal(err)
	}
	if a.theme.Mode != "light" {
		t.Fatal("reduced motion did not apply the appearance immediately")
	}
	tt.SetReduceMotion(false)
	if err := tt.Click("外观设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("深色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	tt.Resize(960, 720)
	if a.theme.Mode != "dark" {
		t.Fatal("resize lost the selected appearance")
	}
	if got := tt.Image().Bounds().Size(); got != image.Pt(960, 720) {
		t.Fatalf("resize produced image %v", got)
	}
}

func TestThemeRevealFollowsSystemInAutoMode(t *testing.T) {
	a := fixtureApp(t)
	a.running = true
	a.theme.Mode = "auto"
	a.systemDark = true
	tt := ui.NewTester(func() { a.View() }, 1200, 1000)
	button, ok := tt.Find("外观设置")
	if !ok {
		t.Fatal("appearance button missing")
	}
	before := tt.Image()
	a.systemAppearanceChanged(false)
	tt.Frame()
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	mid := tt.Image()
	tt.Advance(800 * time.Millisecond)
	after := tt.Image()
	if a.appearanceDark() {
		t.Fatal("auto mode did not follow light system appearance")
	}
	assertRevealFrame(t, before, mid, after, button)
}

func TestThemeRevealRapidRequests(t *testing.T) {
	t.Run("manual before next frame", func(t *testing.T) {
		a := fixtureApp(t)
		tt := ui.NewTester(func() { a.View() }, 1200, 1000)
		a.revealAppearance("light")
		a.revealAppearance("dark")
		tt.Advance(time.Second)
		if a.theme.Mode != "dark" {
			t.Fatalf("latest choice was dark, got %q", a.theme.Mode)
		}
	})
	t.Run("system before next frame", func(t *testing.T) {
		a := fixtureApp(t)
		a.running = true
		a.theme.Mode = "auto"
		a.systemDark = true
		tt := ui.NewTester(func() { a.View() }, 1200, 1000)
		a.systemAppearanceChanged(false)
		a.systemAppearanceChanged(true)
		tt.Advance(time.Second)
		if !a.systemDark {
			t.Fatal("latest system appearance was dark")
		}
	})
	t.Run("reverse active animation", func(t *testing.T) {
		a := fixtureApp(t)
		tt := ui.NewTester(func() { a.View() }, 1200, 1000)
		before := tt.Image()
		a.revealAppearance("light")
		tt.Frame()
		tt.Frame()
		tt.Advance(150 * time.Millisecond)
		a.revealAppearance("dark")
		tt.Frame()
		tt.Frame()
		tt.Advance(time.Second)
		if a.theme.Mode != "dark" {
			t.Fatalf("latest choice was dark, got %q", a.theme.Mode)
		}
		if themeColorDistance(before.RGBAAt(500, 500), tt.Image().RGBAAt(500, 500)) > 15 {
			t.Fatal("final appearance did not return to dark")
		}
	})
}
