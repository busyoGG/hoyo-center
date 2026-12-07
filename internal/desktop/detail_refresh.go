package desktop

import (
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"github.com/busyoGG/hoyo-center/internal/detailrefresh"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"strconv"
	"strings"
	"time"
)

type detailRefreshUI struct {
	settings      detailrefresh.Settings
	path, message string
	started       bool
	editing       string
	enabled       bool
	minutes       string
	next          map[string]time.Time
}

func (a *App) detailRefreshState() *detailRefreshUI {
	if a.detailRefresh == nil {
		s, e := detailrefresh.Load(apppaths.Path("config", "detail-refresh.json"))
		a.detailRefresh = &detailRefreshUI{settings: s, path: apppaths.Path("config", "detail-refresh.json"), next: map[string]time.Time{}}
		if e != nil {
			a.detailRefresh.message = "定时刷新设置读取失败，未开启自动请求"
		}
	}
	return a.detailRefresh
}
func (a *App) initDetailRefresh() {
	v := a.detailRefreshState()
	if v.started {
		return
	}
	v.started = true
	go func() {
		tick := time.NewTicker(30 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-a.accountContext().Done():
				return
			case now := <-tick.C:
				mygo.RunOnMain(func() {
					if !a.exiting {
						a.pollDetailRefresh(now)
					}
				})
			}
		}
	}()
}
func (a *App) accountRefreshBusy() bool {
	s := a.accountState()
	if s.loading || s.authBlocked() || a.verificationActive {
		return true
	}
	for _, g := range s.games {
		if g.action.busy || g.profile.action.busy || g.notes.action.busy || g.chronicle.action.busy || g.resources.action.busy || g.profile.verificationBusy || g.notes.verificationBusy || g.chronicle.verificationBusy || g.income.action.busy || g.income.verificationBusy || g.cultivation.action.busy {
			return true
		}
	}
	return false
}
func (a *App) pollDetailRefresh(now time.Time) {
	if !a.running || a.exiting || a.maintenance || a.restartRequired {
		return
	}
	if codes := a.nextBroadcastDetailRefresh(now); len(codes) > 0 {
		a.refreshBroadcasts(codes, true)
	}
	if code := a.nextDetailRefresh(now); code != "" {
		a.continueAccountSync(code)
	}
}

// Public previews use the same interval, independent of login or account gates.
func (a *App) nextBroadcastDetailRefresh(now time.Time) []string {
	v := a.detailRefreshState()
	b := a.broadcastState()
	if b.busy {
		return nil
	}
	var out []string
	for _, code := range []string{"hk4e", "hkrpg", "nap", "bh3", "hyg"} {
		cfg := v.settings.Games[code]
		q := a.accountSync[code]
		g := b.games[code]
		if !cfg.Enabled || q == nil || !q.visited || g == nil || g.paused {
			continue
		}
		key := code + "/broadcast"
		if v.next[key].IsZero() {
			v.next[key] = now.Add(time.Duration(cfg.Minutes) * time.Minute)
			continue
		}
		if now.Before(v.next[key]) {
			continue
		}
		out = append(out, code)
		v.next[key] = now.Add(time.Duration(cfg.Minutes) * time.Minute)
	}
	return out
}

// Prepare a due round without dispatching network work (also used by deterministic checks).
func (a *App) nextDetailRefresh(now time.Time) string {
	v := a.detailRefreshState()
	s := a.accountState()
	if !s.initialized {
		return ""
	}
	busy := a.accountRefreshBusy()
	for _, code := range []string{"hk4e", "hkrpg", "nap", "bh3", "hyg"} {
		cfg := v.settings.Games[code]
		q := a.accountSync[code]
		if !cfg.Enabled || q == nil || !q.visited {
			continue
		}
		id := accountSyncIdentity(s, s.game(code), code)
		if id == "" {
			continue
		}
		key := code + "/" + id
		if v.next[key].IsZero() {
			v.next[key] = now.Add(time.Duration(cfg.Minutes) * time.Minute)
			continue
		}
		if busy || q.inFlight != "" || q.paused[id] || q.periodicPaused[id] || q.periodic || now.Before(v.next[key]) {
			continue
		}
		if gate, _ := a.accountSyncGate(code); gate != nil {
			continue
		}
		for k := range q.attempted {
			if strings.HasPrefix(k, id+"/") {
				delete(q.attempted, k)
			}
		}
		q.periodic = true
		q.periodicIdentity = id
		q.verified = nil
		q.verifiedIdentity = ""
		v.next[key] = now.Add(time.Duration(cfg.Minutes) * time.Minute)
		return code
	}
	return ""
}
func (a *App) detailRefreshResult(code, section string, err error) {
	q := a.accountSync[code]
	if q == nil || !q.periodic || err == nil {
		return
	}
	s := a.accountState()
	id := accountSyncIdentity(s, s.game(code), code)
	if id == "" || q.inFlight != id+"/"+section {
		return
	}
	if q.periodicPaused == nil {
		q.periodicPaused = map[string]bool{}
	}
	q.periodicPaused[id] = true
	q.periodicIdentity = ""
	q.periodic = false
	q.verified = nil
	q.verifiedIdentity = ""
	q.inFlight = ""
	q.current = "定时刷新已暂停 · 查询失败或需要官方验证，请手动处理后恢复；缓存保留"
}
func (a *App) saveDetailRefresh(code string) bool {
	v := a.detailRefreshState()
	n, e := strconv.Atoi(strings.TrimSpace(v.minutes))
	cfg := detailrefresh.Game{Enabled: v.enabled, Minutes: n}
	if e != nil || detailrefresh.Validate(cfg) != nil {
		v.message = "刷新间隔请输入 5～1440 的整数分钟"
		return false
	}
	s := detailrefresh.Defaults()
	for c, g := range v.settings.Games {
		s.Games[c] = g
	}
	s.Games[code] = cfg
	if e = detailrefresh.Save(v.path, s); e != nil {
		v.message = "设置保存失败，原配置未改变"
		return false
	}
	v.settings = s
	v.message = "设置已保存"
	for k := range v.next {
		if strings.HasPrefix(k, code+"/") {
			delete(v.next, k)
		}
	}
	if q := a.accountSync[code]; q != nil {
		if !cfg.Enabled && q.periodic {
			q.periodic = false
			id := accountSyncIdentity(a.accountState(), a.accountState().game(code), code)
			if q.periodicPaused == nil {
				q.periodicPaused = map[string]bool{}
			}
			q.periodicPaused[id] = true
		}
	}
	return true
}
func (a *App) resumeDetailRefresh(code string) {
	q := a.accountSync[code]
	if q == nil {
		return
	}
	v := a.detailRefreshState()
	if a.accountRefreshBusy() {
		v.message = "正在查询或验证，请等待完成后再恢复"
		return
	}
	id := accountSyncIdentity(a.accountState(), a.accountState().game(code), code)
	if gate, _ := a.accountSyncGate(code); gate != nil {
		v.message = "请先在对应卡片手动完成官方验证，再恢复定时刷新"
		return
	}
	delete(q.periodicPaused, id)
	delete(q.paused, id)
	q.inFlight = ""
	q.periodic = false
	q.periodicIdentity = ""
	// Leave the remainder of a stopped round consumed until the next scheduled round.
	for a.nextAccountSync(code) != nil {
	}
	v.next[code+"/"+id] = time.Now().Add(time.Duration(v.settings.Games[code].Minutes) * time.Minute)
	q.current = "定时刷新已恢复 · 等待下一次间隔"
	v.message = "定时刷新已恢复"
}
func (a *App) renderDetailRefreshSettings(c *ui.Context, code string) {
	v := a.detailRefreshState()
	cfg := v.settings.Games[code]
	ui.Row(c).FillWidth().Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
		featureIcon(c, "clock", 17, c.Theme().TextMuted)
		label := "定时刷新未开启"
		if cfg.Enabled {
			label = fmt.Sprintf("每 %d 分钟刷新详情数据", cfg.Minutes)
		}
		ui.Text(c, label).FontSize(11).TextColor(c.Theme().TextMuted)
		if q := a.accountSync[code]; q != nil {
			id := accountSyncIdentity(a.accountState(), a.accountState().game(code), code)
			if q.periodicPaused[id] && cfg.Enabled {
				ui.Text(c, "已暂停").FontSize(11).TextColor(c.Theme().TextMuted)
				if featureButton(c, "恢复定时刷新").FontSize(11).Clicked() {
					a.resumeDetailRefresh(code)
				}
			}
		}
		ui.Spacer(c)
		if featureButton(c, "定时刷新设置").FontSize(11).Clicked() {
			v.editing = code
			v.enabled = cfg.Enabled
			v.minutes = strconv.Itoa(cfg.Minutes)
			v.message = ""
		}
	})
	if v.editing != code {
		if v.message != "" && strings.HasPrefix(v.message, "请先") {
			ui.Text(c, v.message).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
		}
		return
	}
	open := true
	ui.Modal(c, &open, func() {
		ui.Column(c).MaxWidth(520).Padding(22).Gap(16).Children(func() {
			featureHeading(c, "详情页定时刷新", "当前游戏独立设置 · 重启后保留")
			ui.Checkbox(c, &v.enabled, "启用定时刷新")
			ui.Row(c).Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "刷新间隔")
				ui.TextInput(c, &v.minutes).Width(120).Label("刷新间隔分钟")
				ui.Text(c, "分钟（5～1440）")
			})
			ui.Text(c, "仅刷新本次已进入的游戏，使用当前账号角色；各项排队读取，不重叠。关闭窗口驻留时继续，退出后停止。验证或失败时暂停，不自动弹验证窗口。").FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
			ui.Text(c, "范围：概览、角色列表、便笺、卡池活动、周期战绩、抽卡记录与已支持余额。前瞻公告也按本间隔刷新，无需登录；单角色详情、收入和养成计算不定时请求。").FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
			if v.message != "" {
				ui.Text(c, v.message).FontSize(12).Wrap()
			}
			ui.Row(c).Gap(10).Children(func() {
				if featureButton(c, "保存刷新设置").Clicked() {
					if a.saveDetailRefresh(code) {
						v.editing = ""
					}
				}
				if featureButton(c, "取消").Clicked() {
					v.editing = ""
				}
			})
		})
	})
	if !open {
		v.editing = ""
	}
}
