package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Keep core actions on one row; information and photo entries share a second
// row instead of making an isolated fifth action wrap below the others.
func (a *App) renderGameShortcuts(code string) {
	ui.Row().Key("game-shortcuts/"+code).Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10), style.Align(style.Stretch)).Children(func() {
		if s := launchUIs[a]; s != nil {
			p := s.calendar(code)
			total := formatPlaytime(p.summary.TotalMS)
			if p.err != "" {
				total = "统计不可用"
			}
			featureButton("游玩记录 · "+total+" ›").Style(style.Height(44), style.Grow(1), style.MinWidth(180), style.Padding(10, 16), style.Radius(14)).OnClick(func() {
				a.openPlaytime(code)
			})
		}
		a.renderStatsEntry(code)
		if s := launchUIs[a]; s != nil {
			featureButton("着色器预热 ›").Style(style.Height(44), style.Grow(1), style.MinWidth(180), style.Padding(10, 16), style.Radius(14)).Disabled(a.shaderPrecompileBlocked(code)).OnClick(func() {
				a.shaderGame = code
				a.routeChanged()
				s.playtimeGame = ""
			})
		}
	})
	ui.Row().Key("game-information/"+code).Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10), style.Align(style.Stretch)).Children(func() {
		if account.Game(code).Calendar || len(account.BattleModes(account.Game(code).Biz)) > 0 {
			label := "卡池 · 活动 · 战绩 ›"
			if !account.Game(code).Calendar {
				label = "战绩 · 配队 ›"
			}
			featureButton(label).Style(style.Height(44), style.Grow(1), style.MinWidth(180), style.Padding(10, 16), style.Radius(14)).OnClick(func() {
				a.openChronicle(code)
			})
		}
		if accountSupported(code) && !account.Game(code).Calendar {
			featureButton("账号功能说明 ›").Style(style.Height(44), style.Grow(1), style.MinWidth(180)).OnClick(func() {
				a.openAccount(code)
			})
		}
		if account.CultivationSupported(account.Game(code).Biz) {
			featureButton("养成计划 ›").Style(style.Height(44), style.Grow(1), style.MinWidth(180), style.Padding(10, 16), style.Radius(14)).OnClick(func() {
				a.openCultivation(code, "")
			})
		}
		if incomeSupported(code) {
			featureButton(account.IncomeTitle(code)+" ›").Style(style.Height(44), style.Grow(1), style.MinWidth(180), style.Padding(10, 16), style.Radius(14)).OnClick(func() {
				a.openIncome(code)
			})
		}
		featureButton("游戏 Wiki ›").Style(style.Height(44), style.Grow(1), style.MinWidth(180), style.Padding(10, 16), style.Radius(14)).OnClick(func() {
			a.openWiki(code, "")
		})
		featureButton("游戏截图 ›").Style(style.Height(44), style.Grow(1), style.MinWidth(180), style.Padding(10, 16), style.Radius(14)).OnClick(func() {
			a.openScreenshots(code)
		})
	})
	if a.shaderPrecompileBlocked(code) {
		ui.Text("DX12 模式下已禁用着色器预编译").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	}
}
