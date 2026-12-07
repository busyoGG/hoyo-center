package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/updater"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestGameSwitchReturnsToDetails(t *testing.T) {
	for _, page := range []string{"account", "playtime", "shader", "wiki"} {
		t.Run(page, func(t *testing.T) {
			a, s := launchFixture(t)
			a.Games = []updater.Game{{Code: "hk4e", Name: "原神"}, {Code: "hkrpg", Name: "星穹铁道"}}
			WireFeatures(a)
			account := a.accountState()
			defer delete(accountUIs, a)
			account.game("hk4e").message = "retained account data"
			task := a.shaderState("hk4e")
			task.busy = true
			a.page("hk4e").Busy = true
			switch page {
			case "wiki":
				a.openWiki("hk4e", "")
			case "account":
				account.show = true
			case "playtime":
				s.playtimeGame = "hk4e"
			case "shader":
				a.shaderGame = "hk4e"
			}
			tt := ui.NewTester(a.View, 1120, 900)
			if err := tt.Click("选择星穹铁道"); err != nil {
				t.Fatal(err)
			}
			if a.SelectedCode != "hkrpg" || account.show || s.playtimeGame != "" || a.shaderGame != "" || a.wikiGame != "" {
				t.Fatal("subpage carried across games")
			}
			if !tt.HasText("游戏更新") || !tt.HasText("版本预下载") {
				t.Fatal("game details not rendered")
			}
			if !task.busy || !a.page("hk4e").Busy || account.game("hk4e").message != "retained account data" {
				t.Fatal("navigation discarded task or data")
			}
			if err := tt.Click("选择原神"); err != nil {
				t.Fatal(err)
			}
			if !tt.HasText("游戏更新") || a.shaderGame != "" || account.show {
				t.Fatal("return restored old subpage")
			}
		})
	}
}
