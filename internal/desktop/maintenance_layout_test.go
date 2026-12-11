package desktop

import (
	"github.com/egoist/mygo/ui"
	"math"
	"testing"
)

func TestMaintenanceCardsSideBySideAndWrap(t *testing.T) {
	a := fixtureApp(t)
	for _, width := range []int{1200, 800} {
		tt := ui.NewTester(a.View, float32(width), 1600)
		update, _ := tt.Find("游戏更新")
		refresh, ok := tt.Find("重新检查更新")
		if !ok {
			t.Fatal("missing update refresh divider")
		}
		repair, ok := tt.Find("修复游戏")
		if !ok {
			t.Fatal(tt.Texts())
		}
		install, ok := tt.Find("全新安装 / 恢复安装")
		if !ok {
			t.Fatal(tt.Texts())
		}
		if refresh.Y <= update.Y || refresh.Y >= repair.Y {
			t.Fatal("refresh must separate the two card rows", update, refresh, repair)
		}
		if width == 1200 && (math.Abs(float64(repair.Y-install.Y)) > 1 || install.X <= repair.X) {
			t.Fatal("cards not side by side", repair, install)
		}
		if width == 800 && install.Y <= repair.Y {
			t.Fatal("narrow cards did not wrap", repair, install)
		}
	}
}
