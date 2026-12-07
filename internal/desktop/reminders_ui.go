package desktop

import (
	"fmt"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"github.com/busyoGG/hoyo-center/internal/broadcasts"
	"github.com/busyoGG/hoyo-center/internal/reminders"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type reminderUI struct {
	loaded, started, show bool
	settings              reminders.Settings
	path, message, filter string
	scroll                ui.ScrollState
}

func (a *App) reminderState() *reminderUI {
	if a.reminders == nil {
		a.reminders = &reminderUI{path: apppaths.Path("config", "reminders.json"), filter: "全部"}
	}
	v := a.reminders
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
}
func (a *App) renderReminderEntry(c *ui.Context) {
	if ui.Button(c, "提醒中心 ›").Key("reminder-center-entry").FillWidth().Clicked() {
		a.openReminderCenter()
	}
}
func (a *App) renderReminderCenter(c *ui.Context) bool {
	v := a.reminderState()
	if !v.show {
		return false
	}
	now := time.Now()
	items := a.reminderItems(now)
	desktopScroll(c.Key("reminder-center"), &v.scroll).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(24).Gap(18).Children(func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				if ui.Button(c, "‹ 返回详情").Clicked() {
					v.show = false
				}
				ui.Text(c, "提醒中心").FontSize(24).Bold()
				ui.Spacer(c)
				ui.Text(c, fmt.Sprintf("%d 项提醒", len(items))).FontSize(12).TextColor(c.Theme().TextMuted)
			})
			ui.Text(c, "官方前瞻＋当前角色日历与便笺 · 按提醒时间排序 · 应用退出后不再提醒").FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
			ui.Column(c).FillWidth().Padding(18).Gap(14).Radius(20).Background(c.Theme().Surface).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "桌面提醒").FontSize(17).Bold()
					ui.Spacer(c)
					if ui.Switch(c, &v.settings.Desktop).Label("启用桌面通知").Changed() {
						a.saveReminders()
					}
				})
				ui.Text(c, "前瞻开播前 15 分钟提醒，无需登录；便笺使用 15 分钟内的快照。桌面通知与免打扰设置同样生效。").FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
				ui.Row(c).Wrap().Gap(16).Children(func() {
					for _, opt := range []struct {
						label string
						value *bool
					}{{"前瞻直播", &v.settings.Broadcasts}, {"活动", &v.settings.Events}, {"卡池", &v.settings.Banners}, {"周期挑战", &v.settings.Challenges}, {"便笺", &v.settings.Notes}} {
						if ui.Checkbox(c, opt.value, opt.label).Changed() {
							a.saveReminders()
						}
					}
				})
				ui.Row(c).FillWidth().Wrap().Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "日历提前").FontSize(12)
					lead := fmt.Sprintf("%d 小时", v.settings.LeadHours)
					ui.Select(c, &lead, []string{"1 小时", "6 小时", "24 小时", "72 小时"}).OnChange(func() { fmt.Sscanf(lead, "%d 小时", &v.settings.LeadHours); a.saveReminders() })
					if ui.Checkbox(c, &v.settings.Quiet, "免打扰").Changed() {
						a.saveReminders()
					}
					start, end := fmt.Sprintf("%02d:00", v.settings.QuietStart), fmt.Sprintf("%02d:00", v.settings.QuietEnd)
					hours := []string{}
					for h := 0; h < 24; h++ {
						hours = append(hours, fmt.Sprintf("%02d:00", h))
					}
					ui.Select(c, &start, hours).Disabled(!v.settings.Quiet).OnChange(func() { fmt.Sscanf(start, "%d:00", &v.settings.QuietStart); a.saveReminders() })
					ui.Text(c, "至")
					ui.Select(c, &end, hours).Disabled(!v.settings.Quiet).OnChange(func() { fmt.Sscanf(end, "%d:00", &v.settings.QuietEnd); a.saveReminders() })
				})
				if v.message != "" {
					ui.Text(c, v.message).FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
				}
			})
			ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
				for _, filter := range []string{"全部", "前瞻直播", "活动", "卡池", "周期挑战", "便笺"} {
					bg := c.Theme().Surface
					if v.filter == filter {
						bg = c.Theme().Accent.Alpha(.16)
					}
					if ui.Button(c, filter).Label("筛选" + filter).Background(bg).Clicked() {
						v.filter = filter
					}
				}
			})
			if len(items) == 0 {
				ui.Column(c).FillWidth().Padding(24).Gap(10).Radius(20).Background(c.Theme().Surface).Children(func() {
					ui.Text(c, "暂无可用提醒").FontSize(18).Bold()
					ui.Text(c, "暂无已公布且可确认时间的前瞻。账号提醒需登录并刷新官方日历或便笺；未返回时间的项目不会编造提醒。").FontSize(13).Wrap()
				})
			}
			shown := 0
			for _, it := range items {
				if v.filter != "全部" && v.filter != reminderKindName(it.Kind) {
					continue
				}
				shown++
				color := c.Theme().Accent
				if it.End-now.Unix() <= 86400 {
					color = ui.Hex("#ee9b83")
				}
				if it.Stale {
					color = c.Theme().TextMuted
				}
				ui.Column(c.Key("reminder/"+it.ID)).FillWidth().Padding(18).Gap(10).Radius(18).Background(color.Alpha(.08)).Border(1, color.Alpha(.22)).Children(func() {
					ui.Row(c).FillWidth().Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, reminderGameName(it.Code)+" · "+reminderKindName(it.Kind)).FontSize(11).TextColor(color)
						ui.Spacer(c)
						ui.Text(c, reminderItemRemaining(it, now)).FontSize(12).Bold().TextColor(color)
					})
					ui.Text(c, it.Title).FontSize(17).Bold().Wrap()
					ui.Text(c, time.Unix(it.End, 0).Local().Format("01-02 15:04")+" · "+it.Detail).FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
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
					ui.Text(c, status+" · 数据更新于 "+time.Unix(it.Updated, 0).Local().Format("01-02 15:04")).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
					if ui.Button(c, "查看并刷新 ›").FontSize(12).Clicked() {
						v.show = false
						a.SelectedCode = it.Code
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
					}
				})
			}
			if shown == 0 && len(items) > 0 {
				ui.Text(c, "此分类暂无提醒").FontSize(14).TextColor(c.Theme().TextMuted)
			}
			ui.Column(c).FillWidth().Padding(18).Gap(10).Radius(18).Background(c.Theme().Surface).Children(func() {
				ui.Text(c, "更新提醒数据").FontSize(15).Bold()
				ui.Text(c, "前瞻公告无需登录，缓存 6 小时后检查更新；账号数据不后台请求、不自动重试验证。").FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
				if featureButton(c, "刷新前瞻公告").Disabled(a.broadcastState().busy).Clicked() {
					a.refreshBroadcasts(broadcasts.Games, true)
				}
				ui.Row(c).Wrap().Gap(10).Children(func() {
					for _, game := range account.AccountGames {
						code := game.Code
						if !game.Calendar {
							if game.Notes {
								if ui.Button(c, game.Name+"便笺 ›").Clicked() {
									v.show = false
									a.SelectGame(code)
								}
							}
							continue
						}
						if ui.Button(c, reminderGameName(code)+"日历 ›").Clicked() {
							v.show = false
							a.SelectedCode = code
							a.openChronicle(code)
						}
					}
				})
			})
		})
	})
	return true
}
