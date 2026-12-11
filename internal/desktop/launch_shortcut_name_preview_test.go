package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestLaunchShortcutNameDialogPreview(t *testing.T) {
	dir := os.Getenv("HOYO_SHORTCUT_PREVIEW")
	if dir == "" {
		t.Skip("explicit preview output")
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	for _, mode := range []string{"dark", "light"} {
		a, s := launchFixture(t)
		a.theme.Mode = mode
		p := launch.ScriptProfile("hk4e")
		s.profiles["hk4e"] = []launch.Profile{p}
		d := &launchShortcutDialog{app: a, game: "hk4e", profiles: []launch.Profile{p}, name: "原神", keywords: "ys, genshin, yuanshen", menu: true, executable: "/fixture/hoyo-center", locations: launch.Locations{Applications: "/示例/应用菜单", Desktop: "/示例/桌面"}}
		var err error
		d.filename, err = d.spec().Filename()
		if err != nil {
			t.Fatal(err)
		}
		if d.spec().Name() != "原神" {
			t.Fatal("custom name not propagated")
		}
		tt := ui.NewTester(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background)).Children(func() { d.view() })
		}, 660, 720)
		tt.Frame()
		tt.Frame()
		if !tt.HasText("快捷方式名称") || !tt.HasText("搜索关键词") {
			t.Fatal(tt.Texts())
		}
		f, e := os.Create(filepath.Join(dir, "name-dialog-"+mode+".png"))
		if e != nil {
			t.Fatal(e)
		}
		e = png.Encode(f, tt.Image())
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
	}
}
