package desktop

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/ui"
)

type resourceUI struct {
	action  accountAction
	key     string
	balance *account.ResourceBalance
	live    bool
	message string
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
	g.resources = resourceUI{action: g.resources.action}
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
	if e != nil {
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
func (a *App) renderResources(c *ui.Context, code string) {
	if !accountSupported(code) {
		return
	}
	s := a.accountState()
	g := s.game(code)
	ui.Column(c.Key("account-resources/" + code)).FillWidth().Gap(12).Padding(18).Radius(21).Background(c.Theme().Surface).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "账号资源").FontSize(17).Bold()
			ui.Spacer(c)
			ui.Text(c, "当前持有 · 不换算抽数").FontSize(12).TextColor(c.Theme().TextMuted)
		})
		if code != "nap" && code != "hkrpg" {
			ui.Text(c, "余额数据源尚未接入").FontSize(14)
			ui.Text(c, "未找到可用的当前余额接口；月度收入不能当作现有余额。").FontSize(12).TextColor(c.Theme().TextMuted)
			return
		}
		a.selectResourceRole(code)
		u := &g.resources
		if s.loading {
			ui.Text(c, "正在读取账号登录状态…")
			return
		}
		if resourceAccountID(s, code) == "" {
			ui.Row(c).Gap(10).Wrap().Children(func() {
				ui.Text(c, "请先登录米游社账号，不需要启动游戏。")
				if ui.Button(c, "账号登录 ›").Clicked() {
					a.openAccount(code)
				}
			})
			return
		}
		ui.Row(c).FillWidth().Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
			if len(g.roles) > 0 {
				old := g.selected
				ui.Select(c.Key("resource-role"), &g.selected, roleLabels(g.roles)).MinWidth(250).Grow(1).Disabled(g.resources.action.busy || g.action.busy || s.authBlocked())
				if old != g.selected {
					g.action.stop()
					g.snapshot = nil
					g.uigf = nil
					a.loadAccountSnapshot(code)
					a.selectResourceRole(code)
				}
			} else {
				ui.Text(c, "尚未加载国服角色")
				if ui.Button(c, "读取角色").Disabled(g.action.busy || s.authBlocked()).Clicked() {
					a.loadAccountRoles(code)
				}
			}
			_, hasRole := g.role()
			label := "刷新余额"
			if u.action.busy {
				label = "正在查询…"
			}
			if ui.Button(c, label).Disabled(!hasRole || u.action.busy || g.action.busy || s.authBlocked()).Clicked() {
				a.refreshResources(code)
			}
		})
		ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
			definitions := account.ZZZResources()
			if code == "hkrpg" {
				definitions = account.StarRailResources()
			}
			for _, def := range definitions {
				ui.Column(c.Key(def.Key)).MinWidth(130).Grow(1).Gap(6).Padding(12, 14).Radius(14).Background(c.Theme().Background).Children(func() {
					ui.Text(c, def.Name).FontSize(12).TextColor(c.Theme().TextMuted)
					ui.Text(c, resourceAmount(u, def.Key)).FontSize(24).Bold()
				})
			}
		})
		ui.Text(c, resourceTimeLabel(u)).FontSize(12).TextColor(c.Theme().TextMuted)
		source := "来源：米游社官方 · 丁尼：暂不支持（接口未返回）"
		if code == "hkrpg" {
			source = "来源：米游社官方养成工具 · 星琼、星轨通票、星轨专票：暂不支持"
		}
		ui.Text(c, source).FontSize(12).TextColor(c.Theme().TextMuted)
		if u.message != "" {
			ui.Text(c, u.message).FontSize(12)
		}
		if g.message != "" && len(g.roles) == 0 {
			ui.Text(c, g.message).FontSize(12)
		}
	})
}
func roleLabels(roles []account.Role) []string {
	out := make([]string, 0, len(roles))
	for _, r := range roles {
		out = append(out, accountRoleLabel(r))
	}
	return out
}
