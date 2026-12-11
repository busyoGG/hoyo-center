package desktop

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/busyoGG/hoyo-center/internal/reminders"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func reminderTestApp(t *testing.T) *App {
	a, s, r := profileTestApp(t, "hkrpg")
	a.SelectedCode = "hkrpg"
	a.broadcasts = &broadcastUI{games: map[string]*broadcastGame{}}
	a.reminders = &reminderUI{loaded: true, settings: reminders.Defaults(), path: filepath.Join(t.TempDir(), "reminders.json"), filter: "全部"}
	now := time.Now()
	aid := chronicleAccountID(s, "hkrpg")
	calendar := &account.Chronicle{Version: 1, AccountID: aid, Role: r, Section: "calendar", Updated: now.Unix(), Items: []account.CalendarItem{
		{ID: "1", Title: "演示活动 · 限时挑战", Kind: "event", End: now.Add(3 * time.Hour).Unix()},
		{ID: "2", Title: "演示跃迁 · 角色活动", Kind: "banner", End: now.Add(28 * time.Hour).Unix()},
		{ID: "3", Title: "演示周期挑战", Kind: "challenge", End: now.Add(50 * time.Hour).Unix()},
	}}
	n, m, rec := int64(298), int64(300), int64(720)
	notes := &account.Chronicle{Version: 1, AccountID: aid, Role: r, Section: "notes", Updated: now.Unix(), Notes: []account.NoteEntry{{Label: "开拓力", Value: "298 / 300", Current: &n, Max: &m, RecoverySeconds: &rec}}}
	if err := a.chronicleStore().Save(calendar); err != nil {
		t.Fatal(err)
	}
	if err := a.chronicleStore().Save(notes); err != nil {
		t.Fatal(err)
	}
	return a
}
func TestReminderCenterNavigationSettingsAndIsolation(t *testing.T) {
	a := reminderTestApp(t)
	WireFeatures(a)
	a.openReminderCenter()
	tt := ui.NewTester(a.View, 1200, 1200)
	for _, label := range []string{"提醒中心", "桌面提醒", "启用桌面通知", "演示活动 · 限时挑战", "开拓力预计完成", "更新提醒数据"} {
		if !tt.HasText(label) {
			t.Fatal(label, tt.Texts())
		}
	}
	if a.reminders.settings.Desktop {
		t.Fatal("desktop default enabled")
	}
	if err := tt.Click("启用桌面通知"); err != nil {
		t.Fatal(err)
	}
	saved, err := reminders.Load(a.reminders.path)
	if err != nil || !saved.Desktop {
		t.Fatal("switch not saved", err)
	}
	if err := tt.Click("筛选卡池"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("演示活动 · 限时挑战") {
		t.Fatal("filter failed")
	}
	a.SelectGame("hk4e")
	if a.reminders.show {
		t.Fatal("game switch retained center")
	}
	a.openReminderCenter()
	a.openAccount("hkrpg")
	if a.reminders.show {
		t.Fatal("account entry retained center")
	}
	a.accountState().session = nil
	a.accountState().web = nil
	if len(a.reminderItems(time.Now())) != 0 {
		t.Fatal("logout leaked reminders")
	}
}
func TestReminderPreviews(t *testing.T) {
	dir := os.Getenv("HOYO_REMINDERS_PREVIEW")
	if dir == "" {
		t.Skip("explicit preview")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	a := reminderTestApp(t)
	WireFeatures(a)
	a.openReminderCenter()
	for _, mode := range []string{"dark", "light"} {
		a.theme.Mode = mode
		for _, width := range []int{1200, 720} {
			view := func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					ui.Text("演示数据 · 非真实账号活动与便笺").Style(style.FontSize(12), style.Padding(6))
					a.View()
				})
			}
			tt := ui.NewTester(view, float32(width), 1400)
			name := mode + "-wide.png"
			if width == 720 {
				name = mode + "-narrow.png"
			}
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}
