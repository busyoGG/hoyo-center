package desktop

import (
	"context"
	"errors"
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func incomeFixture(t *testing.T) (*App, *accountUIState, *incomeUI, *account.IncomeSnapshot) {
	a, s, r := profileTestApp(t, "hkrpg")
	a.selectIncomeRole("hkrpg")
	v := &s.game("hkrpg").income
	snap := &account.IncomeSnapshot{Version: 1, AccountID: chronicleAccountID(s, "hkrpg"), Role: r, Month: v.month, Available: []string{v.month, "2026-11", "2026-10"}, Queried: time.Now().Unix(), Amounts: []account.IncomeAmount{{Key: "hcoin", Name: "星琼", Amount: 8570, Categories: []account.IncomeCategory{{Name: "每日活跃", Amount: 1800}, {Name: "活动奖励", Amount: 3600}, {Name: "其他", Amount: 3170}}}, {Key: "rails_pass", Name: "星轨通票与星轨专票", Amount: 12}}}
	return a, s, v, snap
}
func TestIncomeFailureAndRoleIsolation(t *testing.T) {
	a, s, v, snap := incomeFixture(t)
	r := snap.Role
	aid := snap.AccountID
	_, gen := v.action.begin(context.Background())
	a.acceptIncome("hkrpg", v.identity, v.month, aid, r, gen, snap, nil)
	if v.cache[v.month] != snap {
		t.Fatal("not accepted")
	}
	_, gen = v.action.begin(context.Background())
	a.acceptIncome("hkrpg", v.identity, v.month, aid, r, gen, nil, errors.New("offline"))
	if v.cache[v.month] != snap || !strings.Contains(v.message, "缓存保留") {
		t.Fatal("failure lost cache")
	}
	old, month := v.identity, v.month
	_, gen = v.action.begin(context.Background())
	other := r
	other.GameUID = "200000000"
	g := s.game("hkrpg")
	g.roles = append(g.roles, other)
	g.selected = accountRoleLabel(other)
	a.selectIncomeRole("hkrpg")
	a.acceptIncome("hkrpg", old, month, aid, r, gen, snap, nil)
	if v.cache[v.month] != nil {
		t.Fatal("late reply leak")
	}
	g.selected = accountRoleLabel(r)
	a.loadIncome("hkrpg")
	if v.cache[v.month] == nil {
		t.Fatal("cache restore")
	}
	s.session = nil
	s.web = nil
	a.selectIncomeRole("hkrpg")
	if v.identity != "" || len(v.cache) > 0 {
		t.Fatal("logout leak")
	}
	a.openIncome("hkrpg")
	a.openAccount("hkrpg")
	if s.income {
		t.Fatal("routing leaked")
	}
	if incomeSupported("nap") {
		t.Fatal("unreadable source exposed")
	}
}
func TestIncomeLayoutPreview(t *testing.T) {
	for _, mode := range []string{"dark", "light"} {
		for _, width := range []int{620, 1120} {
			a, s, v, snap := incomeFixture(t)
			a.theme.Mode = mode
			v.cache[v.month] = snap
			s.income = true
			tester := ui.NewTester(func() {
				a.colors()
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24), style.Gap(14), style.Background(style.Palette.Background)).Children(func() {
					ui.Text("演示数据 · 非真实账号收入").Style(style.FontSize(12))
					a.renderIncome("hkrpg")
				})
			}, float32(width), 850)
			if !tester.HasText("开拓月历") {
				t.Fatal("not rendered")
			}
			if dir := os.Getenv("HOYO_INCOME_PREVIEW"); dir != "" {
				os.MkdirAll(dir, 0700)
				name := mode + "-wide.png"
				if width == 620 {
					name = mode + "-narrow.png"
				}
				f, e := os.Create(filepath.Join(dir, name))
				if e != nil {
					t.Fatal(e)
				}
				e = png.Encode(f, tester.Image())
				f.Close()
				if e != nil {
					t.Fatal(e)
				}
			}
		}
	}
}
