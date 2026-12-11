package desktop

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func chronicleFixture(t *testing.T) (*App, *accountGameUI) {
	a, g := resourceFixture(t)
	s := a.accountState()
	_, s.session = accountFixtureCredentials(t)
	s.client = &chronicleFake{}
	a.openChronicle("nap")
	g.chronicle.mode = "hadal_info_v2"
	g.chronicle.tab = "battle"
	a.selectChronicleRole("nap")
	r, _ := g.role()
	snap := &account.Chronicle{Version: 1, AccountID: s.web.AccountID(), Role: r, Section: "hadal_info_v2", Updated: time.Now().Unix(), Seasons: []account.BattleSeason{{ID: "1", Title: "式舆防卫战 · 演示周期", Period: "12-01 04:00 → 12-15 03:59", Summary: "评级 S · 得分 42,800", Stages: []account.BattleStage{{Title: "第五防线 · 第一战", Result: "评级 S · 得分 21,400", Teams: []account.BattleTeam{{Label: "出战配队", Detail: "用时 01:32", Members: []account.BattleMember{{Name: "艾莲", Level: 60, Rank: "1"}, {Name: "莱卡恩", Level: 60, Rank: "0"}, {Name: "苍角", Level: 60, Rank: "6"}}}}}, {Title: "第五防线 · 第二战", Result: "评级 S · 得分 21,400", Teams: []account.BattleTeam{{Label: "出战配队", Detail: "用时 01:18", Members: []account.BattleMember{{Name: "朱鸢", Level: 60, Rank: "0"}, {Name: "青衣", Level: 60, Rank: "1"}, {Name: "妮可", Level: 60, Rank: "6"}}}}}}}}}
	g.chronicle.cache[g.chronicle.key()] = snap
	start := time.Now().Add(-24 * time.Hour).Unix()
	end := time.Now().Add(6 * 24 * time.Hour).Unix()
	g.chronicle.cache["calendar/false"] = &account.Chronicle{Version: 1, AccountID: s.web.AccountID(), Role: r, Section: "calendar", Updated: time.Now().Unix(), Items: []account.CalendarItem{{ID: "1", Kind: "banner", Title: "独家频段 · 演示限定调频", Start: start, End: end, Featured: []string{"演示代理人 A", "演示代理人 B", "演示代理人 C"}}, {ID: "2", Kind: "banner", Title: "音擎频道 · 演示音擎调频", Start: start, End: end, Featured: []string{"演示音擎 A", "演示音擎 B"}}, {ID: "3", Kind: "banner", Title: "已公告 · 下一期演示调频", Start: end, End: end + 7*24*3600, Featured: []string{"演示代理人 D"}}, {ID: "4", Kind: "event", Title: "限时活动 · 演示委托", Detail: "查看活动开放时间与官方说明；此页不会代领活动奖励。", Start: start, End: end}, {ID: "5", Kind: "event", Title: "周期挑战 · 演示防线", Detail: "活动日历包含周期内容；配队与成绩在“周期战斗”中查看。", Start: start, End: end}}}
	return a, g
}

type chronicleFake struct {
	accountClient
	err                    error
	started, release, done chan struct{}
}

func (f *chronicleFake) FetchChronicle(ctx context.Context, w *account.Credential, s *account.Session, r account.Role, section string, previous bool) (*account.Chronicle, error) {
	if f.started != nil {
		close(f.started)
		defer close(f.done)
		select {
		case <-f.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if f.err != nil {
		return nil, f.err
	}
	return &account.Chronicle{Version: 1, AccountID: w.AccountID(), Role: r, Section: section, Previous: previous, Updated: time.Now().Unix()}, nil
}
func TestChronicleUIAndIsolation(t *testing.T) {
	a, g := chronicleFixture(t)
	view := func() {
		a.colors()
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(12)).Children(func() {
			if os.Getenv("HOYO_OPEN_BANNER_PREVIEW") != "" {
				ui.Text("演示数据 · 仅展示已开启卡池，非真实日历").Style(style.FontSize(12))
			}
			a.renderChronicle("nap")
		})
	}
	tt := ui.NewTester(view, 1000, 1050)
	for _, label := range []string{"卡池 · 活动 · 战绩", "第五防线 · 第一战", "艾莲", "妮可", "刷新官方数据"} {
		if !tt.HasText(label) {
			t.Fatal("missing", label, tt.Texts())
		}
	}
	if e := tt.Click("卡池"); e != nil {
		t.Fatal(e)
	}
	if !tt.HasText("独家频段 · 演示限定调频") {
		t.Fatal(tt.Texts())
	}
	if tt.HasText("第五防线 · 第一战") {
		t.Fatal("battle remains")
	}
	if out := os.Getenv("HOYO_OPEN_BANNER_PREVIEW"); out != "" {
		f, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	if tt.HasText("即将开始") || tt.HasText("已公告 · 下一期演示调频") {
		t.Fatal("unopened banner visible")
	}
	if e := tt.Click("活动"); e != nil {
		t.Fatal(e)
	}
	if !tt.HasText("即将开始") {
		t.Fatal("upcoming event filter lost")
	}
	if e := tt.Click("即将开始"); e != nil {
		t.Fatal(e)
	}
	if tt.HasText("限时活动 · 演示委托") {
		t.Fatal("event filter")
	}

	old := g.roles[0]
	other := old
	other.GameUID = "200000002"
	g.roles = append(g.roles, other)
	g.selected = accountRoleLabel(other)
	a.selectChronicleRole("nap")
	for _, snap := range g.chronicle.cache {
		if snap != nil {
			t.Fatal("role cache leaked")
		}
	}
	g.selected = accountRoleLabel(old)
	a.selectChronicleRole("nap")
	g.chronicle.cache["calendar/false"] = &account.Chronicle{}
	a.clearAccountGames("nap")
	if g.chronicle.cache != nil {
		t.Fatal("logout retained view")
	}
	for _, e := range []error{&account.APIError{Code: 1034}, &account.APIError{Code: 10035}} {
		if !strings.Contains(chronicleError(e), "完成官方验证") {
			t.Fatal("verification gate not actionable")
		}
	}
}
func TestChronicleRejectsLateRoleResponse(t *testing.T) {
	a, g := chronicleFixture(t)
	f := &chronicleFake{started: make(chan struct{}), release: make(chan struct{}), done: make(chan struct{})}
	a.accountState().client = f
	a.refreshChronicle("nap")
	<-f.started
	old := g.roles[0]
	other := old
	other.GameUID = "200000002"
	g.roles = append(g.roles, other)
	g.selected = accountRoleLabel(other)
	a.selectChronicleRole("nap")
	close(f.release)
	<-f.done
	for _, snap := range g.chronicle.cache {
		if snap != nil {
			t.Fatal("late response leaked")
		}
	}
}
func TestChronicleNavigation(t *testing.T) {
	a, _ := chronicleFixture(t)
	WireFeatures(a)
	tt := ui.NewTester(a.View, 1200, 1000)
	if !tt.HasText("卡池 · 活动 · 战绩") {
		t.Fatal("not routed")
	}
	a.SelectGame("hk4e")
	if a.accountState().show {
		t.Fatal("page carried")
	}
	a.openAccount("hk4e")
	if a.accountState().chronicle {
		t.Fatal("gacha entry stuck in chronicle")
	}
}
func TestChroniclePreview(t *testing.T) {
	out := os.Getenv("HOYO_CHRONICLE_PREVIEW")
	if out == "" {
		t.Skip("preview only")
	}
	noErr := func(e error) {
		if e != nil {
			t.Fatal(e)
		}
	}
	noErr(os.MkdirAll(out, 0755))
	for _, tab := range []string{"banner", "event", "battle"} {
		a, g := chronicleFixture(t)
		g.chronicle.tab = tab
		a.selectChronicleRole("nap")
		view := func() {
			a.colors()
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(26), style.Gap(14)).Children(func() {
				ui.Text("界面演示 · 非真实账号、卡池及战绩").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				a.renderChronicle("nap")
			})
		}
		tt := ui.NewTester(view, 1100, 920)
		f, e := os.Create(filepath.Join(out, tab+".png"))
		noErr(e)
		noErr(png.Encode(f, tt.Image()))
		noErr(f.Close())
	}
}
