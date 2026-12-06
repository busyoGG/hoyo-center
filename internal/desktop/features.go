package desktop

import "github.com/egoist/mygo/ui"

// WireFeatures connects independent page state to one resident native shell.
// No feature owns updater tasks, so navigating cannot cancel a download.
func WireFeatures(a *App) {
	a.OnReady = func() { a.initLaunch(); a.initAccount() }
	a.AddGameActions = func(c *ui.Context, code string) {
		a.renderLaunch(c, code)
		a.renderGameShortcuts(c, code)
		a.renderResources(c, code)
	}
	a.AddSidebar = a.renderAccountSidebar
	a.RenderPage = func(c *ui.Context, code string) bool {
		if a.renderAccountPage(c, code) {
			return true
		}
		if a.renderShader(c, code) {
			return true
		}
		return a.renderPlaytime(c, code)
	}
	a.Blocked = a.gameBlocked
}
