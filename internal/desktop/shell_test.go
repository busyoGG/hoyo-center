package desktop

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/busyoGG/hoyo-center/internal/updater"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// All tests use fixture state and temporary configuration; View does no I/O.
func fixtureApp(t *testing.T) *App {
	t.Helper()
	root := t.TempDir()
	config := []byte(`{"gamesFile":"games.json","cacheDir":"cache","workDir":"."}`)
	games := []byte(`[{"code":"hk4e","name":"原神","dir":"retained","config":"retained/config.ini"},{"code":"hkrpg","name":"星穹铁道","dir":"","config":""}]`)
	if err := os.WriteFile(filepath.Join(root, "config.json"), config, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "games.json"), games, 0600); err != nil {
		t.Fatal(err)
	}
	a, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	retained, _ := os.ReadFile(filepath.Join(root, "games.json"))
	if !bytes.Equal(retained, games) {
		t.Fatal("startup changed existing game configuration")
	}
	a.Games = []updater.Game{{Code: "hk4e", Name: "原神", Version: "5.0", Dir: "/fixture/原神"}, {Code: "hkrpg", Name: "星穹铁道"}}
	a.SelectedCode = "hk4e"
	a.theme = appearance{Mode: "dark", Path: filepath.Join(root, "appearance")}
	a.page("hk4e").Release = &updater.Availability{Available: true, Version: "5.1", Title: "发现新版本", Reason: "优先复用已有缓存，只补下载缺失资源。", CacheComplete: boolPtr(true)}
	a.page("hk4e").Predownload = &updater.Availability{Available: true, Version: "5.2", Title: "可预下载", Reason: "仅缓存资源，不影响当前版本。"}
	return a
}
func boolPtr(b bool) *bool { return &b }
func TestNativeLayoutAndGameSwitching(t *testing.T) {
	a := fixtureApp(t)
	p := a.page("hk4e")
	p.Busy = true
	p.Active = "apply"
	p.Status = "后台更新中"
	p.Progress = progressFrom(event{Phase: "download", Unit: "bytes", Completed: 2097152, Total: 4194304, SpeedBPS: 1048576, ReusedBytes: 1048576})
	var titleCalls []string
	a.AddGameActions = func(code string) {
		titleCalls = append(titleCalls, code)
		ui.Text("启动扩展入口")
	}
	tt := ui.NewTester(a.View, 1120, 800)
	for _, s := range []string{"游戏更新", "版本预下载", "全新安装 / 恢复安装", "启动扩展入口"} {
		if !tt.HasText(s) {
			t.Errorf("missing %s", s)
		}
	}
	update, _ := tt.Find("游戏更新")
	install, _ := tt.Find("全新安装 / 恢复安装")
	if update.Y >= install.Y {
		t.Fatal("update card must precede install")
	}
	if err := tt.Click("选择星穹铁道"); err != nil {
		t.Fatal(err)
	}
	if a.SelectedCode != "hkrpg" || !p.Busy || a.page("hkrpg").Busy {
		t.Fatal("navigation lost task owner")
	}
	a.finish("hk4e", "apply", nil, 0, "5.1", []event{{Kind: "result", OK: boolPtr(true), UserMessage: "更新完成"}}, nil)
	if a.SelectedCode != "hkrpg" || a.page("hkrpg").Completion != "" || !strings.Contains(p.Completion, "更新完成") {
		t.Fatal("background completion changed visible game")
	}
	if err := tt.Click("选择原神"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("更新完成 · 可以启动游戏") {
		t.Fatal("completion banner missing")
	}
	if len(titleCalls) == 0 {
		t.Fatal("launch hook not called")
	}
}
func TestAvailabilityEpochAndWriteGates(t *testing.T) {
	a := fixtureApp(t)
	p := a.page("hk4e")
	p.Querying = true
	p.Busy = true
	p.Active = "apply"
	if !a.can("hkrpg", "install-status") || a.can("hkrpg", "predownload") {
		t.Fatal("write serialization or independent reads broken")
	}
	p.Epoch++
	p.Completion = "更新完成 · 可以启动游戏"
	a.finish("hk4e", "availability", nil, 0, "", []event{{Kind: "availability", Release: &updater.Availability{Available: true}}}, nil)
	if p.Release.Available != true { // original fixture state remains untouched by stale result
		t.Fatal("stale completion changed release")
	}
	a.acceptAvailability(p, event{Release: &updater.Availability{Title: "已是最新"}})
	if p.Status != "" || p.Completion == "" {
		t.Fatal("refresh replaced completion notice")
	}
	a.Blocked = func(code string) bool { return code == "hk4e" }
	if a.canPath("hk4e") || a.can("hk4e", "repair-check") {
		t.Fatal("game session must block file mutation")
	}
}
func TestInstallIdentityRecoveryAndSummary(t *testing.T) {
	a := fixtureApp(t)
	e := event{Kind: "install_plan", Code: "hk4e", PlanID: "fixture", PlanDigest: "digest", Version: "6.0", Target: "/fixture/new", State: "planned", OK: boolPtr(false), Categories: json.RawMessage(`["game","zh-cn","en-us"]`), Space: json.RawMessage(`[{"network_bytes":1073741824,"installed_bytes":2147483648,"cache_bytes":1073741824,"additional_peak_bytes":4294967296,"available_bytes":10737418240}]`)}
	if _, ok := installTerminal("install-preview", "hk4e", nil, []event{e}); !ok {
		t.Fatal("valid preview rejected")
	}
	a.finish("hk4e", "install-preview", nil, 0, "", []event{e}, nil)
	p := a.page("hk4e")
	plan := p.Plan
	for _, s := range []string{"游戏本体", "中文语音", "英语语音", "网络 1.0 GiB", "额外峰值 4.0 GiB", "/fixture/new"} {
		if !strings.Contains(plan.summary(), s) {
			t.Fatal("missing preview detail", s)
		}
	}
	if p.Confirm != "" || !a.can("hk4e", "install-apply") {
		t.Fatal("preview should permit explicit confirmation only")
	}
	e.Kind = "install_result"
	e.State = "published_unregistered"
	e.RetryAction = "register"
	a.finish("hk4e", "install-apply", plan, 0, "", []event{e}, nil)
	if a.Games[0].Version != "5.0" || !a.can("hk4e", "install-retry") || !strings.Contains(p.Status, "不是安装成功") {
		t.Fatal("unregistered install treated as success")
	}
	e.OK = boolPtr(true)
	if _, ok := installTerminal("install-retry", "hk4e", plan, []event{e}); ok {
		t.Fatal("unregistered success accepted")
	}
	e.State = "registered"
	e.PlanDigest = "wrong"
	if _, ok := installTerminal("install-retry", "hk4e", plan, []event{e}); ok {
		t.Fatal("wrong identity accepted")
	}
	e.PlanDigest = "digest"
	a.finish("hk4e", "install-retry", plan, 0, "", []event{e}, nil)
	if a.Games[0].Version != "6.0" || a.Games[0].Dir != "/fixture/new" || p.Completion == "" {
		t.Fatal("registered install not reflected")
	}
	a.Games[0].Version = "7.0"
	e.Kind = "install_state"
	a.finish("hk4e", "install-status", nil, 0, "", []event{e}, nil)
	if a.Games[0].Version != "7.0" {
		t.Fatal("old receipt replaced newer version")
	}
}
func TestProgressStagesAndValidation(t *testing.T) {
	p := progressFrom(event{Phase: "download", Unit: "bytes", Completed: 2 << 20, Total: 4 << 20, ReusedBytes: 1 << 20, SpeedBPS: 1 << 20})
	if p.fraction() != .5 || !strings.Contains(p.label(p.Received), "缓存复用 1.0 MiB") || !strings.Contains(p.label(p.Received), "1.0 MiB/s") {
		t.Fatal(p.label(p.Received))
	}
	if strings.Contains(p.label(p.Received.Add(2*time.Second)), "1.0 MiB/s") {
		t.Fatal("stale speed")
	}
	p = mergeProgress(p, progressFrom(event{Phase: "install", Unit: "bytes", Completed: 10, Total: 20}))
	if p.Completed != 2<<20 || p.visible().fraction() != .5 || strings.Contains(p.visible().label(time.Now()), "/s") {
		t.Fatal("install hidden by network progress")
	}
	p = mergeProgress(p, progressFrom(event{Phase: "download", Unit: "bytes", Completed: 4 << 20, Total: 4 << 20}))
	if p.Phase != "install" {
		t.Fatal("late network completion hid installation")
	}
	for _, e := range []event{{Phase: "download", Unit: "bytes", Completed: 5, Total: 4}, {Phase: "download", Unit: "bytes", SpeedBPS: math.NaN()}, {Phase: "download", Unit: "bytes", SpeedBPS: -1}} {
		if progressFrom(e) != nil {
			t.Fatal("invalid progress accepted")
		}
	}
}
func TestThemePopupAndEmbeddedArt(t *testing.T) {
	a := fixtureApp(t)
	tt := ui.NewTester(a.View, 1120, 800)
	if err := tt.Click("外观设置"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	for _, s := range []string{"自动", "浅色", "深色"} {
		if !tt.HasText(s) {
			t.Fatal("missing appearance option", s)
		}
	}
	a.theme.Mode = "light"
	tt.Frame()
	if swatch(false, 0x22374a) != style.Hex("#a6ded0") {
		t.Fatal("mint selection changed")
	}
	for _, code := range []string{"hk4e", "hkrpg", "nap", "bh3", "hyg"} {
		if picture("games/"+code+"-icon.jpg") == nil || picture("games/"+code+"-banner.jpg") == nil {
			t.Fatal("missing artwork", code)
		}
	}
	p := superellipsePath(ui.Rect{W: 100, H: 100}, [4]float32{24, 24, 24, 24})
	if !p.Contains(8, 8) || p.Contains(.1, .1) {
		t.Fatal("expected superellipse instead of circular corner")
	}
	if fontFamily("Noto Sans CJK SC 11") != "Noto Sans CJK SC" || fontFamily("Sans,10,-1,5") != "sans-serif" {
		t.Fatal("font parsing")
	}

}

func TestBackupSidebarEntryAndGameReturn(t *testing.T) {
	a := fixtureApp(t)
	a.backupPage = &backupUI{selected: map[string]bool{}, revision: ui.NewSignal(0)}
	a.backupOpenSignal = ui.NewSignal(false)
	a.routeRevision = ui.NewSignal(0)
	a.selectedSignal = ui.NewSignal(a.SelectedCode)
	a.AddSidebar = func() {
		ui.Column().Children(func() {
			ui.Button("选择原神").OnClick(func() { a.SelectGame("hk4e") })
			a.renderBackupEntry()
			ui.Button("原神 Wiki").OnClick(func() { a.openWiki("hk4e", "") })
		})
	}
	a.RenderPage = func(code string) bool {
		if a.renderWiki(code) {
			return true
		}
		return false
	}
	tester := ui.NewTester(func() { a.View() }, 1200, 900)
	if err := tester.Click("备份与恢复 ›"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("备份与恢复") || !a.backupOpenSignal.Peek() {
		t.Fatal("sidebar backup entry did not open overlay")
	}
	if err := tester.Click("选择原神"); err != nil {
		t.Fatal(err)
	}
	if a.backupOpenSignal.Peek() || a.backupPage.show {
		t.Fatal("game navigation left backup overlay visible")
	}
	if a.SelectedCode != "hk4e" {
		t.Fatal("game route did not return")
	}
}

func TestWikiSidebarRouteAndReturn(t *testing.T) {
	a := fixtureApp(t)
	a.routeRevision = ui.NewSignal(0)
	a.selectedSignal = ui.NewSignal(a.SelectedCode)
	a.wikiPages = map[string]*wikiView{"hk4e": {code: "hk4e", attempted: map[string]bool{}, expanded: map[int]bool{}, limits: map[int]int{}, visible: 24, revision: ui.NewSignal(0)}}
	a.AddSidebar = func() { ui.Button("原神 Wiki").OnClick(func() { a.openWiki("hk4e", "") }) }
	a.RenderPage = func(code string) bool { return a.renderWiki(code) }
	tester := ui.NewTester(func() { a.View() }, 1200, 900)
	if err := tester.Click("原神 Wiki"); err != nil {
		t.Fatal(err)
	}
	if a.wikiGame != "hk4e" || !tester.HasText("游戏 Wiki") {
		t.Fatal("root route did not open Wiki")
	}
	if err := tester.Click("‹ 返回游戏详情"); err != nil {
		t.Fatal(err)
	}
	if a.wikiGame != "" || !tester.HasText("游戏更新") {
		t.Fatal("root route did not return to game details")
	}
}
