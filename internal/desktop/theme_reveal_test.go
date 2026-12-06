package desktop

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestThemeReveal(t *testing.T) {
	a := fixtureApp(t)
	a.theme.Mode = "dark"
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) { builds++; a.View(c) }, 1200, 1000)
	before := tt.Image().RGBAAt(1150, 30)
	a.theme.Mode = "light"
	tt.Frame()
	buildsBefore := builds
	tt.Advance(420 * time.Millisecond)
	if builds != buildsBefore {
		t.Fatal("animation rebuilt the view")
	}
	img := tt.Image()
	if img.RGBAAt(1150, 30) != before {
		t.Fatal("far corner changed before the circle reached it")
	}
	if img.RGBAAt(15, 900) == before {
		t.Fatal("origin area did not reveal the light theme")
	}
	if dir := os.Getenv("HOYO_THEME_REVEAL_PREVIEW"); dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, "midpoint.png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, img)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	tt.Advance(600 * time.Millisecond)
	if tt.Image().RGBAAt(1150, 30) == before {
		t.Fatal("far corner did not settle to the light theme")
	}
	// The reverse direction also expands from the same origin.
	a.theme.Mode = "dark"
	tt.Frame()
	tt.Advance(1050 * time.Millisecond)
	if tt.Image().RGBAAt(1150, 30) != before {
		t.Fatal("reverse reveal did not settle to dark")
	}
	tt.SetScale(2)
	a.theme.Mode = "light"
	tt.Frame()
	tt.Advance(420 * time.Millisecond)
	if tt.Image().RGBAAt(2300, 60) != before {
		t.Fatal("2x clip reached far corner too early")
	}
	tt.Advance(600 * time.Millisecond)
	a.theme.Mode = "dark"
	tt.Frame()
	tt.Advance(1050 * time.Millisecond)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.theme.Mode = "light"
	tt.Frame()
	if tt.Image().RGBAAt(2300, 60) == before {
		t.Fatal("ReduceMotion must switch immediately")
	}
}
