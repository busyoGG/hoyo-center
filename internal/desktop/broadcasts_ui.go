package desktop

import (
	"context"
	"errors"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"github.com/busyoGG/hoyo-center/internal/broadcasts"
	"github.com/busyoGG/hoyo-center/internal/reminders"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"time"
)

type broadcastGame struct {
	paused    bool
	snapshot  broadcasts.Snapshot
	attempted int64
	message   string
	revision  *ui.Signal[int]
}
type broadcastUI struct {
	games      map[string]*broadcastGame
	busy       bool
	busySignal *ui.Signal[bool]
}

func (g *broadcastGame) changed() {
	if g.revision != nil {
		g.revision.Set(g.revision.Peek() + 1)
	}
}

func (v *broadcastUI) busyState() *ui.Signal[bool] {
	if v.busySignal == nil {
		v.busySignal = ui.NewSignal(v.busy)
	}
	return v.busySignal
}

func broadcastPath(code string) string { return apppaths.Path("state", "broadcasts", code+".json") }
func (a *App) broadcastState() *broadcastUI {
	if a.broadcasts == nil {
		a.broadcasts = &broadcastUI{games: map[string]*broadcastGame{}}
		for _, code := range broadcasts.Games {
			s, err := broadcasts.Load(broadcastPath(code), code)
			v := &broadcastGame{snapshot: s}
			if err != nil {
				v.message = "前瞻缓存读取失败，可刷新官方公告"
			}
			a.broadcasts.games[code] = v
		}
	}
	return a.broadcasts
}
func (a *App) refreshBroadcasts(codes []string, force bool) {
	if !a.running || a.exiting || a.maintenance || a.restartRequired {
		return
	}
	v := a.broadcastState()
	if v.busy {
		return
	}
	now := time.Now()
	var todo []string
	for _, code := range codes {
		g := v.games[code]
		if g == nil || (!force && g.paused) {
			continue
		}
		if !force {
			cfg := a.detailRefreshState().settings.Games[code]
			q := a.accountSync[code]
			if cfg.Enabled && q != nil && q.visited && g.snapshot.Updated > 0 {
				continue
			}
		}
		if !force && (g.snapshot.Fresh(now) || now.Unix()-g.attempted < int64(broadcasts.FreshFor.Seconds())) {
			continue
		}
		g.attempted = now.Unix()
		todo = append(todo, code)
	}
	if len(todo) == 0 {
		return
	}
	v.busy = true
	v.busyState().Set(true)
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		for _, code := range todo {
			ctx, cancel := context.WithTimeout(a.accountContext(), 55*time.Second)
			snap, err := (broadcasts.Client{}).Fetch(ctx, code, time.Now())
			cancel()
			a.Update(func() {
				if a.exiting || a.maintenance || a.restartRequired {
					return
				}
				g := v.games[code]
				defer g.changed()
				if err != nil {
					g.paused = true
					g.message = "官方前瞻公告暂时无法读取，保留上次结果；未自动重试"
					if a.reminders.show {
						a.reminders.revision.Set(a.reminders.revision.Peek() + 1)
					}
					return
				}
				if e := broadcasts.Save(broadcastPath(code), snap); e != nil {
					g.message = "前瞻缓存保存失败"
					if a.reminders.show {
						a.reminders.revision.Set(a.reminders.revision.Peek() + 1)
					}
					return
				}
				g.paused = false
				g.snapshot = snap
				g.message = ""
				if a.reminders.show {
					a.reminders.revision.Set(a.reminders.revision.Peek() + 1)
				}
			})
			if errors.Is(err, broadcasts.ErrRefused) {
				a.Update(func() {
					for _, c := range todo {
						v.games[c].paused = true
						v.games[c].attempted = time.Now().Unix()
						if v.games[c].message == "" {
							v.games[c].message = "官方公告访问受限，本轮已暂停读取；保留缓存"
						}
						v.games[c].changed()
					}
				})
				break
			}
		}
		a.Update(func() {
			v.busy = false
			v.busyState().Set(false)
			a.pollReminders(time.Now())
			if a.reminders.show {
				a.reminders.revision.Set(a.reminders.revision.Peek() + 1)
			}
		})
	}()
}
func (a *App) broadcastReminderItems(now time.Time) []reminders.Item {
	out := []reminders.Item{}
	for code, g := range a.broadcastState().games {
		for _, e := range g.snapshot.Events {
			if e.Code != code || !e.Visible(now) || e.Start <= now.Unix() {
				continue
			}
			out = append(out, reminders.Item{ID: fmt.Sprintf("broadcast/%s/%d", code, e.Start), Code: code, Kind: "broadcast", Title: e.Title, Detail: "官方前瞻直播开播时间 · 北京时间", End: e.Start, Updated: g.snapshot.Updated, Stale: !g.snapshot.Fresh(now)})
		}
	}
	return out
}
func broadcastCountdown(e broadcasts.Event, now time.Time) string {
	if e.Start == 0 {
		return "开播时间待确认"
	}
	d := e.Start - now.Unix()
	if d <= 0 {
		return "已到官方开播时间"
	}
	if d >= 86400 {
		return fmt.Sprintf("%d 天 %d 小时后开播", d/86400, d%86400/3600)
	}
	if d >= 3600 {
		return fmt.Sprintf("%d 小时 %d 分钟后开播", d/3600, d%3600/60)
	}
	return fmt.Sprintf("%d 分钟后开播", (d+59)/60)
}
func (a *App) renderBroadcast(code string) {
	v := a.broadcastState()
	g := v.games[code]
	if g == nil {
		return
	}
	if g.revision == nil {
		g.revision = ui.NewSignal(0)
	}
	revision, busy := g.revision, v.busyState()
	c := ui.Current()
	tick := ui.NewSignal(0)
	var cancel func()
	var schedule func()
	schedule = func() {
		cancel = c.After(time.Minute, func() {
			tick.Set(tick.Peek() + 1)
			schedule()
		})
	}
	schedule()
	ui.OnCleanup(func() { cancel() })
	ui.Dynamic(func() {
		_ = revision.Get()
		a.renderBroadcastContent(code, g, busy, tick)
	})
}

func (a *App) renderBroadcastContent(code string, g *broadcastGame, busy *ui.Signal[bool], tick *ui.Signal[int]) {
	c := ui.Current()
	now := time.Now()
	var items []broadcasts.Event
	for _, e := range g.snapshot.Events {
		if e.Code == code && e.Visible(now) {
			items = append(items, e)
		}
	}
	if len(items) == 0 {
		if g.message != "" {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
				featureIcon("broadcast", 18, style.Palette.TextMuted)
				ui.Text("前瞻直播 · "+g.message).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				featureButton("刷新前瞻公告").Disabled(busy).OnClick(func() {
					a.refreshBroadcasts([]string{code}, true)
				})
			})
		}
		return
	}
	tone := style.Hex("#16a393")
	for _, e := range items {
		ui.Column().Key("broadcast/"+e.ID).Style(style.Width(style.Fill), style.Padding(20), style.Gap(12), style.Radius(22), style.Background(tone.Alpha(.10)), style.BorderWidth(1), style.BorderColor(tone.Alpha(.32))).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10), style.Align(style.Center)).Children(func() {
				featureIcon("broadcast", 25, tone)
				ui.Text("前瞻直播").Style(style.FontSize(18), style.FontWeight(style.Bold))
				ui.Spacer()
				ui.Text(func() string { _ = tick.Get(); return broadcastCountdown(e, time.Now()) }).Style(style.FontSize(14), style.FontWeight(style.Bold), style.TextColor(tone))
			})
			ui.Text(e.Title).Style(style.FontSize(18), style.FontWeight(style.Bold))
			date := "官方已发布预告 · 未能确认开播时间，不发送定时提醒"
			if e.Start > 0 {
				date = time.Unix(e.Start, 0).In(time.FixedZone("UTC+8", 8*3600)).Format("2006-01-02 15:04") + " · 北京时间"
			}
			ui.Text(date).Style(style.FontSize(13))
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10)).Children(func() {
				if e.WatchURL != "" {
					featureButton("前往官方直播间 ↗").OnClick(func() { c.OpenURL(e.WatchURL) })
				}
				featureButton("官方前瞻公告 ↗").OnClick(func() {
					c.OpenURL(e.URL)
				})
				featureButton("提醒设置 ›").OnClick(func() {
					a.openReminderCenter()
					a.reminderState().filter = "前瞻直播"
				})
				ui.Spacer()
				featureButton("刷新前瞻公告").Disabled(busy).OnClick(func() {
					a.refreshBroadcasts([]string{code}, true)
				})
			})
			status := "官方公开公告 · 无需登录"
			if !g.snapshot.Fresh(now) {
				status += " · 缓存已过期，请刷新"
			}
			if g.message != "" {
				status += " · " + g.message
			}
			ui.Text(status).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		})
	}
}
