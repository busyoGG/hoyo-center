package desktop

import (
	"context"
	"errors"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"sort"
	"strings"
	"time"
)

type incomeUI struct {
	action                   accountAction
	revision                 *ui.Signal[int]
	identity, month, message string
	cache                    map[string]*account.IncomeSnapshot
	verification             *account.VerificationRequired
	verificationBusy         bool
}

func (v *incomeUI) changed() {
	if v.revision != nil {
		v.revision.Set(v.revision.Peek() + 1)
	}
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
	*v = incomeUI{action: v.action, revision: v.revision}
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
	g.income.changed()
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
	v.changed()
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
	v.changed()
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
	defer v.changed()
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
	a.runOfficialVerification(ctx, cancel, client, request, current, func(b bool) { v.verificationBusy = b; v.changed() }, func(m string) { v.message = m; v.changed() }, func(verified context.Context) {
		a.refreshIncome(code, account.WithVerifiedRecordContext(verified, verified))
	}, func(bool) {})
}
func (a *App) renderIncome(code string) {
	a.loadIncome(code)
	s := a.accountState()
	g := s.game(code)
	v := &g.income
	if v.revision == nil {
		v.revision = ui.NewSignal(0)
	}
	accountRevision := s.revisionSignal()
	rolesAvailable := g.rolesAvailable()
	featureHeading(account.IncomeTitle(code), "历史获取量 · 不是当前持有余额 · 不换算抽数")
	ui.Show(func() bool {
		_ = accountRevision.Get()
		return s.session == nil
	}, func() { ui.Text("请先登录米游社 App 授权。") })
	ui.Show(func() bool {
		_ = accountRevision.Get()
		return s.session != nil && !rolesAvailable.Get()
	}, func() {
		ui.Text("尚未加载该游戏角色。")
		featureButton("加载账号角色").Disabled(func() bool {
			_ = accountRevision.Get()
			_ = g.revisionSignal().Get()
			return g.action.busy || s.authBlocked()
		}).OnClick(func() { a.loadAccountRoles(code) })
	})
	ui.Show(func() bool {
		_ = accountRevision.Get()
		return s.session != nil && rolesAvailable.Get()
	}, func() { a.renderIncomeReady(code, s, g) })
}

func (a *App) renderIncomeReady(code string, s *accountUIState, g *accountGameUI) {
	a.loadIncome(code)
	v := &g.income
	accountRevision := s.revisionSignal()
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10), style.Align(style.Center)).Children(func() {
		ui.Select(g.roleSelection(), func() []string {
			labels := make([]string, 0, len(g.roles))
			for _, role := range g.roles {
				labels = append(labels, accountRoleLabel(role))
			}
			return labels
		}).Key("income-role/" + code).Disabled(func() bool { _ = v.revision.Get(); return v.action.busy || v.verificationBusy }).OnChange(func() {
			g.acceptRoleSelection()
			a.loadIncome(code)
		})
		ui.Spacer()
		featureButton("刷新收入").Disabled(func() bool {
			_ = v.revision.Get()
			_ = accountRevision.Get()
			return v.action.busy || v.verificationBusy || s.authBlocked()
		}).OnClick(func() {
			a.refreshIncome(code, a.accountContext())
		})
	})
	monthList := func() []string {
		months := []string{v.month}
		for _, snap := range v.cache {
			if snap != nil {
				months = append(months, snap.Available...)
			}
		}
		sort.Sort(sort.Reverse(sort.StringSlice(months)))
		unique := months[:0]
		for _, m := range months {
			if len(unique) == 0 || m != unique[len(unique)-1] {
				unique = append(unique, m)
			}
		}
		return unique
	}
	ui.DynamicOn(func() string {
		_ = v.revision.Get()
		return strings.Join(monthList(), "\x00")
	}, func(_ string) {
		ui.Row().Style(style.Wrap(true), style.Gap(7)).Children(func() {
			for _, m := range monthList() {
				featureButton(m).Disabled(func() bool { _ = v.revision.Get(); return v.action.busy || v.verificationBusy }).OnClick(func() {
					v.month = m
					v.message = ""
					v.verification = nil
					a.loadIncome(code)
					v.changed()
				})
			}
		})
	})
	ui.Dynamic(func() {
		_ = v.revision.Get()
		snap := v.cache[v.month]
		if snap == nil {
			ui.Text("该月尚无本机收入快照，点击「刷新收入」读取。").Style(style.TextColor(style.Palette.TextMuted))
		} else {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(12)).Children(func() {
				for _, amount := range snap.Amounts {
					ui.Column().Style(style.Grow(1), style.MinWidth(200), style.Padding(20), style.Gap(8), style.Radius(21), style.Background(style.Palette.Surface)).Children(func() {
						ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
							a.profileArtwork(gameArtworkURL(code, amount.Name), amount.Name, 38)
							ui.Text(amount.Name+" · 本月获取").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
						})
						ui.Textf("%d", amount.Amount).Style(style.FontSize(34), style.FontWeight(style.Bold), style.TextColor(style.Palette.Accent))
					})
				}
			})
			for _, amount := range snap.Amounts {
				if len(amount.Categories) == 0 {
					continue
				}
				ui.Column().Style(style.Width(style.Fill), style.Padding(18), style.Gap(12), style.Radius(21), style.Background(style.Palette.Surface)).Children(func() {
					ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
						featureIcon("income", 20, style.Palette.Accent)
						ui.Text(amount.Name+"收入来源").Style(style.FontSize(17), style.FontWeight(style.Bold))
					})
					for _, category := range amount.Categories {
						ui.Row().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
							featureIcon(featureKind(category.Name), 18, style.Palette.Accent)
							ui.Text(category.Name).Style(style.FontSize(13))
							ui.Spacer()
							ui.Textf("%d", category.Amount).Style(style.FontSize(14), style.FontWeight(style.Bold))
						})
						if amount.Amount > 0 {
							share := float32(category.Amount) / float32(amount.Amount)
							if share < 0 {
								share = 0
							}
							if share > 1 {
								share = 1
							}
							ui.Box().Style(style.Width(style.Fill), style.Height(4)).Draw(func(p *ui.Painter, r ui.Rect) {
								p.FillPath(SuperellipsePath(r, 2), style.Palette.Accent.Alpha(.08))
								r.W *= share
								if r.W > 0 {
									p.FillPath(SuperellipsePath(r, 2), style.Palette.Accent.Alpha(.55))
								}
							})
						}
					}
				})
			}
			ui.Text("查询于 "+time.Unix(snap.Queried, 0).Local().Format("01-02 15:04")+" · 官方月度统计，更新可能延迟").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		}
		if v.message != "" {
			ui.Text(v.message).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		}
		if v.verification != nil {
			featureButton("完成官方验证").Disabled(func() bool {
				_ = v.revision.Get()
				_ = s.revisionSignal().Get()
				return v.action.busy || v.verificationBusy || s.authBlocked()
			}).OnClick(func() {
				a.startIncomeVerification(code)
			})
		}
	})
}
