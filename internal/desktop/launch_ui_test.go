package desktop

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/busyoGG/hoyo-center/internal/updater"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func launchFixture(t *testing.T) (*App, *launchUIState) {
	t.Helper()
	a := &App{Root: t.TempDir(), pages: map[string]*page{}, Games: []updater.Game{{Code: "hk4e", Name: "原神"}}, SelectedCode: "hk4e"}
	s := newLaunchUIState()
	s.ready = true
	for _, code := range launchGames {
		s.known[code] = true
	}
	launchUIs[a] = s
	t.Cleanup(func() { delete(launchUIs, a) })
	return a, s
}
func TestLaunchDraftRoundTrip(t *testing.T) {
	p := launch.ScriptProfile("hk4e")
	p.Method = launch.Method{Kind: "compatibility", Compatibility: launch.NewCompatibility()}
	c := &p.Method.Compatibility
	c.Runner = launch.Proton
	c.Tool = "/tmp/Proton"
	c.Umu = "/tmp/umu-run"
	c.Prefix = filepath.Join(t.TempDir(), "not-created", "prefix")
	c.Executable = "/tmp/Game With Space.exe"
	c.Arguments = []string{"", "a b", "it's", "a\"b", "$(not-a-shell)"}
	c.Wrapper = []string{"gamescope", "--"}
	c.Gamescope = []string{"gamescope", "-W", "1920", "--"}
	c.Environment = map[string]string{"A": "x=y", "B": "value with spaces"}
	c.WaitForPre = false
	c.Mangohud = true
	c.MangohudConfig = "/tmp/hud config"
	dpi := uint32(144)
	c.DPI = &dpi
	pre, post := "/tmp/pre", "/tmp/post"
	c.PreScript = &pre
	c.PostScript = &post
	e := &launchEditor{game: p.Game}
	e.load(p)
	draft, err := e.draft()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(draft, p) {
		t.Fatalf("roundtrip mismatch\n got %#v\nwant %#v", draft.Method, p.Method)
	}
	if _, err := os.Stat(c.Prefix); !os.IsNotExist(err) {
		t.Fatalf("draft created Prefix: %v", err)
	}
}
func TestLaunchDraftValidation(t *testing.T) {
	tests := []struct {
		name      string
		env       []launchEnvRow
		dpi, args string
	}{
		{name: "empty environment name", env: []launchEnvRow{{"", "x"}}},
		{name: "duplicate environment", env: []launchEnvRow{{"A", "1"}, {"A", "2"}}},
		{name: "equals in name", env: []launchEnvRow{{"A=B", "x"}}},
		{name: "NUL value", env: []launchEnvRow{{"A", "\x00"}}},
		{name: "low dpi", dpi: "47"}, {name: "high dpi", dpi: "769"}, {name: "decimal dpi", dpi: "96.0"},
		{name: "unterminated arguments", args: "'unterminated"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := &launchEditor{game: "hk4e"}
			e.load(launch.ScriptProfile("hk4e"))
			e.compatibility = true
			e.environment = tt.env
			e.set("dpi", tt.dpi)
			e.set("args", tt.args)
			if _, err := e.draft(); err == nil {
				t.Fatal("accepted invalid draft")
			}
		})
	}
}
func TestLaunchWordQuoting(t *testing.T) {
	words := []string{"", "simple", "has space", "'", "\\", "\"", "a\nb", "中文", "$HOME; false"}
	got, err := launch.SplitWords(joinLaunchWords(words))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, words) {
		t.Fatalf("%q != %q", got, words)
	}
}
func TestLaunchLoadDetectsUmuWithoutTouchingPaths(t *testing.T) {
	e := &launchEditor{game: "hk4e", umu: "/fixture/umu-run"}
	p := launch.ScriptProfile("hk4e")
	p.Method = launch.Method{Kind: "compatibility", Compatibility: launch.NewCompatibility()}
	p.Method.Runner = launch.Proton
	e.load(p)
	if e.value("umu") != e.umu {
		t.Fatal("detected umu not displayed")
	}
	p.Method.Umu = "/custom/umu-run"
	e.load(p)
	if e.value("umu") != "/custom/umu-run" {
		t.Fatal("overwrote explicit umu")
	}
}
func TestLaunchBlockedStatesAndImmediateReservation(t *testing.T) {
	a, s := launchFixture(t)
	if a.gameBlocked("hk4e") {
		t.Fatal("idle blocked")
	}
	for _, state := range []launch.State{launch.Preparing, launch.Starting, launch.Running, launch.Stopping, launch.Cleaning, launch.Unknown} {
		s.sessions["hk4e"] = &launch.Session{State: state}
		if !a.gameBlocked("hk4e") {
			t.Fatalf("not blocked: %s", state)
		}
	}
	for _, state := range []launch.State{launch.Exited, launch.Failed} {
		s.sessions["hk4e"] = &launch.Session{State: state}
		if a.gameBlocked("hk4e") {
			t.Fatalf("terminal blocked: %s", state)
		}
	}
	s.pending["hk4e"] = true
	if !a.gameBlocked("hk4e") {
		t.Fatal("start submission race")
	}
	s.pending["hk4e"] = false
	s.errors["hk4e"] = "cannot inspect session"
	if !a.gameBlocked("hk4e") {
		t.Fatal("poll failure must fail closed")
	}
	delete(s.errors, "hk4e")
	delete(s.known, "hk4e")
	if !a.gameBlocked("hk4e") {
		t.Fatal("startup inspection must fail closed")
	}
}
func TestLaunchLogTailPreservesUTF8AndHeader(t *testing.T) {
	text := "方案：测试\n状态：运行中\n结果：无\n退出原因：无\n退出码：无\n" + strings.Repeat("中文日志", 20000)
	got := launchLogTail(text)
	if !utf8.ValidString(got) {
		t.Fatal("invalid UTF-8")
	}
	if !strings.HasPrefix(got, "方案：测试\n状态：运行中") || !strings.Contains(got, "最近 128 KiB") {
		t.Fatal("missing header/truncation notice")
	}
	if len(got) > 128*1024+256 {
		t.Fatal("unbounded tail")
	}
	if launchLogTail("small") != "small" {
		t.Fatal("short log modified")
	}
}
func TestLaunchNativeRowAndStopConfirmation(t *testing.T) {
	a, s := launchFixture(t)
	s.sessions["hk4e"] = &launch.Session{State: launch.Running, Message: "运行中"}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { a.renderLaunch("hk4e") })
	}, 820, 420)
	if !tt.HasText("强制停止") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("强制停止"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("确认停止整个会话") || !s.confirming["hk4e"] {
		t.Fatal("stop was not confirmed")
	}
	// Do not click the destructive action: no systemd or actual games in tests.
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if s.confirming["hk4e"] {
		t.Fatal("confirmation not cancelled")
	}
}
func TestLaunchProfileSelectUsesIDs(t *testing.T) {
	p1, p2 := launch.ScriptProfile("hk4e"), launch.ScriptProfile("hk4e")
	p1.Name = "方案一"
	p2.Name = "方案二"
	selected := p1.ID
	tt := ui.NewTester(func() {
		launchProfileSelect(selected, []launch.Profile{p1, p2}, false, func(value string) { selected = value })
	}, 420, 320)
	if err := tt.Click("启动方案"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("方案二"); err != nil {
		t.Fatal(err)
	}
	if selected != p2.ID {
		t.Fatalf("selection lost: %s", selected)
	}
}
func TestPlaytimeInlineCalendarAndSessions(t *testing.T) {
	a, s := launchFixture(t)
	today := launch.Today()
	day := today.Format("2006-01-02")
	p := s.calendar("hk4e")
	p.summary = launch.Summary{TotalMS: 5400000, Days: map[string]int64{day: 5400000}, Records: []launch.Record{{ID: "test", Profile: "测试方案", Status: "forced", Partial: true, Start: today.UnixMilli(), End: today.Add(time.Hour).UnixMilli(), DurationMS: 5400000, Segments: []launch.Segment{{Day: day, DurationMS: 5400000}}}}}
	a.openPlaytime("hk4e")
	tt := ui.NewTester(func() { a.renderPlaytime("hk4e") }, 840, 900)
	if !tt.HasText("原神 · 游玩记录") || (!tt.HasText("测试方案") || !tt.HasText("强制停止") || !tt.HasText("仅统计受管时段 · 记录不完整")) {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("‹ 上月"); err != nil {
		t.Fatal(err)
	}
	if p.month.Equal(launch.MonthStart(today)) {
		t.Fatal("month navigation failed")
	}
	if err := tt.Click("回到本月"); err != nil {
		t.Fatal(err)
	}
	if p.selected != day {
		t.Fatal("today selection lost")
	}
	if err := tt.Click("‹ 返回游戏详情"); err != nil {
		t.Fatal(err)
	}
	if s.playtimeGame != "" {
		t.Fatal("did not return to same card")
	}
}
func TestPlaytimeIntensityAndPerDayDurations(t *testing.T) {
	for i, v := range []int64{0, 1, 3600000, 10800000, 21600000} {
		if playtimeLevel(v) != i {
			t.Fatalf("level %d", i)
		}
	}
	r := launch.Record{Segments: []launch.Segment{{Day: "2026-01-01", DurationMS: 100}, {Day: "2026-01-02", DurationMS: 200}, {Day: "2026-01-01", DurationMS: 300}}}
	if playtimeDayDuration(r, "2026-01-01") != 400 {
		t.Fatal("cross-day duration")
	}
}
func TestLaunchImportWarningsSurviveDraftEditing(t *testing.T) {
	e := &launchEditor{game: "hk4e", umu: "/fixture/umu-run"}
	p := launch.ScriptProfile("hk4e")
	p.Method = launch.Method{Kind: "compatibility", Compatibility: launch.NewCompatibility()}
	preview := launch.ImportPreview{Profile: p, Recognized: []string{"入口", "环境变量"}, Missing: []string{"Wine"}, Unsupported: []string{"未知 Lutris 字段不会执行"}}
	e.applyImport(preview, "DB 中的显示名称")
	e.set("prefix", filepath.Join(t.TempDir(), "nonexistent-prefix"))
	e.set("name", "修改后的名称")
	if _, err := e.draft(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.warnings, "未知 Lutris 字段不会执行") || !strings.Contains(e.warnings, "需补选：Wine") || !strings.Contains(e.warnings, "已识别：入口；环境变量") {
		t.Fatal(e.warnings)
	}
	if !e.advanced {
		t.Fatal("import must expose advanced settings")
	}
}
func TestLaunchNativeEditorTypedPrefixAndEnvironment(t *testing.T) {
	a, s := launchFixture(t)
	e := &launchEditor{app: a, game: "hk4e"}
	p := launch.ScriptProfile("hk4e")
	p.Method = launch.Method{Kind: "compatibility", Compatibility: launch.NewCompatibility()}
	e.load(p)
	e.advanced = true
	e.environment = []launchEnvRow{{"EXAMPLE", "old"}}
	s.profiles["hk4e"] = []launch.Profile{p}
	tt := ui.NewTester(func() { e.view() }, 850, 2200)
	if !tt.HasText("Prefix 路径（可填写尚不存在的新路径）") || !tt.HasText("环境变量 · 每行一项，值无需加引号") || !tt.HasText("等待启动前脚本结束后再启动游戏") {
		t.Fatal(tt.Texts())
	}
	path := filepath.Join(t.TempDir(), "not-created")
	label, ok := tt.Find("Prefix 路径（可填写尚不存在的新路径）")
	if !ok {
		t.Fatal("missing Prefix label")
	}
	tt.ClickAt(ui.Point{X: label.X + 120, Y: label.Y + label.H + 20})
	tt.Type(path)
	if e.value("prefix") != path {
		t.Fatalf("typed Prefix lost: %q", e.value("prefix"))
	}
	if err := tt.Click("值"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("new value with spaces")
	if e.environment[0].value != "new value with spaces" {
		t.Fatalf("environment editing failed: %q", e.environment[0].value)
	}
}
func TestPlaytimeRoutingKeepsPerGameCalendar(t *testing.T) {
	a, s := launchFixture(t)
	p := s.calendar("hk4e")
	p.shift(-2)
	selected := p.selected
	a.openPlaytime("hk4e")
	a.closePlaytime()
	a.openPlaytime("nap")
	a.openPlaytime("hk4e")
	if s.calendar("hk4e").selected != selected {
		t.Fatal("per-game calendar reset")
	}
}

func TestLaunchShortcutBindingsAndOptionalDesktopTempOnly(t *testing.T) {
	a, _ := launchFixture(t)
	p := launch.ScriptProfile("hk4e")
	p.Name = "固定方案"
	d := &launchShortcutDialog{app: a, game: "hk4e", profiles: []launch.Profile{p}, executable: "/fixture/hoyo-center"}
	if d.spec().Profile != nil {
		t.Fatal("default shortcut froze profile")
	}
	d.selected = p.ID
	if d.spec().Profile == nil || d.spec().Profile.ID != p.ID {
		t.Fatal("fixed shortcut did not bind ID")
	}
	root := t.TempDir()
	exe := filepath.Join(root, "hoyo-center")
	if err := os.WriteFile(exe, []byte("not executed"), 0700); err != nil {
		t.Fatal(err)
	}
	spec := d.spec()
	spec.Executable = exe
	loc := launch.Locations{Applications: filepath.Join(root, "applications"), Desktop: filepath.Join(root, "Desktop"), Icons: filepath.Join(root, "icons")}
	results, err := spec.Create(loc, true, false, []byte("fixture icon"))
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("%v", results)
	}
	contents, err := os.ReadFile(results[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(contents), "--profile") || !strings.Contains(string(contents), p.ID) {
		t.Fatal("missing fixed binding")
	}
	if _, err = os.Stat(loc.Desktop); !os.IsNotExist(err) {
		t.Fatal("optional desktop created without consent")
	}
}

func TestLaunchDraftTempStoreDoesNotDependOnInstall(t *testing.T) {
	root := t.TempDir()
	m, err := launch.NewWithPaths(root, launch.Paths{Profiles: filepath.Join(root, "launch.json"), State: filepath.Join(root, "state"), Executable: "/fixture/hoyo-center"})
	if err != nil {
		t.Fatal(err)
	}
	p := launch.ScriptProfile("hk4e")
	p.Name = "未安装也可管理方案"
	if err = m.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	list, err := m.Profiles("hk4e")
	if err != nil || len(list) != 1 {
		t.Fatalf("%v %v", list, err)
	}
	if err = m.SetDefault("hk4e", p.ID); err != nil {
		t.Fatal(err)
	}
	if err = m.DeleteProfile(p.ID); err != nil {
		t.Fatal(err)
	}
}
