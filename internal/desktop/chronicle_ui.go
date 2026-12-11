package desktop

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type chronicleClient interface {
	FetchChronicle(context.Context, *account.Credential, *account.Session, account.Role, string, bool) (*account.Chronicle, error)
}
type chronicleUI struct {
	gameCode            string
	verification        *account.VerificationRequired
	verificationKey     string
	verificationBusy    bool
	identity, tab, mode string
	previous            bool
	action              accountAction
	cache               map[string]*account.Chronicle
	messages            map[string]string
	filter              string
	revision            *ui.Signal[int]
	tabSelection        *ui.Signal[string]
	modeSelection       *ui.Signal[string]
	periodSelection     *ui.Signal[string]
	filterSelection     *ui.Signal[string]
	battlePeriods       map[string]*ui.Signal[string]
}

func (a *App) resetChronicle(code string) {
	v := &a.accountState().game(code).chronicle
	v.action.stop()
	*v = chronicleUI{action: v.action, revision: v.revision, tabSelection: v.tabSelection, modeSelection: v.modeSelection, periodSelection: v.periodSelection, filterSelection: v.filterSelection, battlePeriods: v.battlePeriods}
}
func (a *App) chronicleStore() account.ChronicleStore {
	if s := a.accountState().store; s != nil {
		return s.Chronicles()
	}
	return account.ChronicleStore{Root: accountStateDir()}
}
func chronicleAccountID(s *accountUIState, code string) string {
	if code == "nap" && s.web != nil {
		return s.web.AccountID()
	}
	if s.session != nil {
		return s.session.AccountID()
	}
	return ""
}
func (v *chronicleUI) changed() {
	if v.revision != nil {
		v.revision.Set(v.revision.Peek() + 1)
	}
}

func (v *chronicleUI) revisionSignal() *ui.Signal[int] {
	if v.revision == nil {
		v.revision = ui.NewSignal(0)
	}
	return v.revision
}
func (v *chronicleUI) section() string {
	if v.tab == "battle" {
		return v.mode
	}
	return "calendar"
}
func (v *chronicleUI) key() string {
	return fmt.Sprintf("%s/%t", v.section(), v.previous && v.tab == "battle")
}
func (v *chronicleUI) battlePeriod(mode string) bool {
	selection := v.battlePeriods[mode]
	return selection != nil && selection.Peek() == "上期"
}
func (a *App) selectChronicleRole(code string) {
	s := a.accountState()
	g := s.game(code)
	v := &g.chronicle
	v.gameCode = code
	r, ok := g.role()
	aid := chronicleAccountID(s, code)
	identity := ""
	if ok && aid != "" {
		identity = aid + "/" + r.GameBiz + "/" + r.Region + "/" + r.GameUID
	}
	identityChanged := v.identity != identity
	if identityChanged {
		tab := v.tab
		mode := v.mode
		previous := v.previous
		filter := v.filter
		a.resetChronicle(code)
		v = &g.chronicle
		v.identity = identity
		v.tab = tab
		v.mode = mode
		v.previous = previous
		v.filter = filter
		v.gameCode = code
		v.changed()
	}
	if v.tab == "" {
		if account.Game(code).Calendar {
			v.tab = "banner"
		} else {
			v.tab = "battle"
		}
	}
	if v.mode == "" {
		biz := account.Game(code).Biz
		m := account.BattleModes(biz)
		if len(m) > 0 {
			v.mode = m[0].Key
		}
	}
	if v.tabSelection != nil && v.tabSelection.Peek() != v.tab {
		v.tabSelection.Set(v.tab)
	}
	modeLabel := ""
	for _, mode := range account.BattleModes(account.Game(code).Biz) {
		if mode.Key == v.mode {
			modeLabel = mode.Name
			break
		}
	}
	if v.modeSelection != nil && v.modeSelection.Peek() != modeLabel {
		v.modeSelection.Set(modeLabel)
	}
	period := "本期"
	if v.previous {
		period = "上期"
	}
	if v.periodSelection != nil && v.periodSelection.Peek() != period {
		v.periodSelection.Set(period)
	}
	if v.filterSelection != nil && v.filterSelection.Peek() != v.filter {
		v.filterSelection.Set(v.filter)
	}
	if v.cache == nil {
		v.cache = map[string]*account.Chronicle{}
		v.messages = map[string]string{}
	}
	if identity == "" {
		return
	}
	store := a.chronicleStore()
	if v.tab == "battle" {
		for _, mode := range account.BattleModes(account.Game(code).Biz) {
			previous := v.battlePeriod(mode.Key)
			key := fmt.Sprintf("%s/%t", mode.Key, previous)
			if _, loaded := v.cache[key]; loaded {
				continue
			}
			v.cache[key] = nil
			snap, e := store.Load(aid, r, mode.Key, previous)
			if e == nil {
				a.rememberGameArtwork(code, snap)
				v.cache[key] = snap
			} else if !errors.Is(e, account.ErrNotFound) {
				v.messages[key] = "本机快照无法读取；可手动刷新，未覆盖旧文件。"
			}
		}
		v.changed()
		return
	}
	key := v.key()
	if _, loaded := v.cache[key]; loaded {
		return
	}
	v.cache[key] = nil
	snap, e := store.Load(aid, r, v.section(), false)
	if e == nil {
		a.rememberGameArtwork(code, snap)
		v.cache[key] = snap
		if snap.Section == "calendar" && snap.CalendarArtVersion < 2 && a.accountSync[code] == nil {
			a.refreshChronicle(code)
		}
	} else if !errors.Is(e, account.ErrNotFound) {
		v.messages[key] = "本机快照无法读取；可手动刷新，未覆盖旧文件。"
	}
	v.changed()
}
func (a *App) openChronicle(code string) {
	a.openAccount(code)
	s := a.accountState()
	s.manageAuth = false
	s.chronicle = true
	a.selectChronicleRole(code)
}
func (a *App) refreshChronicle(code string) { a.refreshChronicleWithContext(code, a.accountContext()) }
func (a *App) refreshChronicleWithContext(code string, parent context.Context) {
	a.selectChronicleRole(code)
	v := &a.accountState().game(code).chronicle
	previous := false
	if v.tab == "battle" {
		previous = v.battlePeriod(v.mode)
	}
	a.refreshChronicleSection(code, v.section(), previous, parent)
}
func (a *App) refreshChronicleSection(code, section string, previous bool, parent context.Context) {
	a.selectChronicleRole(code)
	s := a.accountState()
	g := s.game(code)
	v := &g.chronicle
	r, ok := g.role()
	client, available := s.client.(chronicleClient)
	if !ok || !available || v.identity == "" || s.authBlocked() || v.action.busy {
		return
	}
	key, identity := fmt.Sprintf("%s/%t", section, previous), v.identity
	web, session, aid := s.web, s.session, chronicleAccountID(s, code)
	store := a.chronicleStore()
	ctx, gen := v.action.begin(parent)
	v.messages[key] = "正在读取米游社官方数据…"
	v.changed()
	go func() {
		snap, e := client.FetchChronicle(ctx, web, session, r, section, previous)
		saveError := error(nil)
		if e == nil && snap != nil {
			if snap.AccountID != aid || snap.Role.GameUID != r.GameUID || snap.Role.Region != r.Region || snap.Role.GameBiz != r.GameBiz || snap.Section != section || snap.Previous != previous {
				e = account.ErrRoleMismatch
			} else {
				saveError = store.Save(snap)
			}
		}
		a.Update(func() {
			a.acceptChronicle(code, r, aid, identity, key, gen, snap, e, saveError)
		})
	}()
}
func (a *App) acceptChronicle(code string, r account.Role, aid, identity, key string, gen uint64, snap *account.Chronicle, e, saveError error) {
	s := a.accountState()
	g := s.game(code)
	v := &g.chronicle

	if !v.action.accepts(gen) {
		return
	}
	v.action.stop()
	defer a.continueAccountSync(code)
	current, valid := g.role()
	if !valid || v.identity != identity || chronicleAccountID(s, code) != aid || current.GameUID != r.GameUID || current.Region != r.Region || current.GameBiz != r.GameBiz {
		return
	}
	defer v.changed()
	v.verificationBusy = false
	v.verification = nil
	v.verificationKey = key
	if e != nil {
		errors.As(e, &v.verification)
		section, _ := chronicleVerificationTarget(key)
		a.detailRefreshResult(code, section, e)
		v.messages[key] = chronicleError(e) + " 已有缓存保留，未自动重试。"
		return
	}
	if snap == nil {
		v.messages[key] = "官方未返回可用数据。"
		return
	}
	a.rememberGameArtwork(code, snap)
	v.cache[key] = snap
	v.messages[key] = ""
	if saveError != nil {
		v.messages[key] = "已更新，快照保存失败；本次数据仅在当前窗口可用。"
	}
}
func chronicleError(err error) string {
	var e *account.APIError
	if errors.As(err, &e) {
		switch e.Code {
		case 1034, 10035:
			return "官方要求安全验证，可点击「完成官方验证」手动验证后重试。"
		case 10041, 5003:
			return "官方要求安全验证，请先到米游社 App 完成验证，再手动刷新。"
		case 10102:
			return "战绩未公开或尚未解锁；请在米游社检查该角色的战绩设置。"
		case 50001:
			return "官方暂未生成该周期的战绩。"
		}
	}
	return accountError(err)
}
func (a *App) renderChronicle(code string) {
	s := a.accountState()
	g := s.game(code)
	v := &g.chronicle
	if v.revision == nil {
		v.revision = ui.NewSignal(0)
	}
	if g.revision == nil {
		g.revision = ui.NewSignal(0)
	}
	if v.tabSelection == nil {
		v.tabSelection = ui.NewSignal(v.tab)
	}
	if v.modeSelection == nil {
		v.modeSelection = ui.NewSignal(v.mode)
	}
	period := "本期"
	if v.previous {
		period = "上期"
	}
	if v.periodSelection == nil {
		v.periodSelection = ui.NewSignal(period)
	}
	if v.filterSelection == nil {
		v.filterSelection = ui.NewSignal(v.filter)
	}
	if v.battlePeriods == nil {
		v.battlePeriods = map[string]*ui.Signal[string]{}
	}
	for _, mode := range account.BattleModes(account.Game(code).Biz) {
		if v.battlePeriods[mode.Key] == nil {
			v.battlePeriods[mode.Key] = ui.NewSignal("本期")
		}
	}
	a.selectChronicleRole(code)
	featureHeading(chronicleTitle(code), "")
	a.renderChronicleControls(code)
	a.renderChronicleContent(code)
}

func chronicleTitle(code string) string {
	if account.Game(code).Calendar {
		return "卡池 · 活动 · 战绩"
	}
	return "战绩 · 配队"
}

func (a *App) renderChronicleControls(code string) {
	s := a.accountState()
	g := s.game(code)
	v := &g.chronicle
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8)).Children(func() {
		for _, tab := range []struct{ key, label string }{{"banner", "卡池"}, {"event", "活动"}, {"battle", "周期活动"}} {
			if tab.key != "battle" && !account.Game(code).Calendar {
				continue
			}
			button := featureButton(tab.label).Style(style.Padding(9, 18), style.Radius(12))
			button.Style(
				style.TextColor(func() style.Color {
					if v.tabSelection.Get() == tab.key {
						return style.Palette.Accent
					}
					return style.Palette.Text
				}),
				style.Background(func() style.Color {
					if v.tabSelection.Get() == tab.key {
						return style.Palette.Accent.Alpha(.14)
					}
					return style.Palette.Surface
				}),
			)
			button.OnClick(func() {
				v.tab = tab.key
				v.tabSelection.Set(tab.key)
				a.selectChronicleRole(code)
				v.changed()
			})
		}
	})
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10), style.Align(style.Center)).Children(func() {
		ui.Show(func() bool { return g.rolesAvailable().Get() }, func() {
			ui.Select(g.roleSelection(), func() []string {
				labels := make([]string, 0, len(g.roles))
				for _, role := range g.roles {
					labels = append(labels, accountRoleLabel(role))
				}
				return labels
			}).Style(style.Grow(1), style.MinWidth(240)).Disabled(func() bool {
				_ = g.revision.Get()
				_ = s.revisionSignal().Get()
				return g.action.busy || s.authBlocked()
			}).OnChange(func() {
				g.acceptRoleSelection()
				g.snapshot = nil
				g.setUIGF(nil)
				g.setPullsView(false)
				a.loadAccountSnapshot(code)
				a.selectChronicleRole(code)
				v.changed()
			})
		}, func() {
			ui.Text("尚未读取角色").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
		})
		featureButton("读取角色").Disabled(func() bool {
			_ = g.revision.Get()
			_ = s.revisionSignal().Get()
			return g.action.busy || s.authBlocked() || chronicleAccountID(s, code) == ""
		}).OnClick(func() { a.loadAccountRoles(code) })
		ui.Show(func() bool { return v.tabSelection.Get() != "battle" }, func() {
			featureButton("刷新官方数据").Disabled(func() bool {
				_ = v.revision.Get()
				_ = s.revisionSignal().Get()
				_, hasRole := g.role()
				return v.action.busy || !hasRole || v.identity == "" || s.authBlocked()
			}).OnClick(func() { a.refreshChronicle(code) })
		})
	})
	ui.Show(func() bool { _ = v.revision.Get(); return g.message != "" }, func() {
		ui.Text(func() string { _ = v.revision.Get(); return g.message }).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	})
	ui.Show(func() bool { return v.tabSelection.Get() == "battle" }, func() {
		a.renderBattleControls(code)
	})
}

func (a *App) renderBattleControls(code string) {
	v := &a.accountState().game(code).chronicle
	modes := account.BattleModes(account.Game(code).Biz)
	ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
		for _, mode := range modes {
			mode := mode
			ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
				ui.Text(mode.Name).Style(style.Grow(1), style.FontWeight(style.Bold))
				if mode.HistoryPair {
					selection := v.battlePeriods[mode.Key]
					ui.Select(selection, []string{"本期", "上期"}).Style(style.Width(120)).OnChange(func() {
						a.selectChronicleRole(code)
						v.changed()
					})
				} else {
					ui.Text("本期").Style(style.Width(120), style.TextColor(style.Palette.TextMuted))
				}
			})
		}
	})
}

func (a *App) renderChronicleContent(code string) {
	v := &a.accountState().game(code).chronicle
	ui.Show(func() bool { return v.tabSelection.Get() == "battle" }, func() {
		ui.Dynamic(func() {
			_ = v.revision.Get()
			_ = a.accountState().game(code).revision.Get()
			a.renderBattleContent(code)
		})
	}, func() {
		a.renderCalendarContent(code)
	})
}

func (a *App) renderBattleContent(code string) {
	s := a.accountState()
	g := s.game(code)
	v := &g.chronicle
	if v.identity == "" {
		ui.Text("请先登录并读取对应游戏角色；除绝区零网页登录外，需已有 App 授权。此页仅查询，不会签到或领奖。").Style(style.FontSize(13))
		return
	}
	for _, mode := range account.BattleModes(account.Game(code).Biz) {
		mode := mode
		previous := v.battlePeriods[mode.Key].Get() == "上期"
		key := fmt.Sprintf("%s/%t", mode.Key, previous)
		gachaPanel(func() {
			ui.Text(mode.Name).Style(style.FontSize(18), style.FontWeight(style.Bold))
			if v.verification != nil && v.verificationKey == key {
				a.renderVerificationButton(code, false)
			}
			if message := v.messages[key]; message != "" {
				ui.Text(message).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			}
			featureButton("刷新官方数据").Disabled(func() bool {
				_ = v.revision.Get()
				_ = s.revisionSignal().Get()
				_, hasRole := g.role()
				return v.action.busy || !hasRole || v.identity == "" || s.authBlocked()
			}).OnClick(func() {
				a.refreshChronicleSection(code, mode.Key, previous, a.accountContext())
			})
			snap := v.cache[key]
			if snap == nil {
				period := "本期"
				if previous {
					period = "上期"
				}
				ui.Text("尚无" + period + "数据 · 点击“刷新官方数据”读取").Style(style.FontSize(14))
				return
			}
			ui.Text("来源：米游社官方 · 快照 "+time.Unix(snap.Updated, 0).In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04")+" · 国服时间 UTC+8").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			if snap.Notice != "" {
				ui.Text(snap.Notice).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			}
			a.renderBattleSeasons(v, snap)
		})
	}
}

func (a *App) renderCalendarContent(code string) {
	s := a.accountState()
	g := s.game(code)
	v := &g.chronicle
	ui.Show(func() bool {
		_ = v.revision.Get()
		return v.identity != ""
	}, func() {
		ui.Dynamic(func() { _ = v.revision.Get(); a.renderCalendarStatus(v) })
		ui.Dynamic(func() {
			_ = v.tabSelection.Get()
			a.renderCalendarFilters(v)
		})
		a.renderCalendarItems(v)
	}, func() {
		ui.Text("请先登录并读取对应游戏角色；除绝区零网页登录外，需已有 App 授权。此页仅查询，不会签到或领奖。").Style(style.FontSize(13))
	})
}

func (a *App) renderCalendarStatus(v *chronicleUI) {
	key := v.key()
	if v.verification != nil && v.verificationKey == key {
		a.renderVerificationButton(v.gameCode, false)
	}
	if message := v.messages[key]; message != "" {
		ui.Text(message).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	}
	snap := v.cache[key]
	if snap == nil {
		ui.Text("尚无本地数据 · 点击“刷新官方数据”读取").Style(style.FontSize(14), style.Margin(14, 0, 0, 0))
		ui.Text("战绩以官方当前保留的周期为准，不保证完整游玩历史。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		return
	}
	ui.Text("来源：米游社官方 · 快照 "+time.Unix(snap.Updated, 0).In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04")+" · 国服时间 UTC+8").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
	if snap.Notice != "" {
		ui.Text(snap.Notice).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	}
}

func (a *App) renderCalendarFilters(v *chronicleUI) {
	filters := []string{"全部", "进行中", "即将开始", "已结束"}
	if v.tabSelection.Get() == "banner" {
		filters = []string{"全部", "进行中", "已结束"}
		if v.filterSelection.Peek() == "即将开始" {
			v.filterSelection.Set("全部")
			v.filter = "全部"
		}
	}
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(7)).Children(func() {
		for _, label := range filters {
			b := featureButton(label).Style(style.FontSize(12), style.Padding(5, 12), style.Radius(10))
			b.Style(style.TextColor(func() style.Color {
				if v.filterSelection.Get() == label || v.filterSelection.Get() == "" && label == "全部" {
					return style.Palette.Accent
				}
				return style.Palette.Text
			}))
			b.OnClick(func() { v.filter = label; v.filterSelection.Set(label) })
		}
	})
}

func (a *App) renderCalendarItems(v *chronicleUI) {
	c := ui.Current()
	filter := v.filterSelection
	tick := ui.NewSignal(0)
	var cancel func()
	var schedule func()
	schedule = func() { cancel = c.After(time.Minute, func() { tick.Set(tick.Peek() + 1); schedule() }) }
	schedule()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	ui.Dynamic(func() {
		_ = tick.Get()
		selected := filter.Get()
		_ = v.revision.Get()
		snap := v.cache[v.key()]
		if snap != nil {
			a.renderCalendarItemsBody(v, snap, selected)
		}
	})
}

func eventWindow(item account.CalendarItem, now int64) string {
	switch {
	case item.Start > now:
		return "即将开始"
	case item.End > 0 && now >= item.End:
		return "已结束"
	case item.Start > 0 && now >= item.Start:
		return "进行中"
	default:
		return "时间待公布"
	}
}
func eventDates(item account.CalendarItem) string {
	zone := time.FixedZone("CST", 8*3600)
	format := func(n int64) string {
		if n <= 0 {
			return "待公布"
		}
		return time.Unix(n, 0).In(zone).Format("01-02 15:04")
	}
	return format(item.Start) + " → " + format(item.End)
}

func (a *App) renderCalendarItemsBody(v *chronicleUI, snap *account.Chronicle, filter string) {

	now := time.Now().Unix()
	items := []account.CalendarItem{}
	for _, item := range snap.Items {
		if (v.tab == "banner") != (item.Kind == "banner") {
			continue
		}
		// Keep upcoming events, but never advertise a banner before its opening time.
		if item.Kind == "banner" && item.Start > now {
			continue
		}
		if filter != "" && filter != "全部" && eventWindow(item, now) != filter {
			continue
		}
		items = append(items, item)
	}
	legend := "按结束时间从近到远 · 红色 ≤24小时 · 橙色 ≤3天 · 青色 >3天"
	if v.tab != "banner" {
		legend += " · 紫色未开始"
	} else {
		legend += " · 未开启卡池不显示"
	}
	ui.Text(legend).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
	items = calendarByEnd(items)
	if len(items) == 0 {
		ui.Text("官方当前未返回符合筛选条件的内容。").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
		return
	}
	for _, item := range items {
		a.calendarCard(item, time.Unix(now, 0))
	}
}

func (a *App) renderBattleSeasons(v *chronicleUI, snap *account.Chronicle) {
	ui.Text("官方保留周期 · 配队为实际出战记录，非推荐阵容；缺少名称时显示官方角色 ID。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	if len(snap.Seasons) == 0 {
		ui.Text("官方未返回该玩法的周期记录。").Style(style.FontSize(14))
		return
	}
	for i := range snap.Seasons {
		a.renderBattleSeason(snap, i)
	}
}

func (a *App) renderBattleSeason(snap *account.Chronicle, index int) {
	season := snap.Seasons[index]
	ui.Column().Style(style.Width(style.Fill), style.Gap(6), style.Padding(16, 18), style.Radius(16), style.Background(func() style.Color { return style.Palette.Accent.Alpha(.075) })).Children(func() {
		title := season.Title
		if title == "" {
			title = "周期 " + season.ID
		}
		ui.Text(title).Style(style.FontSize(18), style.FontWeight(style.Bold))
		if season.Period != "" {
			ui.Text(season.Period).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		}
		if season.Summary != "" {
			ui.Text(season.Summary).Style(style.FontSize(14))
		}
	})
	if len(season.Stages) == 0 {
		ui.Text("官方未返回该周期的关卡／配队记录（未挑战、未解锁或暂无详情）。").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
		return
	}
	for _, stage := range season.Stages {
		ui.Column().Style(style.Width(style.Fill), style.Gap(12), style.Padding(16, 18), style.Radius(16), style.Background(style.Palette.Surface)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10)).Children(func() {
				ui.Text(stage.Title).Style(style.FontSize(15), style.FontWeight(style.Bold), style.Grow(1))
				if stage.Result != "" {
					ui.Text(stage.Result).Style(style.FontSize(13), style.TextColor(style.Palette.Accent))
				}
			})
			if stage.Time != "" {
				ui.Text(stage.Time).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			}
			for _, team := range stage.Teams {
				ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
					ui.Text(team.Label+"  "+team.Detail).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10)).Children(func() {
						if len(team.Members) == 0 {
							ui.Text("官方未返回出战角色").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						}
						for _, member := range team.Members {
							ui.Row().Style(style.Gap(8), style.Padding(8, 10), style.Radius(12), style.Background(func() style.Color { return style.Palette.Accent.Alpha(.055) }), style.Align(style.Center)).Children(func() {
								if image := a.gachaIcon(member.Icon); image != nil {
									ui.Image(image).Fit(ui.Cover).Style(style.Width(42), style.Height(42), style.Radius(10))
								}
								ui.Column().Style(style.Gap(4)).Children(func() {
									ui.Text(member.Name).Style(style.FontSize(13), style.FontWeight(style.Bold))
									detail := []string{}
									if member.Level > 0 {
										detail = append(detail, fmt.Sprintf("Lv.%d", member.Level))
									}
									if member.Rank != "" {
										kind := map[string]string{"hk4e_cn": "命之座", "hkrpg_cn": "星魂", "nap_cn": "影画", "bh3_cn": "星级"}[snap.Role.GameBiz]
										detail = append(detail, kind+" "+member.Rank)
									}
									if len(detail) > 0 {
										ui.Text(strings.Join(detail, " · ")).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
									}
								})
							})
						}
					})
				})
			}
		})
	}
}
