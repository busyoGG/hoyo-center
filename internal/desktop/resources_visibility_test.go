package desktop

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestGameDetailsHideUnfinishedResourceBalances(t *testing.T) {
	for _, code := range []string{"hk4e", "hkrpg"} {
		t.Run(code, func(t *testing.T) {
			a, s, r := profileTestApp(t, code)
			WireFeatures(a)
			demoProfileData(a, s, r, code)
			tt := ui.NewTester(func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(12)).Children(func() { a.AddGameActions(code) })
			}, 1000, 1400)
			for _, label := range []string{"账号资源", "刷新余额", "当前持有 · 不换算抽数"} {
				if tt.HasText(label) {
					t.Fatal("unfinished balance entry remains", code, label)
				}
			}
			for _, label := range []string{"账号概览", "角色信息 ›", noteTitle(code)} {
				if !tt.HasText(label) {
					t.Fatal("unrelated feature hidden", code, label, tt.Texts())
				}
			}
		})
	}
}
