package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"testing"
	"time"
)

func TestShortcutsPreview(t *testing.T) {
	if os.Getenv("HOYO_SHORTCUTS_PREVIEW") == "" {
		t.Skip("preview only")
	}
	a := fixtureApp(t)
	s := newLaunchUIState()
	launchUIs[a] = s
	defer delete(launchUIs, a)
	s.ready = true
	s.known["hk4e"] = true
	p := launch.ScriptProfile("hk4e")
	p.Name = "默认启动方案"
	s.profiles["hk4e"] = []launch.Profile{p}
	s.defaults["hk4e"] = p.ID
	s.calendar("hk4e").summary.TotalMS = int64((18*time.Hour + 32*time.Minute) / time.Millisecond)
	WireFeatures(a)
	if os.Getenv("HOYO_PREVIEW_SWITCH") != "" {
		a.accountState().show = true
		defer delete(accountUIs, a)
	}
	tt := ui.NewTester(a.View, 1200, 1250)
	if os.Getenv("HOYO_PREVIEW_SWITCH") != "" {
		if err := tt.Click("选择星穹铁道"); err != nil {
			t.Fatal(err)
		}
		if !tt.HasText("游戏更新") || a.accountState().show {
			t.Fatal("switch did not return to details")
		}
	}
	f, err := os.Create(os.Getenv("HOYO_SHORTCUTS_PREVIEW"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
