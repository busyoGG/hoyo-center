package desktop

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func autoSyncFixture(t *testing.T, code string) (*App, *accountUIState, *accountAutoSync, string) {
	t.Helper()
	a, s, _ := profileTestApp(t, code)
	s.client = &chronicleFake{}
	a.accountSync = map[string]*accountAutoSync{}
	a.visitAccountGame(code) // No native window or network in tests.
	v := a.accountSync[code]
	return a, s, v, accountSyncIdentity(s, s.game(code), code)
}

func TestAccountAutoSyncVerificationResume(t *testing.T) {
	a, s, v, identity := autoSyncFixture(t, "hkrpg")
	task := a.nextAccountSync("hkrpg")
	if task == nil || task.section != "overview" {
		t.Fatal("missing first task", task)
	}
	g := s.game("hkrpg")
	old := &account.Chronicle{Section: "overview"}
	g.profile.cache["overview"] = old
	gate := &account.VerificationRequired{APIError: &account.APIError{Code: 10035}}
	r, _ := g.role()
	_, gen := g.profile.action.begin(context.Background())
	a.acceptProfile("hkrpg", "overview", g.profile.identity, chronicleAccountID(s, "hkrpg"), r, gen, nil, gate)
	if a.nextAccountSync("hkrpg") != nil || g.profile.cache["overview"] != old {
		t.Fatal("gate advanced queue or erased cache")
	}
	a.accountSyncVerificationFinished("hkrpg", identity, false)
	if !v.paused[identity] || a.nextAccountSync("hkrpg") != nil {
		t.Fatal("cancel did not pause")
	}
	// Manual verification succeeds, then the original request is accepted once.
	a.accountSyncVerificationFinished("hkrpg", identity, true)
	if v.paused[identity] {
		t.Fatal("success left queue paused")
	}
	_, gen = g.profile.action.begin(context.Background())
	a.acceptProfile("hkrpg", "overview", g.profile.identity, chronicleAccountID(s, "hkrpg"), r, gen, &account.Chronicle{AccountID: chronicleAccountID(s, "hkrpg"), Role: r, Section: "overview"}, nil)
	task = a.nextAccountSync("hkrpg")
	if task == nil || task.section != "characters" {
		t.Fatal("did not continue remaining tasks", task)
	}
	if !v.attempted[identity+"/overview"] {
		t.Fatal("lost attempt")
	}
	a.visitAccountGame("hkrpg")
	if !v.attempted[identity+"/characters"] {
		t.Fatal("revisit reset queue")
	}
}

func TestAccountAutoSyncGatePolicy(t *testing.T) {
	for _, section := range []string{"overview", "notes", "calendar", "challenge"} {
		t.Run(section, func(t *testing.T) {
			a, s, v, identity := autoSyncFixture(t, "hkrpg")
			g := s.game("hkrpg")
			gate := &account.VerificationRequired{APIError: &account.APIError{Code: 10035}}
			switch section {
			case "overview":
				g.profile.verification = gate
				g.profile.verificationKey = section
			case "notes":
				g.notes.verification = gate
			default:
				g.chronicle.verification = gate
				g.chronicle.verificationKey = section + "/false"
			}
			v.inFlight = identity + "/" + section
			found, target := a.accountSyncGate("hkrpg")
			if found != gate || target != section {
				t.Fatal("wrong verification target", target)
			}
			// A second game must wait for the single existing window.
			a.verificationActive = true
			if !a.autoVerifyAccountSync("hkrpg") || v.challenged[v.inFlight] || !strings.Contains(v.current, "等待其他游戏") {
				t.Fatal("duplicate window")
			}
			a.verificationActive = false
			v.challenged[v.inFlight] = true
			if !a.autoVerifyAccountSync("hkrpg") || !v.paused[identity] {
				t.Fatal("gate after retry must pause instead of reopening")
			}
		})
	}
	a, s, v, identity := autoSyncFixture(t, "nap")
	s.game("nap").profile.verification = &account.VerificationRequired{APIError: &account.APIError{Code: 10035}}
	s.game("nap").profile.verificationKey = "overview"
	v.inFlight = identity + "/overview"
	// ZZZ now has built-in verification (geetest v3), should not pause with official page fallback
	if !a.autoVerifyAccountSync("nap") {
		t.Fatal("ZZZ verification not attempted")
	}
	if v.paused[identity] && strings.Contains(v.current, "官方页面") {
		t.Fatal("ZZZ still using official page fallback")
	}
}

func TestAccountAutoSyncIdentityAndChronicleRetryTarget(t *testing.T) {
	a, s, v, identity := autoSyncFixture(t, "hkrpg")
	a.accountSyncVerificationFinished("hkrpg", identity, false)
	g := s.game("hkrpg")
	other := g.roles[0]
	other.GameUID = "200000000"
	g.roles = append(g.roles, other)
	g.selected = accountRoleLabel(other)
	a.selectProfileRole("hkrpg")
	task := a.nextAccountSync("hkrpg")
	if task == nil || task.section != "overview" || v.inFlight == identity+"/overview" {
		t.Fatal("old role paused a new role")
	}
	for _, tc := range []struct {
		key, section string
		previous     bool
	}{{"challenge/false", "challenge", false}, {"challenge/true", "challenge", true}, {"calendar/false", "calendar", false}, {"calendar", "calendar", false}} {
		section, previous := chronicleVerificationTarget(tc.key)
		if section != tc.section || previous != tc.previous {
			t.Fatal(tc.key, section, previous)
		}
	}
}

func TestAccountAutoSyncPreview(t *testing.T) {
	out := os.Getenv("HOYO_AUTO_SYNC_PREVIEW")
	if out == "" {
		t.Skip("explicit preview")
	}
	a, s, v, _ := autoSyncFixture(t, "hkrpg")
	r, _ := s.game("hkrpg").role()
	demoProfileData(a, s, r, "hkrpg")
	s.game("hkrpg").profile.verification = &account.VerificationRequired{APIError: &account.APIError{Code: 10035}}
	s.game("hkrpg").profile.verificationKey = "overview"
	v.current = "等待手动完成官方验证 · 成功后继续其余同步"
	tt := ui.NewTester(func() {
		a.colors()
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24), style.Gap(16), style.Background(style.Palette.Background)).Children(func() {
			ui.Text("星穹铁道 · 游戏详情").Style(style.FontSize(24), style.FontWeight(style.Bold))
			ui.Text("演示数据 · 展示自动同步等待验证状态，非真实账号读数").Style(style.FontSize(12))
			a.renderAccountSyncStatus("hkrpg")
			a.renderOverview("hkrpg")
		})
	}, 820, 540)
	if err := os.MkdirAll(filepath.Dir(out), 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestAccountAutoSyncStopsNewGateAfterVerification(t *testing.T) {
	a, s, v, id := autoSyncFixture(t, "hkrpg")
	a.nextAccountSync("hkrpg")
	// One popup has already completed for overview; a later task may not open another.
	v.challenged[id] = true
	v.inFlight = id + "/notes"
	v.verified = context.Background()
	v.verifiedIdentity = id
	g := s.game("hkrpg")
	g.notes.verification = &account.VerificationRequired{APIError: &account.APIError{Code: 10035}}
	if !a.autoVerifyAccountSync("hkrpg") || !v.paused[id] || !strings.Contains(v.current, "不再连续弹窗") {
		t.Fatal("later gate was not paused without popup", v.current)
	}
	if v.verified != nil || v.verifiedIdentity != "" {
		t.Fatal("rejected proof retained")
	}
}

func TestAccountAutoSyncVerificationClearsOnIdentityAndLogout(t *testing.T) {
	a, s, v, id := autoSyncFixture(t, "hkrpg")
	a.rememberAccountVerification("hkrpg", id, context.Background())
	if v.verified == nil || v.verifiedIdentity != id {
		t.Fatal("context not saved")
	}
	// A verified context may not change the lifetime of the application's parent.
	parent, cancel := context.WithCancel(context.Background())
	a.ctx = parent
	ctx := a.accountSyncContext("hkrpg")
	cancel()
	if ctx.Err() != context.Canceled {
		t.Fatal("application cancellation dropped")
	}
	a.ctx = nil
	g := s.game("hkrpg")
	other := g.roles[0]
	other.GameUID = "200"
	g.roles = append(g.roles, other)
	g.selected = accountRoleLabel(other)
	a.accountSyncContext("hkrpg")
	if v.verified != nil || v.verifiedIdentity != "" {
		t.Fatal("role change retained proof")
	}
	a.rememberAccountVerification("hkrpg", id, context.Background())
	if v.verified != nil {
		t.Fatal("stale popup stored proof for another role")
	}
	v.current = "new role unaffected"
	a.accountSyncVerificationFinished("hkrpg", id, false)
	if v.current != "new role unaffected" {
		t.Fatal("stale popup changed current role status")
	}
	g.selected = accountRoleLabel(g.roles[0])
	a.rememberAccountVerification("hkrpg", id, context.Background())
	a.clearAccountGames("hkrpg")
	if v.verified != nil || v.verifiedIdentity != "" {
		t.Fatal("logout retained proof")
	}
}

func TestAccountAutoSyncDropsProofAtQueueEnd(t *testing.T) {
	a, _, v, id := autoSyncFixture(t, "hkrpg")
	a.rememberAccountVerification("hkrpg", id, context.Background())
	for a.nextAccountSync("hkrpg") != nil {
	}
	if v.verified != nil || v.verifiedIdentity != "" {
		t.Fatal("finished round retained proof")
	}
}
