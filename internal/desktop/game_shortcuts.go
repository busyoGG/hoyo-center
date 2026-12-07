package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/ui"
)

// Keep core actions on one row; information and photo entries share a second
// row instead of making an isolated fifth action wrap below the others.
func (a *App) renderGameShortcuts(c *ui.Context, code string) {
	ui.Row(c.Key("game-shortcuts/" + code)).FillWidth().Wrap().Gap(10).AlignItems(ui.Stretch).Children(func() {
		if s := launchUIs[a]; s != nil {
			p := s.calendar(code)
			total := formatPlaytime(p.summary.TotalMS)
			if p.err != "" {
				total = "统计不可用"
			}
			if featureButton(c, "游玩记录 · "+total+" ›").Height(44).Grow(1).MinWidth(180).Padding(10, 16).Radius(14).Clicked() {
				a.openPlaytime(code)
			}
		}
		a.renderStatsEntry(c, code)
		if s := launchUIs[a]; s != nil {
			if featureButton(c, "着色器预热 ›").Height(44).Grow(1).MinWidth(180).Padding(10, 16).Radius(14).Disabled(a.shaderPrecompileBlocked(code)).Clicked() {
				a.shaderGame = code
				s.playtimeGame = ""
			}
		}
	})
	ui.Row(c.Key("game-information/" + code)).FillWidth().Wrap().Gap(10).AlignItems(ui.Stretch).Children(func() {
		if account.Game(code).Calendar || len(account.BattleModes(account.Game(code).Biz)) > 0 {
			label := "卡池 · 活动 · 战绩 ›"
			if !account.Game(code).Calendar {
				label = "战绩 · 配队 ›"
			}
			if featureButton(c, label).Height(44).Grow(1).MinWidth(180).Padding(10, 16).Radius(14).Clicked() {
				a.openChronicle(code)
			}
		}
		if accountSupported(code) && !account.Game(code).Calendar {
			if featureButton(c, "账号功能说明 ›").Height(44).Grow(1).MinWidth(180).Clicked() {
				a.openAccount(code)
			}
		}
		if account.CultivationSupported(account.Game(code).Biz) {
			if featureButton(c, "养成计划 ›").Height(44).Grow(1).MinWidth(180).Padding(10, 16).Radius(14).Clicked() {
				a.openCultivation(code, "")
			}
		}
		if incomeSupported(code) {
			if featureButton(c, account.IncomeTitle(code)+" ›").Height(44).Grow(1).MinWidth(180).Padding(10, 16).Radius(14).Clicked() {
				a.openIncome(code)
			}
		}
		if featureButton(c, "游戏 Wiki ›").Height(44).Grow(1).MinWidth(180).Padding(10, 16).Radius(14).Clicked() {
			a.openWiki(code, "")
		}
		if featureButton(c, "游戏截图 ›").Height(44).Grow(1).MinWidth(180).Padding(10, 16).Radius(14).Clicked() {
			a.openScreenshots(code)
		}
	})
	if a.shaderPrecompileBlocked(code) {
		ui.Text(c, "DX12 模式下已禁用着色器预编译").FontSize(12).TextColor(c.Theme().TextMuted)
	}
}
