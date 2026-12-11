package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestFeatureIconRenderedCoverage(t *testing.T) {
	kinds := []string{"broadcast", "photo", "growth", "income", "shader", "clock", "trophy", "person", "gift", "weapon", "star", "ticket", "coin", "refresh", "save", "trash", "overview", "note", "item", "energy", "calendar"}
	for _, mode := range []string{"dark", "light"} {
		a := fixtureApp(t)
		a.theme.Mode = mode
		tt := ui.NewTester(func() {
			a.colors()
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
				for _, kind := range kinds {
					featureIcon(kind, 32, s.Palette.Text)
				}
			})
		}, 32, float32(len(kinds)*32))
		im := tt.Image()
		for i, kind := range kinds {
			bg := im.At(0, i*32)
			different := false
			for y := i * 32; y < (i+1)*32; y++ {
				for x := 0; x < 32; x++ {
					r, g, b, al := im.At(x, y).RGBA()
					br, bg, bb, ba := bg.RGBA()
					if r != br || g != bg || b != bb || al != ba {
						different = true
					}
				}
			}
			if !different {
				t.Fatal("invisible functional icon", mode, kind)
			}
		}
		if dir := os.Getenv("HOYO_FUNCTION_ICONS_PREVIEW"); dir != "" {
			os.MkdirAll(dir, 0700)
			f, e := os.Create(filepath.Join(dir, mode+".png"))
			if e != nil {
				t.Fatal(e)
			}
			e = png.Encode(f, im)
			f.Close()
			if e != nil {
				t.Fatal(e)
			}
		}
	}
}
