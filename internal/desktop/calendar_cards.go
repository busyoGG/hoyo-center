package desktop

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/ui"
)

// Stable ascending end time; unknown ends follow all dated entries.
func calendarByEnd(items []account.CalendarItem) []account.CalendarItem {
	out := append([]account.CalendarItem(nil), items...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].End == 0 {
			return false
		}
		if out[j].End == 0 {
			return true
		}
		return out[i].End < out[j].End
	})
	return out
}

type calendarTiming struct {
	label string
	color ui.Color
}

func calendarDeadline(item account.CalendarItem, now time.Time, dark bool) calendarTiming {
	color := func(light, darkHex string) ui.Color {
		if dark {
			return ui.Hex(darkHex)
		}
		return ui.Hex(light)
	}
	if item.End > 0 && now.Unix() >= item.End {
		return calendarTiming{"已结束", color("#667085", "#96a4b8")}
	}
	if item.Start > now.Unix() {
		return calendarTiming{"即将开始 · " + calendarRemaining(item.Start-now.Unix()), color("#6751c4", "#b4a0f5")}
	}
	if item.End == 0 {
		return calendarTiming{"结束时间待公布", color("#667085", "#96a4b8")}
	}
	left := item.End - now.Unix()
	if left <= 86400 {
		return calendarTiming{"即将结束 · 剩余 " + calendarRemaining(left), color("#bd3548", "#ff9ca7")}
	}
	if left <= 3*86400 {
		return calendarTiming{"剩余 " + calendarRemaining(left), color("#a86212", "#f2c17a")}
	}
	return calendarTiming{"剩余 " + calendarRemaining(left), color("#157a70", "#79daca")}
}
func calendarRemaining(seconds int64) string {
	if seconds < 3600 {
		return fmt.Sprintf("%d 分钟", max(1, (seconds+59)/60))
	}
	if seconds < 86400 {
		return fmt.Sprintf("%d 小时 %d 分钟", seconds/3600, seconds%3600/60)
	}
	return fmt.Sprintf("%d 天 %d 小时", seconds/86400, seconds%86400/3600)
}

func (a *App) calendarCard(c *ui.Context, item account.CalendarItem, now time.Time) {
	timing := calendarDeadline(item, now, c.Theme().Dark)
	ui.Row(c).FillWidth().Gap(0).AlignItems(ui.Stretch).Radius(18).Background(c.Theme().Surface).Children(func() {
		ui.Box(c).Width(4).Background(timing.color.Alpha(.75))
		ui.Column(c).Grow(1).MinWidth(0).Gap(12).Padding(18, 20).Children(func() {
			ui.Row(c).FillWidth().Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
				if img := a.gachaIcon(item.Artwork); img != nil {
					ui.Image(c, img).Size(52, 52).Radius(12).Fit(ui.Cover)
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
					kind := map[string]string{"banner": "限定卡池", "event": "限时活动", "challenge": "周期挑战"}[item.Kind]
					ui.Text(c, kind).FontSize(10).TextColor(c.Theme().TextMuted)
					ui.Text(c, item.Title).FontSize(17).Bold().Wrap()
				})
				ui.Text(c, timing.label).FontSize(12).Bold().Padding(6, 10).Radius(10).Background(timing.color.Alpha(.12)).TextColor(timing.color)
			})
			if item.Detail != "" {
				ui.Text(c, strings.ReplaceAll(item.Detail, "\\n", "\n")).FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
			}
			entities := item.Entities
			if len(entities) == 0 {
				for _, name := range item.Featured {
					entities = append(entities, account.CalendarEntity{Name: name})
				}
			}
			if item.Kind == "event" || item.Kind == "challenge" {
				ui.Text(c, "活动奖励").FontSize(12).Bold()
				hasReward := false
				for _, entity := range entities {
					if entity.Kind == "奖励" {
						hasReward = true
					}
				}
				if item.RewardTotal != nil {
					label := fmt.Sprintf("活动奖励总量 %d", *item.RewardTotal)
					if item.RewardObtained != nil {
						label += fmt.Sprintf(" · 已获取 %d", *item.RewardObtained)
					}
					ui.Text(c, label).FontSize(13).Bold().TextColor(timing.color).Wrap()
				} else if !hasReward {
					ui.Text(c, "官方日历未提供奖励清单，可查看官方详情。").FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
				}
				if hasReward {
					ui.Text(c, "以官方公布的奖励为准").FontSize(10).TextColor(c.Theme().TextMuted)
				}
			}
			if len(entities) > 0 {
				ui.Row(c).FillWidth().Wrap().Gap(9).Children(func() {
					for _, entity := range entities {
						ui.Row(c).Gap(10).Padding(10, 12).Radius(14).Background(c.Theme().Background.Alpha(.45)).Border(1, c.Theme().TextMuted.Alpha(.10)).AlignItems(ui.Center).Children(func() {
							if img := a.gachaIcon(entity.Icon); img != nil {
								ui.Image(c, img).Size(48, 48).Radius(10).Fit(ui.Contain)
							} else {
								ui.Box(c).Size(48, 48).Radius(10).Background(timing.color.Alpha(.10)).Center().Children(func() { ui.Text(c, "◇").FontSize(22).TextColor(timing.color) })
							}
							ui.Column(c).Gap(4).MaxWidth(190).Children(func() {
								if entity.Kind != "" && entity.Kind != "奖励" {
									ui.Text(c, entity.Kind).FontSize(10).TextColor(c.Theme().TextMuted)
								}
								ui.Text(c, entity.Name).FontSize(12).Bold().Wrap()
								if entity.Kind == "奖励" && entity.Quantity != "" {
									ui.Text(c, "× "+entity.Quantity).FontSize(12).Bold().TextColor(timing.color).Padding(3, 7).Radius(7).Background(timing.color.Alpha(.10))
								}
							})
						})
					}
				})
			}
			ui.Row(c).FillWidth().Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
				period := "时间待公布"
				if item.Start > 0 && item.End > 0 {
					period = eventDates(item)
				} else if item.End > 0 {
					period = "结束：" + time.Unix(item.End, 0).In(time.FixedZone("UTC+8", 8*3600)).Format("01-02 15:04")
				}
				ui.Text(c, period).FontSize(11).TextColor(c.Theme().TextMuted).Grow(1).Wrap()
				if officialArtURL(item.URL) {
					url := item.URL
					if ui.Button(c, "官方详情 ↗").FontSize(11).Clicked() {
						c.OpenURL(url)
					}
				}
			})
		})
	})
}
