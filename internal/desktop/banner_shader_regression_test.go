package desktop

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/busyoGG/hoyo-center/internal/shader"
	"github.com/egoist/mygo/ui"
)

func TestGameBannerOnlyTopCornersRounded(t *testing.T) {
	a := fixtureApp(t)
	for _, mode := range []string{"dark", "light"} {
		a.theme.Mode = mode
		tt := ui.NewTester(a.View, 1200, 1000)
		r, ok := tt.Find("游戏横幅")
		if !ok {
			t.Fatal("banner missing")
		}
		img := tt.Image()
		bottom := int(r.Y+r.H) - 2
		left, right := int(r.X)+2, int(r.X+r.W)-3
		middle := int(r.X + r.W/2)
		want := img.RGBAAt(middle, bottom)
		near := func(x int) bool {
			c := img.RGBAAt(x, bottom)
			for _, pair := range [][2]uint8{{c.R, want.R}, {c.G, want.G}, {c.B, want.B}, {c.A, want.A}} {
				d := int(pair[0]) - int(pair[1])
				if d < -3 || d > 3 {
					return false
				}
			}
			return true
		}
		if img.RGBAAt(left, int(r.Y)+2) != img.RGBAAt(left-2, int(r.Y)+2) {
			t.Fatal(mode, "banner top corner lost rounding")
		}
		if !near(left) || !near(right) {
			t.Fatal(mode, "banner bottom still rounded", r, img.RGBAAt(left, bottom), want, img.RGBAAt(right, bottom))
		}
		if path := os.Getenv("HOYO_BANNER_PREVIEW"); path != "" {
			f, err := os.Create(path + "-" + mode + ".png")
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, img)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestShaderSelectionRestoresInputs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	a := fixtureApp(t)
	a.shaderGame = "hkrpg"
	id := shader.Identity{Game: "hkrpg", GameVersion: "4.7", ArchiveSHA256: strings.Repeat("a", 64)}
	dir := filepath.Join(home, "library")
	archive := filepath.Join(home, ".cache", "hoyo_center", "data", "shaders", id.Game, id.GameVersion, id.ArchiveSHA256)
	for path := range map[string]bool{filepath.Join(archive, "pre-raster-chains.txt"): true, filepath.Join(dir, "compile_pairs.exe"): true} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	row := shader.Result{State: "ready", Key: shader.Key(id), Identity: id, Directory: dir, Finished: time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)}
	p := a.shaderState("hkrpg")
	p.published = []shader.Result{row}
	p.archive = "/previous-library"
	p.probe = "/previous-probe"
	tt := ui.NewTester(func(c *ui.Context) { a.colors(c); a.renderShader(c, "hkrpg") }, 1100, 1000)
	if err := tt.Click("4.7 · 12-04 12:00 · " + row.Key[:12]); err != nil {
		t.Fatal(err)
	}
	if p.archive != archive || p.probe != filepath.Join(dir, "compile_pairs.exe") || p.confirmEnable || p.busy {
		t.Fatal("selection failed to restore inputs safely", p.archive, p.probe)
	}
	if !tt.HasText("尚未检查当前兼容性，未启用") {
		t.Fatal("selection claimed compatibility or activation", tt.Texts())
	}
}
