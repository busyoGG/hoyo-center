package desktop

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/ui"
)

type chronicleClient interface {
	FetchChronicle(context.Context, *account.Credential, *account.Session, account.Role, string, bool) (*account.Chronicle, error)
}
type chronicleUI struct {
	verification        *account.VerificationRequired
	verificationKey     string
	verificationBusy    bool
	identity, tab, mode string
	previous            bool
	action              accountAction
	cache               map[string]*account.Chronicle
	messages            map[string]string
	selectedSeason      string
	filter              string
}

func (a *App) resetChronicle(code string) {
	v := &a.accountState().game(code).chronicle
	v.action.stop()
	*v = chronicleUI{action: v.action}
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
func (v *chronicleUI) section() string {
	if v.tab == "battle" {
		return v.mode
	}
	return "calendar"
}
func (v *chronicleUI) key() string {
	return fmt.Sprintf("%s/%t", v.section(), v.previous && v.tab == "battle")
}
func (a *App) selectChronicleRole(code string) {
	s := a.accountState()
	g := s.game(code)
	v := &g.chronicle
	r, ok := g.role()
	aid := chronicleAccountID(s, code)
	identity := ""
	if ok && aid != "" {
		identity = aid + "/" + r.GameBiz + "/" + r.Region + "/" + r.GameUID
	}
	if v.identity != identity {
		tab := v.tab
		mode := v.mode
		a.resetChronicle(code)
		v = &g.chronicle
		v.identity = identity
		v.tab = tab
		v.mode = mode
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
	if v.cache == nil {
		v.cache = map[string]*account.Chronicle{}
		v.messages = map[string]string{}
	}
	if identity == "" {
		return
	}
	key := v.key()
	if _, loaded := v.cache[key]; loaded {
		return
	}
	v.cache[key] = nil
	snap, e := a.chronicleStore().Load(aid, r, v.section(), v.previous && v.tab == "battle")
	if e == nil {
		a.rememberGameArtwork(code, snap)
		v.cache[key] = snap
		// Refresh old artwork-free snapshots once, retaining cached content.
		if snap.Section == "calendar" && snap.CalendarArtVersion < 2 && a.accountSync[code] == nil {
			a.refreshChronicle(code)
		}
	} else if !errors.Is(e, account.ErrNotFound) {
		v.messages[key] = "本机快照无法读取；可手动刷新，未覆盖旧文件。"
	}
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
	a.refreshChronicleSection(code, v.section(), v.previous && v.tab == "battle", parent)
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
	v.selectedSeason = ""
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
func (a *App) renderChronicle(c *ui.Context, code string) {
	s := a.accountState()
	g := s.game(code)
	a.selectChronicleRole(code)
	v := &g.chronicle
	title := "卡池 · 活动 · 战绩"
	if !account.Game(code).Calendar {
		title = "战绩 · 配队"
	}
	featureHeading(c, title, "")
	ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
		for _, tab := range []struct{ key, label string }{{"banner", "卡池"}, {"event", "活动"}, {"battle", "周期战斗"}} {
			if tab.key != "battle" && !account.Game(code).Calendar {
				continue
			}
			button := featureButton(c, tab.label).Padding(9, 18).Radius(12)
			if v.tab == tab.key {
				button.Background(c.Theme().Accent.Alpha(.14)).TextColor(c.Theme().Accent)
			}
			if button.Clicked() {
				v.tab = tab.key
				v.selectedSeason = ""
				a.selectChronicleRole(code)
			}
		}
	})
	_, hasRole := g.role()
	ui.Row(c).FillWidth().Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
		opts := []string{}
		for _, r := range g.roles {
			opts = append(opts, accountRoleLabel(r))
		}
		if len(opts) > 0 {
			ui.Select(c, &g.selected, opts).Grow(1).MinWidth(240).Disabled(g.action.busy || s.authBlocked()).OnChange(func() {
				g.snapshot = nil
				g.uigf = nil
				g.pullsView = false
				a.loadAccountSnapshot(code)
				a.selectChronicleRole(code)
			})
		} else {
			ui.Text(c, "尚未读取角色").FontSize(13).TextColor(c.Theme().TextMuted)
		}
		if featureButton(c, "读取角色").Disabled(g.action.busy || s.authBlocked() || chronicleAccountID(s, code) == "").Clicked() {
			a.loadAccountRoles(code)
		}
		if featureButton(c, "刷新官方数据").Disabled(v.action.busy || !hasRole || v.identity == "" || s.authBlocked()).Clicked() {
			a.refreshChronicle(code)
		}
	})
	if g.message != "" {
		ui.Text(c, g.message).FontSize(12).TextColor(c.Theme().TextMuted)
	}
	if v.tab == "battle" {
		modes := account.BattleModes(account.Game(code).Biz)
		names := []string{}
		selected := ""
		pair := false
		for _, m := range modes {
			names = append(names, m.Name)
			if m.Key == v.mode {
				selected = m.Name
				pair = m.HistoryPair
			}
		}
		ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
			ui.Select(c, &selected, names).Grow(1).MinWidth(230).OnChange(func() {
				value := selected
				for _, m := range modes {
					if m.Name == value {
						v.mode = m.Key
						v.previous = false
						v.selectedSeason = ""
						break
					}
				}
				a.selectChronicleRole(code)
			})
			if pair {
				period := "本期"
				if v.previous {
					period = "上期"
				}
				ui.Select(c, &period, []string{"本期", "上期"}).Width(120).OnChange(func() {
					value := period
					v.previous = value == "上期"
					v.selectedSeason = ""
					a.selectChronicleRole(code)
				})
			}
		})
	}
	if v.identity == "" {
		ui.Text(c, "请先登录并读取对应游戏角色；除绝区零网页登录外，需已有 App 授权。此页仅查询，不会签到或领奖。").FontSize(13).Wrap()
		return
	}
	key := v.key()
	snap := v.cache[key]
	if v.verification != nil && v.verificationKey == key {
		a.renderVerificationButton(c, code, false)
	}
	if msg := v.messages[key]; msg != "" {
		ui.Text(c, msg).FontSize(12).Wrap().TextColor(c.Theme().TextMuted)
	}
	if snap == nil {
		ui.Text(c, "尚无本地数据 · 点击“刷新官方数据”读取").FontSize(14).MarginTop(14)
		ui.Text(c, "战绩以官方当前保留的周期为准，不保证完整游玩历史。").FontSize(12).TextColor(c.Theme().TextMuted)
		return
	}
	ui.Text(c, "来源：米游社官方 · 快照 "+time.Unix(snap.Updated, 0).In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04")+" · 国服时间 UTC+8").FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
	if snap.Notice != "" {
		ui.Text(c, snap.Notice).FontSize(12).Wrap().TextColor(c.Theme().TextMuted)
	}
	if v.tab == "battle" {
		a.renderBattleSeasons(c, v, snap)
	} else {
		a.renderCalendarItems(c, v, snap)
	}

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
func (a *App) renderCalendarItems(c *ui.Context, v *chronicleUI, snap *account.Chronicle) {
	ui.Row(c).FillWidth().Wrap().Gap(7).Children(func() {
		filters := []string{"全部", "进行中", "即将开始", "已结束"}
		if v.tab == "banner" {
			filters = []string{"全部", "进行中", "已结束"}
			if v.filter == "即将开始" {
				v.filter = "全部"
			}
		}
		for _, label := range filters {
			b := featureButton(c, label).FontSize(12).Padding(5, 12).Radius(10)
			if v.filter == label || v.filter == "" && label == "全部" {
				b.TextColor(c.Theme().Accent)
			}
			if b.Clicked() {
				v.filter = label
			}
		}
	})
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
		if v.filter != "" && v.filter != "全部" && eventWindow(item, now) != v.filter {
			continue
		}
		items = append(items, item)
	}
	c.After(time.Minute)
	legend := "按结束时间从近到远 · 红色 ≤24小时 · 橙色 ≤3天 · 青色 >3天"
	if v.tab != "banner" {
		legend += " · 紫色未开始"
	} else {
		legend += " · 未开启卡池不显示"
	}
	ui.Text(c, legend).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
	items = calendarByEnd(items)
	if len(items) == 0 {
		ui.Text(c, "官方当前未返回符合筛选条件的内容。").FontSize(13).TextColor(c.Theme().TextMuted)
		return
	}
	for _, item := range items {
		a.calendarCard(c, item, time.Unix(now, 0))
	}
}

func (a *App) renderBattleSeasons(c *ui.Context, v *chronicleUI, snap *account.Chronicle) {
	ui.Text(c, "官方保留周期 · 配队为实际出战记录，非推荐阵容；缺少名称时显示官方角色 ID。").FontSize(12).Wrap().TextColor(c.Theme().TextMuted)
	if len(snap.Seasons) == 0 {
		ui.Text(c, "官方未返回该玩法的周期记录。").FontSize(14)
		return
	}
	labels := []string{}
	for i, s := range snap.Seasons {
		label := s.Title
		if label == "" {
			label = "周期 " + s.ID
		}
		if label == "周期 " {
			label = fmt.Sprintf("周期记录 %d", i+1)
		}
		labels = append(labels, fmt.Sprintf("%d · %s", i+1, label))
	}
	index := 0
	for i, label := range labels {
		if label == v.selectedSeason {
			index = i
		}
	}
	if len(labels) > 1 {
		if v.selectedSeason == "" {
			v.selectedSeason = labels[0]
		}
		ui.Select(c, &v.selectedSeason, labels).FillWidth()
		for i, label := range labels {
			if label == v.selectedSeason {
				index = i
			}
		}
	}
	season := snap.Seasons[index]
	ui.Column(c).FillWidth().Gap(6).Padding(16, 18).Radius(16).Background(c.Theme().Accent.Alpha(.075)).Children(func() {
		title := season.Title
		if title == "" {
			title = "周期 " + season.ID
		}
		ui.Text(c, title).FontSize(18).Bold()
		if season.Period != "" {
			ui.Text(c, season.Period).FontSize(12).TextColor(c.Theme().TextMuted)
		}
		if season.Summary != "" {
			ui.Text(c, season.Summary).FontSize(14)
		}
	})
	if len(season.Stages) == 0 {
		ui.Text(c, "官方未返回该周期的关卡／配队记录（未挑战、未解锁或暂无详情）。").FontSize(13).Wrap().TextColor(c.Theme().TextMuted)
		return
	}
	for _, stage := range season.Stages {
		ui.Column(c).FillWidth().Gap(12).Padding(16, 18).Radius(16).Background(c.Theme().Surface).Children(func() {
			ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
				ui.Text(c, stage.Title).FontSize(15).Bold().Grow(1).Wrap()
				if stage.Result != "" {
					ui.Text(c, stage.Result).FontSize(13).TextColor(c.Theme().Accent)
				}
			})
			if stage.Time != "" {
				ui.Text(c, stage.Time).FontSize(11).TextColor(c.Theme().TextMuted)
			}
			for _, team := range stage.Teams {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					ui.Text(c, team.Label+"  "+team.Detail).FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
					ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
						if len(team.Members) == 0 {
							ui.Text(c, "官方未返回出战角色").FontSize(12).TextColor(c.Theme().TextMuted)
						}
						for _, member := range team.Members {
							ui.Row(c).Gap(8).Padding(8, 10).Radius(12).Background(c.Theme().Accent.Alpha(.055)).AlignItems(ui.Center).Children(func() {
								if image := a.gachaIcon(member.Icon); image != nil {
									ui.Image(c, image).Size(42, 42).Fit(ui.Cover).Radius(10)
								}
								ui.Column(c).Gap(4).Children(func() {
									ui.Text(c, member.Name).FontSize(13).Bold()
									detail := []string{}
									if member.Level > 0 {
										detail = append(detail, fmt.Sprintf("Lv.%d", member.Level))
									}
									if member.Rank != "" {
										kind := map[string]string{"hk4e_cn": "命之座", "hkrpg_cn": "星魂", "nap_cn": "影画", "bh3_cn": "星级"}[snap.Role.GameBiz]
										detail = append(detail, kind+" "+member.Rank)
									}
									if len(detail) > 0 {
										ui.Text(c, strings.Join(detail, " · ")).FontSize(10).TextColor(c.Theme().TextMuted)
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
