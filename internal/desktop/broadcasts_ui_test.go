package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/broadcasts"
	"github.com/busyoGG/hoyo-center/internal/reminders"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func broadcastFixture(t *testing.T) *App {
	a := reminderTestApp(t)
	now := time.Now()
	a.broadcasts = &broadcastUI{games: map[string]*broadcastGame{"hkrpg": {snapshot: broadcasts.Snapshot{Code: "hkrpg", Updated: now.Unix(), Events: []broadcasts.Event{{ID: "demo", Code: "hkrpg", Title: "演示版本 · 前瞻特别节目预告", Start: now.Add(10 * time.Minute).Unix(), Published: now.Add(-time.Hour).Unix(), URL: "https://www.miyoushe.com/sr/article/1", WatchURL: "https://live.bilibili.com/1"}}}}}}
	return a
}
func TestBroadcastReminderWithoutLoginAndDue(t *testing.T) {
	a := broadcastFixture(t)
	s := a.accountState()
	s.session = nil
	s.web = nil
	now := time.Now()
	items := a.reminderItems(now)
	if len(items) != 1 || items[0].Kind != "broadcast" {
		t.Fatal(items)
	}
	cfg := reminders.Defaults()
	cfg.Desktop = true
	cfg.Quiet = false
	if !cfg.Due(items[0], now) {
		t.Fatal("15 minute reminder missing")
	}
	cfg.Broadcasts = false
	if cfg.Due(items[0], now) {
		t.Fatal("disabled reminder")
	}
	cfg.Broadcasts = true
	cfg.Sent[items[0].ID] = now.Unix()
	if cfg.Due(items[0], now) {
		t.Fatal("duplicate reminder")
	}
	g := a.broadcasts.games["hkrpg"]
	g.snapshot.Updated = now.Add(-7 * time.Hour).Unix()
	items = a.reminderItems(now)
	if len(items) != 1 || !items[0].Stale {
		t.Fatal(items)
	}
	g.snapshot.Events[0].Start = now.Add(-4 * time.Hour).Unix()
	if len(a.reminderItems(now)) != 0 {
		t.Fatal("ended broadcast reminder")
	}
}
func TestBroadcastCardVisibilityAndPreviews(t *testing.T) {
	for _, mode := range []string{"dark", "light"} {
		for _, w := range []int{620, 1100} {
			a := broadcastFixture(t)
			a.theme.Mode = mode
			view := func() {
				a.colors()
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24), style.Gap(18), style.Background(style.Palette.Background)).Children(func() {
					ui.Text("演示数据 · 非真实前瞻安排").Style(style.FontSize(12))
					a.renderBroadcast("hkrpg")
				})
			}
			tt := ui.NewTester(view, float32(w), 420)
			for _, text := range []string{"前瞻直播", "演示版本 · 前瞻特别节目预告", "官方前瞻公告 ↗"} {
				if !tt.HasText(text) {
					t.Fatal(text, tt.Texts())
				}
			}
			if dir := os.Getenv("HOYO_BROADCAST_PREVIEW"); dir != "" {
				os.MkdirAll(dir, 0700)
				size := "wide"
				if w == 620 {
					size = "narrow"
				}
				f, e := os.Create(filepath.Join(dir, mode+"-"+size+".png"))
				if e != nil {
					t.Fatal(e)
				}
				e = png.Encode(f, tt.Image())
				f.Close()
				if e != nil {
					t.Fatal(e)
				}
			}
			a.broadcasts.games["hkrpg"].snapshot.Events[0].Start = time.Now().Add(-4 * time.Hour).Unix()
			tt = ui.NewTester(view, float32(w), 420)
			if tt.HasText("前瞻直播") {
				t.Fatal("ended card retained")
			}
		}
	}
}

func TestBroadcastCardsForEveryGame(t *testing.T) {
	for _, code := range broadcasts.Games {
		a := broadcastFixture(t)
		g := a.broadcasts.games["hkrpg"]
		e := g.snapshot.Events[0]
		e.Code = code
		g.snapshot.Code = code
		g.snapshot.Events = []broadcasts.Event{e}
		a.broadcasts.games = map[string]*broadcastGame{code: g}
		tt := ui.NewTester(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { a.renderBroadcast(code) })
		}, 620, 420)
		if !tt.HasText("前瞻直播") {
			t.Fatal("missing game broadcast card", code)
		}
	}
}
