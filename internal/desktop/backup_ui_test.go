package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/backup"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestBackupPreviewLayout(t *testing.T) {
	for _, mode := range []string{"dark", "light"} {
		for _, width := range []int{720, 1200} {
			a := fixtureApp(t)
			a.theme.Mode = mode
			a.backupPage = &backupUI{show: true, exportWarning: true, selected: map[string]bool{"settings": false, "gacha": true}, preview: &backup.Preview{Manifest: backup.Manifest{Version: 1, Entries: []backup.Entry{{Path: "config/appearance", Category: "settings"}, {Path: "demo.json", Category: "gacha"}}}, Conflicts: map[string]int{"settings": 1}, MissingPaths: []string{"/demo/game-not-found"}}}
			tt := ui.NewTester(func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { ui.Text("演示数据 · 未读取或恢复真实备份"); a.renderBackup() })
			}, float32(width), 1100)
			if dir := os.Getenv("HOYO_BACKUP_PREVIEW"); dir != "" {
				os.MkdirAll(dir, 0700)
				name := mode + "-wide.png"
				if width == 720 {
					name = mode + "-narrow.png"
				}
				f, e := os.Create(filepath.Join(dir, name))
				if e != nil {
					t.Fatal(e)
				}
				e = png.Encode(f, tt.Image())
				f.Close()
				if e != nil {
					t.Fatal(e)
				}
			}
		}
	}
}
func TestBackupMaintenanceBusyGate(t *testing.T) {
	a, s, _ := profileTestApp(t, "nap")
	s.game("nap").profile.action.busy = true
	if a.backupBusyReason() == "" {
		t.Fatal("sync not blocked")
	}
	s.game("nap").profile.action.busy = false
	a.verificationActive = true
	if a.backupBusyReason() == "" {
		t.Fatal("verification not blocked")
	}
}

func TestBackupRestoreConfirmationIsReactive(t *testing.T) {
	a := fixtureApp(t)
	a.backupPage = &backupUI{show: true, revision: ui.NewSignal(0), selected: map[string]bool{"settings": true}, preview: &backup.Preview{Manifest: backup.Manifest{Version: 1, Entries: []backup.Entry{{Path: "config/appearance", Category: "settings"}}}, Conflicts: map[string]int{"settings": 0}}}
	tt := ui.NewTester(func() { a.renderBackup() }, 820, 760)
	if tt.HasText("确认替换所选类别？") {
		t.Fatal("confirmation visible before click")
	}
	if err := tt.Click("继续恢复…"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("确认替换所选类别？") {
		t.Fatal("confirmation did not appear after click")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("确认替换所选类别？") {
		t.Fatal("confirmation remained after cancel")
	}
}
