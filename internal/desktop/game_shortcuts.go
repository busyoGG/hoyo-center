package desktop

import "github.com/egoist/mygo/ui"

// Keep secondary game actions together without competing with the launch row.
func (a *App) renderGameShortcuts(c *ui.Context, code string) {
	ui.Row(c.Key("game-shortcuts/" + code)).FillWidth().Wrap().Gap(10).AlignItems(ui.Stretch).Children(func() {
		if s := launchUIs[a]; s != nil {
			p := s.calendar(code)
			total := formatPlaytime(p.summary.TotalMS)
			if p.err != "" {
				total = "统计不可用"
			}
			if ui.Button(c, "游玩记录 · "+total+" ›").Height(44).Grow(1).MinWidth(180).Padding(10, 16).Radius(14).Clicked() {
				a.openPlaytime(code)
			}
		}
		a.renderStatsEntry(c, code)
		if accountSupported(code) {
			if ui.Button(c, "卡池 · 活动 · 战绩 ›").Height(44).Grow(1).MinWidth(180).Padding(10, 16).Radius(14).Clicked() {
				a.openChronicle(code)
			}
		}
		if s := launchUIs[a]; s != nil {
			if ui.Button(c, "着色器预热 ›").Height(44).Grow(1).MinWidth(180).Padding(10, 16).Radius(14).Disabled(a.shaderPrecompileBlocked(code)).Clicked() {
				a.shaderGame = code
				s.playtimeGame = ""
			}
		}
	})
	if a.shaderPrecompileBlocked(code) {
		ui.Text(c, "DX12 模式下已禁用着色器预编译").FontSize(12).TextColor(c.Theme().TextMuted)
	}
}
