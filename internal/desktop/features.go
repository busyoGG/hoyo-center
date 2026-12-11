package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/broadcasts"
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
	a.AddGameActions = func(code string) {
		a.renderLaunch(code)
		a.renderGameShortcuts(code)
		a.renderBroadcast(code)
		a.renderDetailRefreshSettings(code)
		a.renderAccountSyncStatus(code)
		a.renderOverview(code)
		a.renderResources(code)
		a.renderNotes(code)
	}
	a.AddSidebar = func() { a.renderBackupEntry(); a.renderReminderEntry(); a.renderAccountSidebar() }
	a.RenderPage = func(code string) bool {
		if a.renderWiki(code) {
			return true
		}
		if a.renderDiagnostic(code) {
			return true
		}
		if a.renderReminderCenter() {
			return true
		}
		if a.renderScreenshots(code) {
			return true
		}
		if a.renderAccountPage(code) {
			return true
		}
		if a.renderShader(code) {
			return true
		}
		return a.renderPlaytime(code)
	}
	a.Blocked = a.gameBlocked
}
