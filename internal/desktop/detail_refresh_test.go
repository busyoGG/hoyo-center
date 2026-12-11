package desktop

import (
	"errors"
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/busyoGG/hoyo-center/internal/broadcasts"
	"github.com/busyoGG/hoyo-center/internal/detailrefresh"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func refreshFixture(t *testing.T) (*App, *accountUIState, *accountAutoSync, string) {
	a, s, q, id := autoSyncFixture(t, "hkrpg")
	s.initialized = true
	for a.nextAccountSync("hkrpg") != nil {
	}
	a.detailRefresh = &detailRefreshUI{settings: detailrefresh.Defaults(), path: filepath.Join(t.TempDir(), "refresh.json"), next: map[string]time.Time{}}
	return a, s, q, id
}
func TestDetailRefreshScheduleIsolationAndBusy(t *testing.T) {
	a, s, q, id := refreshFixture(t)
	now := time.Now()
	if a.nextDetailRefresh(now) != "" {
		t.Fatal("default on")
	}
	a.detailRefresh.settings.Games["hkrpg"] = detailrefresh.Game{Enabled: true, Minutes: 17}
	if a.nextDetailRefresh(now) != "" {
		t.Fatal("instant request")
	}
	if !a.detailRefresh.next["hkrpg/"+id].Equal(now.Add(17 * time.Minute)) {
		t.Fatal("interval not applied")
	}
	g := s.game("hkrpg")
	g.notes.action.busy = true
	if a.nextDetailRefresh(now.Add(18*time.Minute)) != "" {
		t.Fatal("overlap")
	}
	g.notes.action.busy = false
	if got := a.nextDetailRefresh(now.Add(18 * time.Minute)); got != "hkrpg" || !q.periodic || q.periodicIdentity != id {
		t.Fatal(got, q)
	}
	if got := a.nextDetailRefresh(now.Add(time.Hour)); got != "" {
		t.Fatal("overlapping round")
	}
	task := a.nextAccountSync("hkrpg")
	if task == nil || task.section != "overview" {
		t.Fatal(task)
	}
	if q.attempted["other/overview"] {
		t.Fatal("wrong identity")
	}
	for a.nextAccountSync("hkrpg") != nil {
	}
	if q.periodic || q.inFlight != "" {
		t.Fatal("round did not finish")
	}
}
func TestDetailRefreshGatePausesWithoutPopup(t *testing.T) {
	a, s, q, id := refreshFixture(t)
	q.periodic = true
	q.periodicIdentity = id
	q.inFlight = id + "/overview"
	a.detailRefreshResult("hkrpg", "overview", errors.New("failed"))
	if !q.periodicPaused[id] || q.periodic {
		t.Fatal(q)
	}
	a.continueAccountSync("hkrpg")
	if q.challenged[id] || a.verificationActive {
		t.Fatal("timer popup")
	}
	g := s.game("hkrpg")
	g.profile.verification = &account.VerificationRequired{APIError: &account.APIError{Code: 1034}}
	g.profile.verificationKey = "overview"
	a.resumeDetailRefresh("hkrpg")
	if !q.periodicPaused[id] {
		t.Fatal("bypassed verification")
	}
	g.profile.verification = nil
	a.resumeDetailRefresh("hkrpg")
	if q.periodicPaused[id] || q.inFlight != "" {
		t.Fatal("resume failed")
	}
}
func TestDetailRefreshSaveAndPreview(t *testing.T) {
	a, _, _, _ := refreshFixture(t)
	v := a.detailRefresh
	v.editing = "hkrpg"
	v.enabled = true
	v.minutes = "2"
	if a.saveDetailRefresh("hkrpg") {
		t.Fatal("unsafe interval")
	}
	v.minutes = "17"
	if !a.saveDetailRefresh("hkrpg") {
		t.Fatal(v.message)
	}
	saved, e := detailrefresh.Load(v.path)
	if e != nil || saved.Games["hkrpg"].Minutes != 17 {
		t.Fatal(saved, e)
	}
	for _, mode := range []string{"light", "dark"} {
		a.theme.Mode = mode
		tt := ui.NewTester(func() {
			a.colors()
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24), style.Gap(16), style.Background(style.Palette.Background)).Children(func() { ui.Text("演示设置 · 不发起账号查询"); a.renderDetailRefreshSettings("hkrpg") })
		}, 720, 650)
		if !tt.HasText("详情页定时刷新") {
			t.Fatal(tt.Texts())
		}
		if dir := os.Getenv("HOYO_DETAIL_REFRESH_PREVIEW"); dir != "" {
			os.MkdirAll(dir, 0700)
			f, e := os.Create(filepath.Join(dir, mode+".png"))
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

func TestDetailRefreshChangedRoleDoesNotInheritDueTime(t *testing.T) {
	a, s, q, id := refreshFixture(t)
	now := time.Now()
	a.detailRefresh.settings.Games["hkrpg"] = detailrefresh.Game{Enabled: true, Minutes: 5}
	a.detailRefresh.next["hkrpg/"+id] = now.Add(-time.Hour)
	g := s.game("hkrpg")
	other := g.roles[0]
	other.GameUID = "200000000"
	g.roles = append(g.roles, other)
	g.selected = accountRoleLabel(other)
	if a.nextDetailRefresh(now) != "" || q.periodic {
		t.Fatal("old role due time used")
	}
	newID := accountSyncIdentity(s, g, "hkrpg")
	if a.detailRefresh.next["hkrpg/"+newID].IsZero() {
		t.Fatal("new role not scheduled")
	}
	a.detailRefresh.enabled = false
	a.detailRefresh.minutes = "5"
	q.periodic = true
	q.periodicIdentity = newID
	q.inFlight = newID + "/overview"
	if !a.saveDetailRefresh("hkrpg") || q.periodic || !q.periodicPaused[newID] {
		t.Fatal("disable did not stop remainder")
	}
	if a.nextDetailRefresh(now.Add(24*time.Hour)) != "" {
		t.Fatal("disabled timer dispatched")
	}
}

func TestDetailRefreshBroadcastWithoutLoginOrProof(t *testing.T) {
	a, s, _, _ := refreshFixture(t)
	now := time.Now()
	s.session = nil
	s.web = nil
	a.broadcasts = &broadcastUI{games: map[string]*broadcastGame{}}
	for _, code := range broadcasts.Games {
		a.broadcasts.games[code] = &broadcastGame{}
		a.accountSync[code] = &accountAutoSync{visited: true}
		a.detailRefresh.settings.Games[code] = detailrefresh.Game{Enabled: true, Minutes: 17}
	}
	if len(a.nextBroadcastDetailRefresh(now)) != 0 {
		t.Fatal("early refresh")
	}
	due := a.nextBroadcastDetailRefresh(now.Add(17 * time.Minute))
	if len(due) != 5 {
		t.Fatal("not all games", due)
	}
	if len(a.nextBroadcastDetailRefresh(now.Add(18*time.Minute))) != 0 {
		t.Fatal("repeat refresh")
	}
	a.broadcasts.games["nap"].paused = true
	a.broadcasts.busy = true
	if len(a.nextBroadcastDetailRefresh(now.Add(time.Hour))) != 0 {
		t.Fatal("overlap")
	}
	a.broadcasts.busy = false
	due = a.nextBroadcastDetailRefresh(now.Add(time.Hour))
	if len(due) != 4 {
		t.Fatal("pause ignored", due)
	}
	a.detailRefresh.settings.Games["hkrpg"] = detailrefresh.Game{Minutes: 17}
	due = a.nextBroadcastDetailRefresh(now.Add(2 * time.Hour))
	if len(due) != 3 {
		t.Fatal("disabled game refreshed", due)
	}
}
