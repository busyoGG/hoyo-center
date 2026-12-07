package desktop

import (
	"context"
	"errors"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"github.com/busyoGG/hoyo-center/internal/broadcasts"
	"github.com/busyoGG/hoyo-center/internal/reminders"
	"github.com/egoist/mygo/ui"
	"time"
)

type broadcastGame struct {
	paused    bool
	snapshot  broadcasts.Snapshot
	attempted int64
	message   string
}
type broadcastUI struct {
	games map[string]*broadcastGame
	busy  bool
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
				if err != nil {
					g.paused = true
					g.message = "官方前瞻公告暂时无法读取，保留上次结果；未自动重试"
					return
				}
				if e := broadcasts.Save(broadcastPath(code), snap); e != nil {
					g.message = "前瞻缓存保存失败"
					return
				}
				g.paused = false
				g.snapshot = snap
				g.message = ""
			})
			if errors.Is(err, broadcasts.ErrRefused) {
				a.Update(func() {
					for _, c := range todo {
						v.games[c].paused = true
						v.games[c].attempted = time.Now().Unix()
						if v.games[c].message == "" {
							v.games[c].message = "官方公告访问受限，本轮已暂停读取；保留缓存"
						}
					}
				})
				break
			}
		}
		a.Update(func() { v.busy = false; a.pollReminders(time.Now()) })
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
func (a *App) renderBroadcast(c *ui.Context, code string) {
	g := a.broadcastState().games[code]
	if g == nil {
		return
	}
	now := time.Now()
	var items []broadcasts.Event
	for _, e := range g.snapshot.Events {
		if e.Code == code && e.Visible(now) {
			items = append(items, e)
		}
	}
	if len(items) == 0 {
		if g.message != "" {
			ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				featureIcon(c, "broadcast", 18, c.Theme().TextMuted)
				ui.Text(c, "前瞻直播 · "+g.message).FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
				if featureButton(c, "刷新前瞻公告").Disabled(a.broadcastState().busy).Clicked() {
					a.refreshBroadcasts([]string{code}, true)
				}
			})
		}
		return
	}
	tone := ui.Hex("#16a393")
	for _, e := range items {
		ui.Column(c.Key("broadcast/"+e.ID)).FillWidth().Padding(20).Gap(12).Radius(22).Background(tone.Alpha(.10)).Border(1, tone.Alpha(.32)).Children(func() {
			ui.Row(c).FillWidth().Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
				featureIcon(c, "broadcast", 25, tone)
				ui.Text(c, "前瞻直播").FontSize(18).Bold()
				ui.Spacer(c)
				ui.Text(c, broadcastCountdown(e, now)).FontSize(14).Bold().TextColor(tone)
			})
			ui.Text(c, e.Title).FontSize(18).Bold().Wrap()
			date := "官方已发布预告 · 未能确认开播时间，不发送定时提醒"
			if e.Start > 0 {
				date = time.Unix(e.Start, 0).In(time.FixedZone("UTC+8", 8*3600)).Format("2006-01-02 15:04") + " · 北京时间"
			}
			ui.Text(c, date).FontSize(13).Wrap()
			ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
				if e.WatchURL != "" && featureButton(c, "前往官方直播间 ↗").Clicked() {
					c.OpenURL(e.WatchURL)
				}
				if featureButton(c, "官方前瞻公告 ↗").Clicked() {
					c.OpenURL(e.URL)
				}
				if featureButton(c, "提醒设置 ›").Clicked() {
					a.openReminderCenter()
					a.reminderState().filter = "前瞻直播"
				}
				ui.Spacer(c)
				if featureButton(c, "刷新前瞻公告").Disabled(a.broadcastState().busy).Clicked() {
					a.refreshBroadcasts([]string{code}, true)
				}
			})
			status := "官方公开公告 · 无需登录"
			if !g.snapshot.Fresh(now) {
				status += " · 缓存已过期，请刷新"
			}
			if g.message != "" {
				status += " · " + g.message
			}
			ui.Text(c, status).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
		})
	}
}
