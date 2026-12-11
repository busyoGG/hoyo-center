package desktop

import (
	"context"
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/busyoGG/hoyo-center/internal/updater"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func resourceFixture(t *testing.T) (*App, *accountGameUI) {
	t.Helper()
	a := fixtureApp(t)
	web, _ := accountFixtureCredentials(t)
	role := account.Role{GameBiz: "nap_cn", GameUID: "100000001", Region: "prod_gf_cn", Nickname: "演示绳匠", RegionName: "国服"}
	s := &accountUIState{initialized: true, store: account.NewSnapshotStore(t.TempDir()), web: web, games: map[string]*accountGameUI{}}
	accountUIs[a] = s
	t.Cleanup(func() { delete(accountUIs, a) })
	g := s.game("nap")
	g.roles = []account.Role{role}
	g.selected = accountRoleLabel(role)
	a.selectResourceRole("nap")
	g.resources.balance = &account.ResourceBalance{AccountID: web.AccountID(), Role: role, Updated: time.Now().Unix(), Amounts: map[string]int64{"polychrome": 12800, "encrypted_master_tape": 23, "master_tape": 5, "boopon": 0, "monochrome": 60}}
	return a, g
}
func TestResourceCards(t *testing.T) {
	a, g := resourceFixture(t)
	view := func() {
		a.colors()
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16), style.Gap(12)).Children(func() { ui.Text("界面演示 · 非真实账号及余额"); a.renderResources("nap") })
	}
	tt := ui.NewTester(view, 1000, 430)
	for _, s := range []string{"账号资源", "12800", "23", "0", "刷新余额", "来源：米游社官方 · 仅显示接口支持的五类货币与票券"} {
		if !tt.HasText(s) {
			t.Fatal("missing", s, tt.Texts())
		}
	}
	if out := os.Getenv("HOYO_RESOURCE_PREVIEW"); out != "" {
		f, e := os.Create(out)
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		if e = png.Encode(f, tt.Image()); e != nil {
			t.Fatal(e)
		}
	}
	g.resources.live = true
	if resourceTimeLabel(&g.resources)[:len("本次查询")] != "本次查询" {
		t.Fatal("not live")
	}
	g.resources.balance.Updated = time.Now().Add(-6 * time.Minute).Unix()
	if resourceTimeLabel(&g.resources)[:len("过期缓存")] != "过期缓存" {
		t.Fatal("not stale")
	}
	delete(g.resources.balance.Amounts, "boopon")
	if resourceAmount(&g.resources, "boopon") != "未返回" {
		t.Fatal("missing amount disguised as zero")
	}
	other := g.roles[0]
	other.GameUID = "200000002"
	g.roles = append(g.roles, other)
	g.selected = accountRoleLabel(other)
	a.selectResourceRole("nap")
	if g.resources.balance != nil {
		t.Fatal("role switch leaked balance")
	}
	for _, code := range []string{"hk4e", "hkrpg", "bh3", "hyg"} {
		tt = ui.NewTester(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { a.renderResources(code) })
		}, 600, 220)
		if tt.HasText("账号资源") || tt.HasText("余额数据源尚未接入") {
			t.Fatal(tt.Texts())
		}
	}
}
func TestResourceLogoutClearsBalance(t *testing.T) {
	a, g := resourceFixture(t)
	a.clearAccountGames("nap")
	if g.resources.balance != nil || g.resources.key != "" {
		t.Fatal("logout retained balance")
	}
}

func TestResourceRefreshFailureAndStaleResult(t *testing.T) {
	a, g := resourceFixture(t)
	s := a.accountState()
	cred := s.web
	r := g.roles[0]
	key := g.resources.key
	old := g.resources.balance
	if e := a.resourceStore().Save(old); e != nil {
		t.Fatal(e)
	}
	_, gen := g.resources.action.begin(context.Background())
	g.resources.live = false
	a.acceptResources("nap", cred, r, key, gen, nil, account.ErrCredentials)
	if g.resources.balance != old || g.resources.action.busy || g.resources.message == "" {
		t.Fatal("failed refresh dropped cache or hid error")
	}
	cached, e := a.resourceStore().Load(cred.AccountID(), r)
	if e != nil || cached.Amounts["polychrome"] != 12800 {
		t.Fatal("failed refresh changed persisted cache")
	}
	_, previous := g.resources.action.begin(context.Background())
	a.resetResources("nap")
	g.resources.key = key
	_, current := g.resources.action.begin(context.Background())
	if current == previous {
		t.Fatal("request generation reused after reset")
	}
	b := &account.ResourceBalance{AccountID: cred.AccountID(), Role: r, Updated: time.Now().Unix(), Amounts: map[string]int64{"polychrome": 55}}
	a.acceptResources("nap", cred, r, key, previous, b, nil)
	if g.resources.balance != nil {
		t.Fatal("outdated request applied after role reload")
	}
	a.acceptResources("nap", cred, r, key, current, b, nil)
	if g.resources.balance != b || !g.resources.live {
		t.Fatal("valid result not applied")
	}
	cached, e = a.resourceStore().Load(cred.AccountID(), r)
	if e != nil || cached.Amounts["polychrome"] != 55 {
		t.Fatal("refresh not persisted")
	}
	_, gen = g.resources.action.begin(context.Background())
	s.web = nil
	a.acceptResources("nap", cred, r, key, gen, old, nil)
	if g.resources.balance != b {
		t.Fatal("old account request applied after logout")
	}
}
func TestResourceNarrowAndMissingLogin(t *testing.T) {
	a, _ := resourceFixture(t)
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12)).Children(func() { a.renderResources("nap") })
	}, 360, 850)
	for _, def := range account.ZZZResources() {
		r, ok := tt.Find(def.Name)
		if !ok || r.X < 0 || r.X+r.W > 360 {
			t.Fatal("narrow layout overflow", def.Name, r)
		}
	}
	a.accountState().web = nil
	tt = ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { a.renderResources("nap") })
	}, 600, 300)
	if !tt.HasText("账号登录 ›") || tt.HasText("12800") {
		t.Fatal("missing login leaked balance")
	}
}

func TestZZZResourceFullDetailsVisible(t *testing.T) {
	a, g := resourceFixture(t)
	g.resources.message = "界面演示 · 非真实账号及余额"
	a.Games = append(a.Games, updater.Game{Code: "nap", Name: "绝区零", Version: "3.4.0"})
	a.SelectedCode = "nap"
	WireFeatures(a)
	for _, mode := range []string{"dark", "light"} {
		a.theme.Mode = mode
		tt := ui.NewTester(a.View, 1250, 1300)
		if !tt.HasText("账号资源") || !tt.HasText("刷新余额") || !tt.HasText("12800") {
			t.Fatal("ZZZ resource card missing in details", tt.Texts())
		}
		if prefix := os.Getenv("HOYO_RESOURCE_FULL_PREVIEW"); prefix != "" {
			f, e := os.Create(prefix + "-" + mode + ".png")
			if e != nil {
				t.Fatal(e)
			}
			if e = png.Encode(f, tt.Image()); e != nil {
				f.Close()
				t.Fatal(e)
			}
			f.Close()
		}
	}
}

func starResourceFixture(t *testing.T) (*App, *accountGameUI) {
	a, _ := resourceFixture(t)
	state := a.accountState()
	_, state.session = accountFixtureCredentials(t)
	g := state.game("hkrpg")
	r := account.Role{GameBiz: "hkrpg_cn", GameUID: "200000001", Region: "prod_gf_cn", Nickname: "演示开拓者", RegionName: "国服"}
	g.roles = []account.Role{r}
	g.selected = accountRoleLabel(r)
	a.selectResourceRole("hkrpg")
	g.resources.balance = &account.ResourceBalance{AccountID: state.session.AccountID(), Role: r, Updated: time.Now().Unix(), Amounts: map[string]int64{"credits": 1234567}}
	return a, g
}
func TestStarResourceCardAndRoleIsolation(t *testing.T) {
	a, g := starResourceFixture(t)
	tt := ui.NewTester(func() {
		a.colors()
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(16), style.Gap(12)).Children(func() { ui.Text("界面演示 · 非真实账号及余额"); a.renderResources("hkrpg") })
	}, 1000, 350)
	if tt.HasText("账号资源") || tt.HasText("信用点") || tt.HasText("1234567") {
		t.Fatal("unfinished Star Rail resources visible", tt.Texts())
	}
	old := g.resources.balance
	r := g.roles[0]
	cred := a.accountState().web
	key := g.resources.key
	_, gen := g.resources.action.begin(context.Background())
	a.acceptResources("hkrpg", cred, r, key, gen, nil, account.ErrCredentials)
	if g.resources.balance != old || g.resources.live || g.resources.message == "" {
		t.Fatal("failure lost cache or remained live")
	}
	other := r
	other.GameUID = "200000002"
	g.roles = append(g.roles, other)
	g.selected = accountRoleLabel(other)
	a.selectResourceRole("hkrpg")
	if g.resources.balance != nil {
		t.Fatal("star role leak")
	}
	a.clearAccountGames("hkrpg")
	if g.resources.key != "" || g.resources.balance != nil {
		t.Fatal("star logout leak")
	}
}
