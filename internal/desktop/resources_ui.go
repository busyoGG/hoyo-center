package desktop

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type resourceUI struct {
	action   accountAction
	key      string
	balance  *account.ResourceBalance
	live     bool
	message  string
	revision *ui.Signal[int]
}
type starResourceClient interface {
	FetchStarRailResources(context.Context, *account.Session, account.Role) (*account.ResourceBalance, error)
}

func resourceAccountID(s *accountUIState, code string) string {
	if code == "hkrpg" {
		if s.session != nil {
			return s.session.AccountID()
		}
		return ""
	}
	if s.web != nil {
		return s.web.AccountID()
	}
	return ""
}

type resourceClient interface {
	FetchZZZResources(context.Context, *account.Credential, account.Role) (*account.ResourceBalance, error)
}

func (u *resourceUI) signal() *ui.Signal[int] {
	if u.revision == nil {
		u.revision = ui.NewSignal(0)
	}
	return u.revision
}

func (u *resourceUI) changed() {
	revision := u.signal()
	revision.Set(revision.Peek() + 1)
}

func (a *App) resourceStore() account.ResourceStore {
	s := a.accountState()
	if s.store != nil {
		return s.store.Resources()
	}
	return account.ResourceStore{Root: accountStateDir()}
}
func (a *App) resetResources(code string) {
	g := a.accountState().game(code)
	g.resources.action.stop()
	revision := g.resources.revision
	g.resources = resourceUI{action: g.resources.action, revision: revision}
	g.resources.changed()
}
func (a *App) selectResourceRole(code string) {
	s := a.accountState()
	g := s.game(code)
	r, ok := g.role()
	key := ""
	aid := resourceAccountID(s, code)
	if ok && aid != "" {
		key = aid + "/" + r.GameBiz + "/" + r.Region + "/" + r.GameUID
	}
	if g.resources.key == key {
		return
	}
	a.resetResources(code)
	g.resources.key = key
	if key == "" {
		return
	}
	b, e := a.resourceStore().Load(aid, r)
	if e == nil {
		g.resources.balance = b
	} else if !errors.Is(e, account.ErrNotFound) {
		g.resources.message = "本地余额缓存无法读取，请刷新重试。"
	}
	g.resources.changed()
}
func (a *App) refreshResources(code string) {
	if code != "nap" && code != "hkrpg" {
		return
	}
	s := a.accountState()
	g := s.game(code)
	a.selectResourceRole(code)
	r, ok := g.role()
	if !ok || resourceAccountID(s, code) == "" || s.authBlocked() || g.action.busy || g.resources.action.busy {
		return
	}
	client, zzzOK := s.client.(resourceClient)
	starClient, starOK := s.client.(starResourceClient)
	if (code == "nap" && !zzzOK) || (code == "hkrpg" && !starOK) {
		return
	}
	cred := s.web
	session := s.session
	key := g.resources.key
	ctx, gen := g.resources.action.begin(a.accountContext())
	g.resources.message = ""
	g.resources.live = false
	g.resources.changed()
	go func() {
		var b *account.ResourceBalance
		var e error
		if code == "hkrpg" {
			b, e = starClient.FetchStarRailResources(ctx, session, r)
		} else {
			b, e = client.FetchZZZResources(ctx, cred, r)
		}
		a.Update(func() {
			if code == "hkrpg" && s.session != session {
				return
			}
			a.acceptResources(code, cred, r, key, gen, b, e)
		})
	}()
}
func (a *App) acceptResources(code string, cred *account.Credential, r account.Role, key string, gen uint64, b *account.ResourceBalance, e error) {
	s := a.accountState()
	g := s.game(code)
	u := &g.resources
	if !u.action.accepts(gen) || u.key != key || (code == "nap" && s.web != cred) {
		return
	}
	current, exists := g.role()
	if !exists || current.GameUID != r.GameUID || current.Region != r.Region || current.GameBiz != r.GameBiz {
		u.action.stop()
		return
	}
	u.action.stop()
	defer a.continueAccountSync(code)
	defer u.changed()
	if e != nil {
		a.detailRefreshResult(code, "resources", e)
		u.message = "刷新失败：" + accountError(e)
		return
	}
	if b == nil || b.AccountID != resourceAccountID(s, code) || b.Role.GameUID != r.GameUID || b.Role.Region != r.Region || b.Role.GameBiz != r.GameBiz {
		u.message = "返回角色与所选角色不符，未更新余额。"
		return
	}
	u.balance = b
	u.live = true
	if e = a.resourceStore().Save(b); e != nil {
		u.message = "余额查询成功，但本地缓存保存失败。"
	}
}
func resourceAmount(u *resourceUI, key string) string {
	if u.balance == nil {
		return "—"
	}
	n, ok := u.balance.Amounts[key]
	if !ok {
		return "未返回"
	}
	return fmt.Sprintf("%d", n)
}
func resourceTimeLabel(u *resourceUI) string {
	if u.balance == nil {
		return "尚未查询 · 不会将缺失值显示为 0"
	}
	label := "缓存"
	if u.live {
		label = "本次查询"
	}
	if time.Since(time.Unix(u.balance.Updated, 0)) > 5*time.Minute {
		label = "过期缓存"
	}
	return label + " · 获取于 " + time.Unix(u.balance.Updated, 0).Local().Format("2006-01-02 15:04:05") + " · 非实时推送"
}
func (a *App) renderResources(code string) {
	if code != "nap" {
		return
	}
	s := a.accountState()
	g := s.game(code)
	u := &g.resources
	u.signal()
	s.revisionSignal()
	a.selectResourceRole(code)
	ui.Column().Key("account-resources/"+code).Style(style.Width(style.Fill), style.Gap(12), style.Padding(18), style.Radius(21), style.Background(style.Palette.Surface)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
			featureIcon("star", 22, style.Palette.Accent)
			ui.Text("账号资源").Style(style.FontSize(17), style.FontWeight(style.Bold))
			ui.Spacer()
			ui.Text("当前持有 · 不换算抽数").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		})
		ui.Show(func() bool { _ = s.revisionSignal().Get(); return s.loading }, func() {
			ui.Text("正在读取账号登录状态…")
		})
		ui.Show(func() bool { _ = s.revisionSignal().Get(); return !s.loading && resourceAccountID(s, code) == "" }, func() {
			ui.Row().Style(style.Gap(10), style.Wrap(true)).Children(func() {
				ui.Text("请先登录米游社账号，不需要启动游戏。")
				featureButton("账号登录 ›").OnClick(func() { a.openAccount(code) })
			})
		})
		ui.Show(func() bool { _ = s.revisionSignal().Get(); return !s.loading && resourceAccountID(s, code) != "" }, func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Wrap(true), style.Align(style.Center)).Children(func() {
				ui.Show(func() bool { return g.rolesAvailable().Get() }, func() {
					ui.Select(g.roleSelection(), func() []string { return roleLabels(g.roles) }).Key("resource-role").Style(style.MinWidth(250), style.Grow(1)).Disabled(func() bool {
						_ = g.revisionSignal().Get()
						_ = u.revision.Get()
						_ = s.revisionSignal().Get()
						return u.action.busy || g.action.busy || s.authBlocked()
					}).OnChange(func() {
						g.acceptRoleSelection()
						g.action.stop()
						g.snapshot = nil
						g.setUIGF(nil)
						a.loadAccountSnapshot(code)
						a.selectResourceRole(code)
					})
				}, func() {
					ui.Text("尚未加载国服角色")
					featureButton("读取角色").Disabled(func() bool {
						_ = g.revisionSignal().Get()
						_ = s.revisionSignal().Get()
						return g.action.busy || s.authBlocked()
					}).OnClick(func() {
						a.loadAccountRoles(code)
					})
				})
				featureButton("刷新余额").Disabled(func() bool {
					_ = g.revisionSignal().Get()
					_ = u.revision.Get()
					_ = s.revisionSignal().Get()
					_, roleReady := g.role()
					return !roleReady || u.action.busy || g.action.busy || s.authBlocked()
				}).OnClick(func() {
					a.refreshResources(code)
				})
			})
			ui.Dynamic(func() {
				_ = u.revision.Get()
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10)).Children(func() {
					for _, def := range account.ZZZResources() {
						ui.Column().Key(def.Key).Style(style.MinWidth(130), style.Grow(1), style.Gap(6), style.Padding(12, 14), style.Radius(14), style.Background(style.Palette.Background)).Children(func() {
							ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
								featureIcon(featureKind(def.Name), 20, style.Palette.Accent)
								ui.Text(def.Name).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
							})
							ui.Text(resourceAmount(u, def.Key)).Style(style.FontSize(24), style.FontWeight(style.Bold))
						})
					}
				})
				ui.Text(resourceTimeLabel(u)).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Show(func() bool { _ = u.revision.Get(); return u.message != "" }, func() {
				ui.Text(func() string { _ = u.revision.Get(); return u.message }).Style(style.FontSize(12))
			})
			ui.Show(func() bool { _ = g.revisionSignal().Get(); return g.message != "" && len(g.roles) == 0 }, func() {
				ui.Text(func() string { _ = g.revisionSignal().Get(); return g.message }).Style(style.FontSize(12))
			})
		})
		ui.Text("来源：米游社官方 · 仅显示接口支持的五类货币与票券").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	})
}

func roleLabels(roles []account.Role) []string {
	out := make([]string, 0, len(roles))
	for _, r := range roles {
		out = append(out, accountRoleLabel(r))
	}
	return out
}
