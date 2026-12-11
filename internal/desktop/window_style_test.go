package desktop

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestWindowDragBarAndSidebarGradient(t *testing.T) {
	a := fixtureApp(t)
	tt := ui.NewTester(a.View, 1120, 800)

	bar, ok := tt.Find("窗口拖动区域")
	if !ok || bar.H < 32 {
		t.Fatalf("missing draggable window area: %v", bar)
	}
	for _, p := range []ui.Point{{X: 50, Y: 16}, {X: 350, Y: 16}} {
		if !tt.DragRegionAt(p) {
			t.Errorf("window cannot be dragged at %v", p)
		}
	}
	tt.ClickAt(ui.Point{X: 350, Y: 16})
	if tt.WindowDrags() != 1 {
		t.Fatal("pressing the window bar did not start a window drag")
	}
	tt.SetTitleBar(ui.TitleBar{Height: 48, Right: 150})
	tt.Frame()
	bar, _ = tt.Find("窗口拖动区域")
	if bar.H < 48 {
		t.Fatalf("window controls overlap content: drag bar height %v", bar.H)
	}
	game, ok := tt.Find("选择星穹铁道")
	if !ok || game.Y < bar.H {
		t.Fatalf("game control overlaps the window bar: %v", game)
	}
	if err := tt.Click("选择星穹铁道"); err != nil || a.SelectedCode != "hkrpg" {
		t.Fatalf("game selection stopped working: %v", err)
	}

	checkGradient := func(left, right color.RGBA) {
		t.Helper()
		img := tt.Image()
		closeTo := func(got, want color.RGBA) bool {
			diff := func(a, b uint8) int {
				n := int(a) - int(b)
				if n < 0 {
					return -n
				}
				return n
			}
			return diff(got.R, want.R) <= 3 && diff(got.G, want.G) <= 3 && diff(got.B, want.B) <= 3
		}
		for _, y := range []int{10, 500} {
			if got := img.RGBAAt(4, y); !closeTo(got, left) {
				t.Errorf("gradient left at y=%d: got %v, want %v", y, got, left)
			}
			if got := img.RGBAAt(215, y); !closeTo(got, right) {
				t.Errorf("gradient right at y=%d: got %v, want %v", y, got, right)
			}
		}
	}
	checkGradient(color.RGBA{17, 27, 43, 255}, color.RGBA{28, 42, 64, 255})
	if err := tt.Click("外观设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("浅色"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	checkGradient(color.RGBA{201, 214, 232, 255}, color.RGBA{232, 238, 247, 255})
}

func TestMaintenanceWindowHasDragBar(t *testing.T) {
	a := fixtureApp(t)
	a.maintenance = true
	tt := ui.NewTester(a.View, 1120, 800)
	if !tt.HasText("备份恢复维护") || !tt.DragRegionAt(ui.Point{X: 350, Y: 16}) {
		t.Fatal("maintenance screen must retain its message and draggable window area")
	}
}
