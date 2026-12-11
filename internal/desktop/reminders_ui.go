package desktop

import (
	"fmt"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"github.com/busyoGG/hoyo-center/internal/broadcasts"
	"github.com/busyoGG/hoyo-center/internal/reminders"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type reminderUI struct {
	loaded, started, show bool
	settings              reminders.Settings
	path, message, filter string
	scroll                *ui.ScrollState
	revision              *ui.Signal[int]
}

func (a *App) reminderState() *reminderUI {
	if a.reminders == nil {
		a.reminders = &reminderUI{path: apppaths.Path("config", "reminders.json"), filter: "全部"}
	}
	v := a.reminders
	if v.revision == nil {
		v.revision = ui.NewSignal(0)
	}
	if !v.loaded {
		var err error
		v.settings, err = reminders.Load(v.path)
		v.loaded = true
		if err != nil {
			v.settings.Desktop = false
			v.message = "提醒设置读取失败：" + err.Error()
		}
	}
	return v
}
func (a *App) saveReminders() {
	v := a.reminderState()
	if err := reminders.Save(v.path, v.settings); err != nil {
		v.message = "提醒设置保存失败：" + err.Error()
	} else {
		v.message = "提醒设置已保存"
	}
	v.revision.Set(v.revision.Peek() + 1)
}
func (a *App) initReminders() {
	v := a.reminderState()
	if v.started {
		return
	}
	v.started = true
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-a.accountContext().Done():
				return
			case <-ticker.C:
				mygo.RunOnMain(func() {
					if !a.exiting {
						a.refreshBroadcasts(broadcasts.Games, false)
						a.pollReminders(time.Now())
						if a.reminders.show {
							a.reminders.revision.Set(a.reminders.revision.Peek() + 1)
						}
						if a.Window != nil {
							a.Window.Invalidate()
						}
					}
				})
			}
		}
	}()
}

// Read existing snapshots only: polling never triggers account API retries.
func (a *App) reminderItems(now time.Time) []reminders.Item {
	s := a.accountState()
	out := a.broadcastReminderItems(now)
	if s.authBlocked() {
		reminders.Sort(out)
		return out
	}
	for _, game := range account.AccountGames {
		code := game.Code
		g := s.game(code)
		r, ok := g.role()
		aid := chronicleAccountID(s, code)
		if !ok || aid == "" {
			continue
		}
		calendar, _ := a.chronicleStore().Load(aid, r, "calendar", false)
		if cached := g.chronicle.cache["calendar/false"]; cached != nil && (calendar == nil || cached.Updated >= calendar.Updated) {
			calendar = cached
		}
		notes, _ := a.chronicleStore().Load(aid, r, "notes", false)
		if cached := g.notes.snapshot; cached != nil && (notes == nil || cached.Updated >= notes.Updated) {
			notes = cached
		}
		out = append(out, reminders.Build(code, aid, r, calendar, notes, now)...)
	}
	reminders.Sort(out)
	return out
}
func (a *App) pollReminders(now time.Time) {
	if a.maintenance || a.restartRequired {
		return
	}
	v := a.reminderState()
	if !a.running || !v.settings.Desktop || v.settings.InQuiet(now) {
		return
	}
	dirty := false
	for _, it := range a.reminderItems(now) {
		if !v.settings.Due(it, now) {
			continue
		}
		// Persist before sending to avoid duplicates across application restarts.
		v.settings.Sent[it.ID] = now.Unix()
		dirty = true
		item := it
		n := mygo.NewNotification(mygo.NotificationOptions{ID: "reminder/" + it.ID, Title: "Hoyo Center · " + reminderGameName(it.Code), Body: it.Title + " · " + reminderItemRemaining(it, now), Image: assetBytes("app/miyoushe.png")})
		if err := reminders.Save(v.path, v.settings); err != nil {
			delete(v.settings.Sent, it.ID)
			v.message = "提醒记录保存失败，未发送通知"
			continue
		}
		n.OnClick(func() { a.SelectGame(item.Code); a.openReminderCenter(); a.show(); n.Close() })
		go func() {
			if err := n.Show(); err != nil {
				a.Update(func() {
					delete(v.settings.Sent, item.ID)
					v.message = "桌面通知发送失败：" + err.Error()
					_ = reminders.Save(v.path, v.settings)
				})
			}
		}()
	}
	if dirty && v.show && a.Window != nil {
		a.Window.Invalidate()
	}
}
func reminderGameName(code string) string {
	return account.Game(code).Name
}
func reminderKindName(kind string) string {
	return map[string]string{"banner": "卡池", "event": "活动", "challenge": "周期挑战", "note": "便笺", "broadcast": "前瞻直播"}[kind]
}
func reminderItemRemaining(it reminders.Item, now time.Time) string {
	if it.Kind == "broadcast" {
		return broadcastCountdown(broadcasts.Event{Start: it.End}, now)
	}
	return reminderRemaining(it.End, now)
}
func reminderRemaining(end int64, now time.Time) string {
	d := end - now.Unix()
	if d <= 0 {
		return "已结束"
	}
	if d >= 86400 {
		return fmt.Sprintf("剩余 %d 天 %d 小时", d/86400, d%86400/3600)
	}
	if d >= 3600 {
		return fmt.Sprintf("剩余 %d 小时 %d 分钟", d/3600, d%3600/60)
	}
	return fmt.Sprintf("剩余 %d 分钟", (d+59)/60)
}
func (a *App) openReminderCenter() {
	a.wikiGame = ""
	a.closePlaytime()
	a.shaderGame = ""
	a.screenshotGame = ""
	if s := accountUIs[a]; s != nil {
		s.show = false
	}
	a.reminderState().show = true
	a.routeChanged()
}
func (a *App) closeReminderCenter() {
	if a.reminders != nil && a.reminders.show {
		a.reminders.show = false
		a.routeChanged()
	}
}
func (a *App) renderReminderEntry() {
	ui.Button("提醒中心 ›").Key("reminder-center-entry").Style(style.Width(style.Fill)).OnClick(func() {
		a.openReminderCenter()
	})
}
func (a *App) renderReminderCenter() bool {
	v := a.reminderState()
	if a.appearanceRevision == nil {
		a.appearanceRevision = ui.NewSignal(0)
	}
	if !v.show {
		return false
	}
	selectedFilter := ui.NewSignal(v.filter)
	message := ui.NewSignal(v.message)
	settingsRevision := ui.NewSignal(0)
	tick := ui.NewSignal(0)
	quiet := ui.NewSignal(v.settings.Quiet)
	save := func() {
		a.saveReminders()
		message.Set(v.message)
		settingsRevision.Set(settingsRevision.Peek() + 1)
	}
	c := ui.Current()
	var cancel func()
	var schedule func()
	schedule = func() { cancel = c.After(time.Minute, func() { tick.Set(tick.Peek() + 1); schedule() }) }
	schedule()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	desktopScroll(&v.scroll).Key("reminder-center-scroll").Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(24), style.Gap(18)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
				ui.Button("‹ 返回详情").OnClick(func() {
					a.closeReminderCenter()
				})
				ui.Text("提醒中心").Style(style.FontSize(24), style.FontWeight(style.Bold))
				ui.Spacer()
				ui.Text(func() string {
					_ = v.revision.Get()
					return fmt.Sprintf("%d 项提醒", len(a.reminderItems(time.Now())))
				}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			ui.Text("官方前瞻＋当前角色日历与便笺 · 按提醒时间排序 · 应用退出后不再提醒").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			ui.Column().Style(style.Width(style.Fill), style.Padding(18), style.Gap(14), style.Radius(20), style.Background(style.Palette.Surface)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					ui.Text("桌面提醒").Style(style.FontSize(17), style.FontWeight(style.Bold))
					ui.Spacer()
					desktop := ui.NewSignal(v.settings.Desktop)
					ui.Switch(desktop, "启用桌面通知").OnChange(func() { v.settings.Desktop = desktop.Peek(); save() })
				})
				ui.Text("前瞻开播前 15 分钟提醒，无需登录；便笺使用 15 分钟内的快照。桌面通知与免打扰设置同样生效。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.Row().Style(style.Wrap(true), style.Gap(16)).Children(func() {
					for _, opt := range []struct {
						label string
						value *bool
					}{{"前瞻直播", &v.settings.Broadcasts}, {"活动", &v.settings.Events}, {"卡池", &v.settings.Banners}, {"周期挑战", &v.settings.Challenges}, {"便笺", &v.settings.Notes}} {
						checked := ui.NewSignal(*opt.value)
						ui.Checkbox(checked, opt.label).OnChange(func() { *opt.value = checked.Peek(); save() })
					}
				})
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(12), style.Align(style.Center)).Children(func() {
					ui.Text("日历提前").Style(style.FontSize(12))
					lead := ui.NewSignal(fmt.Sprintf("%d 小时", v.settings.LeadHours))
					ui.Select(lead, []string{"1 小时", "6 小时", "24 小时", "72 小时"}).OnChange(func() { fmt.Sscanf(lead.Peek(), "%d 小时", &v.settings.LeadHours); save() })
					ui.Checkbox(quiet, "免打扰").OnChange(func() { v.settings.Quiet = quiet.Peek(); save() })
					start, end := ui.NewSignal(fmt.Sprintf("%02d:00", v.settings.QuietStart)), ui.NewSignal(fmt.Sprintf("%02d:00", v.settings.QuietEnd))
					hours := []string{}
					for h := 0; h < 24; h++ {
						hours = append(hours, fmt.Sprintf("%02d:00", h))
					}
					ui.Select(start, hours).Disabled(func() bool { return !quiet.Get() }).OnChange(func() { fmt.Sscanf(start.Peek(), "%d:00", &v.settings.QuietStart); save() })
					ui.Text("至")
					ui.Select(end, hours).Disabled(func() bool { return !quiet.Get() }).OnChange(func() { fmt.Sscanf(end.Peek(), "%d:00", &v.settings.QuietEnd); save() })
				})
				ui.Show(func() bool { return message.Get() != "" }, func() { ui.Text(message.Get).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted)) })
			})
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8)).Children(func() {
				for _, filter := range []string{"全部", "前瞻直播", "活动", "卡池", "周期挑战", "便笺"} {
					name := filter
					bg := func() style.Color {
						if selectedFilter.Get() == name {
							return style.Palette.Accent.Alpha(.16)
						}
						return style.Palette.Surface
					}
					ui.Button(filter).Label("筛选" + filter).Style(style.Background(bg)).OnClick(func() {
						v.filter = name
						selectedFilter.Set(name)
					})
				}
			})
			ui.Dynamic(func() {
				currentFilter := selectedFilter.Get()
				_ = settingsRevision.Get()
				_ = tick.Get()
				_ = v.revision.Get()
				now := time.Now()
				items := a.reminderItems(now)
				if len(items) == 0 {
					ui.Column().Style(style.Width(style.Fill), style.Padding(24), style.Gap(10), style.Radius(20), style.Background(style.Palette.Surface)).Children(func() {
						ui.Text("暂无可用提醒").Style(style.FontSize(18), style.FontWeight(style.Bold))
						ui.Text("暂无已公布且可确认时间的前瞻。账号提醒需登录并刷新官方日历或便笺；未返回时间的项目不会编造提醒。").Style(style.FontSize(13))
					})
				}
				shown := 0
				for _, it := range items {
					if currentFilter != "全部" && currentFilter != reminderKindName(it.Kind) {
						continue
					}
					shown++
					cardColor := func() style.Color {
						if a.appearanceRevision != nil {
							_ = a.appearanceRevision.Get()
						}
						if it.Stale {
							return style.Palette.TextMuted
						}
						if it.End-now.Unix() <= 86400 {
							return style.Hex("#ee9b83")
						}
						return style.Palette.Accent
					}
					ui.Column().Key("reminder/"+it.ID).Style(style.Width(style.Fill), style.Padding(18), style.Gap(10), style.Radius(18), style.Background(func() style.Color { return cardColor().Alpha(.08) }), style.BorderWidth(1), style.BorderColor(func() style.Color { return cardColor().Alpha(.22) })).Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10), style.Align(style.Center)).Children(func() {
							ui.Text(reminderGameName(it.Code)+" · "+reminderKindName(it.Kind)).Style(style.FontSize(11), style.TextColor(cardColor))
							ui.Spacer()
							ui.Text(reminderItemRemaining(it, now)).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(cardColor))
						})
						ui.Text(it.Title).Style(style.FontSize(17), style.FontWeight(style.Bold))
						ui.Text(time.Unix(it.End, 0).Local().Format("01-02 15:04")+" · "+it.Detail).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						status := "列表可见 · 该分类桌面提醒已关闭"
						if v.settings.Enabled(it.Kind) {
							status = "桌面通知未开启"
							if v.settings.Desktop {
								status = "等待提醒时间"
								if v.settings.InQuiet(now) {
									status = "免打扰中"
								}
							}
						}
						if _, sent := v.settings.Sent[it.ID]; sent {
							status = "已提醒"
						}
						if it.Stale {
							status = "缓存已过期 · 请刷新，暂不发送通知"
						}
						ui.Text(status+" · 数据更新于 "+time.Unix(it.Updated, 0).Local().Format("01-02 15:04")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
						ui.Button("查看并刷新 ›").Style(style.FontSize(12)).OnClick(func() {
							v.show = false
							if it.Kind == "broadcast" {
								a.SelectGame(it.Code)
							} else if it.Kind == "note" {
								a.SelectGame(it.Code)
							} else {
								a.openChronicle(it.Code)
								g := a.accountState().game(it.Code)
								g.chronicle.tab = "event"
								if it.Kind == "banner" {
									g.chronicle.tab = "banner"
								}
							}
						})
					})
				}
				if shown == 0 && len(items) > 0 {
					ui.Text("此分类暂无提醒").Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted))
				}
			})
			ui.Column().Style(style.Width(style.Fill), style.Padding(18), style.Gap(10), style.Radius(18), style.Background(style.Palette.Surface)).Children(func() {
				ui.Text("更新提醒数据").Style(style.FontSize(15), style.FontWeight(style.Bold))
				ui.Text("前瞻公告无需登录，缓存 6 小时后检查更新；账号数据不后台请求、不自动重试验证。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				featureButton("刷新前瞻公告").Disabled(a.broadcastState().busyState()).OnClick(func() {
					a.refreshBroadcasts(broadcasts.Games, true)
				})
				ui.Row().Style(style.Wrap(true), style.Gap(10)).Children(func() {
					for _, game := range account.AccountGames {
						code := game.Code
						if !game.Calendar {
							if game.Notes {
								ui.Button(game.Name + "便笺 ›").OnClick(func() {
									v.show = false
									a.SelectGame(code)
								})
							}
							continue
						}
						ui.Button(reminderGameName(code) + "日历 ›").OnClick(func() {
							v.show = false
							a.openChronicle(code)
						})
					}
				})
			})
		})
	})
	return true
}
