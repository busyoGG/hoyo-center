package desktop

import (
	"context"
	"errors"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/ui"
	"sort"
	"time"
)

type incomeUI struct {
	action                   accountAction
	identity, month, message string
	cache                    map[string]*account.IncomeSnapshot
	verification             *account.VerificationRequired
	verificationBusy         bool
}
type incomeClient interface {
	FetchIncome(context.Context, *account.Credential, *account.Session, account.Role, string) (*account.IncomeSnapshot, error)
}

func incomeSupported(code string) bool { return code == "hk4e" || code == "hkrpg" }
func (a *App) incomeStore() account.IncomeStore {
	if s := a.accountState(); s.store != nil {
		return s.store.Incomes()
	}
	return account.IncomeStore{Root: accountStateDir()}
}
func (a *App) resetIncome(code string) {
	v := &a.accountState().game(code).income
	v.action.stop()
	*v = incomeUI{action: v.action}
}
func (a *App) selectIncomeRole(code string) {
	s := a.accountState()
	g := s.game(code)
	aid := chronicleAccountID(s, code)
	r, ok := g.role()
	identity := ""
	if ok && aid != "" {
		identity = aid + "/" + r.GameBiz + "/" + r.Region + "/" + r.GameUID
	}
	if g.income.identity == identity && g.income.cache != nil {
		return
	}
	a.resetIncome(code)
	g.income.identity = identity
	g.income.month = time.Now().In(time.FixedZone("CN", 8*3600)).Format("2006-01")
	g.income.cache = map[string]*account.IncomeSnapshot{}
}
func (a *App) loadIncome(code string) {
	a.selectIncomeRole(code)
	s := a.accountState()
	g := s.game(code)
	v := &g.income
	if v.identity == "" {
		return
	}
	if _, ok := v.cache[v.month]; ok {
		return
	}
	v.cache[v.month] = nil
	r, _ := g.role()
	snap, e := a.incomeStore().Load(chronicleAccountID(s, code), r, v.month)
	if e == nil {
		v.cache[v.month] = snap
	} else if !errors.Is(e, account.ErrNotFound) {
		v.message = "本机缓存无法读取，请手动刷新。"
	}
}
func (a *App) openIncome(code string) {
	if !incomeSupported(code) {
		return
	}
	a.openAccount(code)
	s := a.accountState()
	s.income = true
	s.manageAuth = false
	a.loadIncome(code)
}
func (a *App) refreshIncome(code string, parent context.Context) {
	if !incomeSupported(code) {
		return
	}
	a.loadIncome(code)
	s := a.accountState()
	g := s.game(code)
	v := &g.income
	r, ok := g.role()
	client, available := s.client.(incomeClient)
	if !ok || !available || v.identity == "" || v.action.busy || v.verificationBusy || s.authBlocked() {
		return
	}
	identity, month, aid := v.identity, v.month, chronicleAccountID(s, code)
	web, session := s.web, s.session
	ctx, gen := v.action.begin(parent)
	v.message = "正在读取官方收入统计…"
	go func() {
		snap, err := client.FetchIncome(ctx, web, session, r, month)
		a.Update(func() { a.acceptIncome(code, identity, month, aid, r, gen, snap, err) })
	}()
}
func (a *App) acceptIncome(code, identity, month, aid string, r account.Role, gen uint64, snap *account.IncomeSnapshot, err error) {
	s := a.accountState()
	g := s.game(code)
	v := &g.income
	if !v.action.accepts(gen) {
		return
	}
	v.action.stop()
	current, ok := g.role()
	if !ok || v.identity != identity || v.month != month || chronicleAccountID(s, code) != aid || current.GameBiz != r.GameBiz || current.GameUID != r.GameUID || current.Region != r.Region {
		return
	}
	v.verification = nil
	if err != nil {
		errors.As(err, &v.verification)
		v.message = noteError(err) + " 已有缓存保留；不会自动重试。"
		return
	}
	if snap == nil || snap.AccountID != aid || snap.Month != month || snap.Role.GameBiz != r.GameBiz || snap.Role.Region != r.Region || snap.Role.GameUID != r.GameUID {
		v.message = "返回角色或月份不符，已有缓存保留。"
		return
	}
	v.cache[month] = snap
	v.message = "已更新官方收入统计。"
	if e := a.incomeStore().Save(snap); e != nil {
		v.message = "已更新，但本机缓存保存失败。"
	}
}
func (a *App) startIncomeVerification(code string) {
	s := a.accountState()
	g := s.game(code)
	v := &g.income
	client, ok := s.client.(verificationClient)
	if !ok || v.verification == nil || v.action.busy || v.verificationBusy || s.authBlocked() {
		return
	}
	request, identity, month, aid := v.verification, v.identity, v.month, chronicleAccountID(s, code)
	ctx, cancel := context.WithTimeout(a.accountContext(), 10*time.Minute)
	current := func() bool {
		r, ok := g.role()
		return ok && a.accountState() == s && !s.authBlocked() && chronicleAccountID(s, code) == aid && v.identity == identity && v.month == month && identity == aid+"/"+r.GameBiz+"/"+r.Region+"/"+r.GameUID && v.verification == request
	}
	a.runOfficialVerification(ctx, cancel, client, request, current, func(b bool) { v.verificationBusy = b }, func(m string) { v.message = m }, func(verified context.Context) {
		a.refreshIncome(code, account.WithVerifiedRecordContext(verified, verified))
	}, func(bool) {})
}
func (a *App) renderIncome(c *ui.Context, code string) {
	a.loadIncome(code)
	s := a.accountState()
	g := s.game(code)
	v := &g.income
	featureHeading(c, account.IncomeTitle(code), "历史获取量 · 不是当前持有余额 · 不换算抽数")
	if s.session == nil {
		ui.Text(c, "请先登录米游社 App 授权。").Wrap()
		return
	}
	labels := []string{}
	for _, r := range g.roles {
		labels = append(labels, accountRoleLabel(r))
	}
	if len(labels) == 0 {
		ui.Text(c, "尚未加载该游戏角色。")
		if featureButton(c, "加载账号角色").Disabled(g.action.busy || s.authBlocked()).Clicked() {
			a.loadAccountRoles(code)
		}
		return
	}
	busy := v.action.busy || v.verificationBusy
	ui.Row(c).FillWidth().Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
		if ui.Select(c.Key("income-role/"+code), &g.selected, labels).Disabled(busy).Changed() {
			a.loadIncome(code)
		}
		ui.Spacer(c)
		if featureButton(c, "刷新收入").Disabled(busy || s.authBlocked()).Clicked() {
			a.refreshIncome(code, a.accountContext())
		}
	})
	months := []string{v.month}
	for _, snap := range v.cache {
		if snap != nil {
			months = append(months, snap.Available...)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(months)))
	unique := []string{}
	for _, m := range months {
		if len(unique) == 0 || m != unique[len(unique)-1] {
			unique = append(unique, m)
		}
	}
	ui.Row(c).Wrap().Gap(7).Children(func() {
		for _, m := range unique {
			if featureButton(c, m).Disabled(busy).Clicked() {
				v.month = m
				v.message = ""
				v.verification = nil
				a.loadIncome(code)
			}
		}
	})
	snap := v.cache[v.month]
	if snap == nil {
		ui.Text(c, "该月尚无本机收入快照，点击「刷新收入」读取。").TextColor(c.Theme().TextMuted).Wrap()
	} else {
		ui.Row(c).FillWidth().Wrap().Gap(12).Children(func() {
			for _, amount := range snap.Amounts {
				ui.Column(c).Grow(1).MinWidth(200).Padding(20).Gap(8).Radius(21).Background(c.Theme().Surface).Children(func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						a.profileArtwork(c, gameArtworkURL(code, amount.Name), amount.Name, 38)
						ui.Text(c, amount.Name+" · 本月获取").FontSize(13).TextColor(c.Theme().TextMuted)
					})
					ui.Text(c, fmt.Sprintf("%d", amount.Amount)).FontSize(34).Bold().TextColor(c.Theme().Accent)
				})
			}
		})
		for _, amount := range snap.Amounts {
			if len(amount.Categories) == 0 {
				continue
			}
			ui.Column(c).FillWidth().Padding(18).Gap(12).Radius(21).Background(c.Theme().Surface).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					featureIcon(c, "income", 20, c.Theme().Accent)
					ui.Text(c, amount.Name+"收入来源").FontSize(17).Bold()
				})
				for _, category := range amount.Categories {
					ui.Row(c).FillWidth().Gap(12).Children(func() {
						featureIcon(c, featureKind(category.Name), 18, c.Theme().Accent)
						ui.Text(c, category.Name).FontSize(13).Wrap()
						ui.Spacer(c)
						ui.Text(c, fmt.Sprintf("%d", category.Amount)).FontSize(14).Bold()
					})
					if amount.Amount > 0 {
						share := float32(category.Amount) / float32(amount.Amount)
						if share < 0 {
							share = 0
						}
						if share > 1 {
							share = 1
						}
						ui.Box(c).FillWidth().Height(4).Draw(func(p *ui.Painter, r ui.Rect) {
							p.FillPath(SuperellipsePath(r, 2), c.Theme().Accent.Alpha(.08))
							r.W *= share
							if r.W > 0 {
								p.FillPath(SuperellipsePath(r, 2), c.Theme().Accent.Alpha(.55))
							}
						})
					}
				}
			})
		}
		ui.Text(c, "查询于 "+time.Unix(snap.Queried, 0).Local().Format("01-02 15:04")+" · 官方月度统计，更新可能延迟").FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
	}
	if v.message != "" {
		ui.Text(c, v.message).FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
	}
	if v.verification != nil {
		if featureButton(c, "完成官方验证").Disabled(busy || s.authBlocked()).Clicked() {
			a.startIncomeVerification(code)
		}
	}
}
