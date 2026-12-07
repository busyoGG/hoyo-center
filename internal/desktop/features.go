package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/broadcasts"
	"github.com/egoist/mygo/ui"
)

// WireFeatures connects independent page state to one resident native shell.
// No feature owns updater tasks, so navigating cannot cancel a download.
func WireFeatures(a *App) {
	a.OnSelect = func(code string) {
		if a.running {
			a.visitAccountGame(code)
			a.refreshBroadcasts([]string{code}, false)
		}
	}
	a.OnReady = func() {
		a.initLaunch()
		a.initAccount()
		a.initReminders()
		a.initDetailRefresh()
		a.refreshBroadcasts(broadcasts.Games, false)
		a.visitAccountGame(a.SelectedCode)
	}
	a.AddGameActions = func(c *ui.Context, code string) {
		a.renderLaunch(c, code)
		a.renderGameShortcuts(c, code)
		a.renderBroadcast(c, code)
		a.renderDetailRefreshSettings(c, code)
		a.renderAccountSyncStatus(c, code)
		a.renderOverview(c, code)
		a.renderResources(c, code)
		a.renderNotes(c, code)
	}
	a.AddSidebar = func(c *ui.Context) { a.renderBackupEntry(c); a.renderReminderEntry(c); a.renderAccountSidebar(c) }
	a.RenderPage = func(c *ui.Context, code string) bool {
		if a.renderWiki(c, code) {
			return true
		}
		if a.renderBackup(c) {
			return true
		}
		if a.renderDiagnostic(c, code) {
			return true
		}
		if a.renderReminderCenter(c) {
			return true
		}
		if a.renderScreenshots(c, code) {
			return true
		}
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
