package desktop

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestLaunchShortcutDetailEntry(t *testing.T) {
	for _, width := range []int{620, 1100} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a, s := launchFixture(t)
			p := launch.ScriptProfile("hk4e")
			p.Name = "默认启动方案"
			s.profiles["hk4e"] = []launch.Profile{p}
			s.defaults["hk4e"] = p.ID
			tt := ui.NewTester(func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Children(func() { a.renderLaunch("hk4e") })
			}, float32(width), 250)
			tt.Frame()
			tt.Frame()
			if !tt.HasText("创建快捷方式") {
				t.Fatal(tt.Texts())
			}
		})
	}
}

func TestLaunchShortcutEntryPreview(t *testing.T) {
	dir := os.Getenv("HOYO_SHORTCUT_PREVIEW")
	if dir == "" {
		t.Skip("explicit preview output")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"dark", "light"} {
		for _, width := range []int{620, 1100} {
			a, s := launchFixture(t)
			a.theme.Mode = mode
			s.manager = &launch.Manager{}
			p := launch.ScriptProfile("hk4e")
			p.Name = "演示启动方案"
			s.profiles["hk4e"] = []launch.Profile{p}
			s.defaults["hk4e"] = p.ID
			tt := ui.NewTester(func() {
				a.colors()
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(16), style.Background(style.Palette.Background)).Children(func() {
					ui.Text("界面预览 · 演示启动方案 · 未启动游戏").Style(style.FontSize(11))
					ui.Text("原神").Style(style.FontSize(25), style.FontWeight(style.Bold))
					a.renderLaunch("hk4e")
				})
			}, float32(width), 270)
			tt.Frame()
			tt.Frame()
			f, e := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%d.png", mode, width)))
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
}
