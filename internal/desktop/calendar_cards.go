package desktop

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	s "github.com/egoist/mygo/style"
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
	color s.Color
}

func calendarDeadline(item account.CalendarItem, now time.Time, dark bool) calendarTiming {
	color := func(light, darkHex string) s.Color {
		if dark {
			return s.Hex(darkHex)
		}
		return s.Hex(light)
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

func (a *App) calendarCard(item account.CalendarItem, now time.Time) {
	c := ui.Current()
	if a.appearanceRevision == nil {
		a.appearanceRevision = ui.NewSignal(0)
	}
	timing := calendarDeadline(item, now, c.Theme().Dark)
	timingColor := func() s.Color {
		if a.appearanceRevision != nil {
			_ = a.appearanceRevision.Get()
		}
		return calendarDeadline(item, now, a.appearanceDark()).color
	}
	appearance := a.appearanceRevision
	calendarSurface := func() s.Color { _ = appearance.Get(); return s.Palette.Surface }
	ui.Row().Style(s.Width(s.Fill), s.Gap(0), s.Align(s.Stretch), s.Radius(18), s.Background(calendarSurface)).Children(func() {
		ui.Box().Style(s.Width(4), s.Background(func() s.Color { return timingColor().Alpha(.75) }))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(12), s.Padding(18, 20)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(10), s.Align(s.Center)).Children(func() {
				artwork := a.artworkSignal(item.Artwork)
				ui.DynamicOn(artwork.Get, func(img *ui.Bitmap) {
					if img != nil {
						ui.Image(img).Fit(ui.Cover).Style(s.Width(52), s.Height(52), s.Radius(12))
					}
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
					kind := map[string]string{"banner": "限定卡池", "event": "限时活动", "challenge": "周期挑战"}[item.Kind]
					ui.Text(kind).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
					ui.Text(item.Title).Style(s.FontSize(17), s.FontWeight(s.Bold))
				})
				ui.Text(timing.label).Style(s.FontSize(12), s.FontWeight(s.Bold), s.Padding(6, 10), s.Radius(10), s.Background(func() s.Color { return timingColor().Alpha(.12) }), s.TextColor(timingColor))
			})
			if item.Detail != "" {
				ui.Text(strings.ReplaceAll(item.Detail, "\\n", "\n")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}
			entities := item.Entities
			if len(entities) == 0 {
				for _, name := range item.Featured {
					entities = append(entities, account.CalendarEntity{Name: name})
				}
			}
			if item.Kind == "event" || item.Kind == "challenge" {
				ui.Text("活动奖励").Style(s.FontSize(12), s.FontWeight(s.Bold))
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
					ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(timingColor))
				} else if !hasReward {
					ui.Text("官方日历未提供奖励清单，可查看官方详情。").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				}
				if hasReward {
					ui.Text("以官方公布的奖励为准").Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				}
			}
			if len(entities) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(9)).Children(func() {
					for _, entity := range entities {
						ui.Row().Style(s.Gap(10), s.Padding(10, 12), s.Radius(14), s.Background(func() s.Color {
							if a.appearanceRevision != nil {
								_ = a.appearanceRevision.Get()
							}
							return s.Palette.Background.Alpha(.45)
						}), s.BorderWidth(1), s.BorderColor(func() s.Color {
							if a.appearanceRevision != nil {
								_ = a.appearanceRevision.Get()
							}
							return s.Palette.TextMuted.Alpha(.10)
						}), s.Align(s.Center)).Children(func() {
							artwork := a.artworkSignal(entity.Icon)
							ui.DynamicOn(artwork.Get, func(img *ui.Bitmap) {
								if img != nil {
									ui.Image(img).Fit(ui.Contain).Style(s.Width(48), s.Height(48), s.Radius(10))
									return
								}
								ui.Box().Style(s.Width(48), s.Height(48), s.Radius(10), s.Background(func() s.Color { return timingColor().Alpha(.10) }), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
									ui.Text("◇").Style(s.FontSize(22), s.TextColor(timingColor))
								})
							})
							ui.Column().Style(s.Gap(4), s.MaxWidth(190)).Children(func() {
								if entity.Kind != "" && entity.Kind != "奖励" {
									ui.Text(entity.Kind).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
								}
								ui.Text(entity.Name).Style(s.FontSize(12), s.FontWeight(s.Bold))
								if entity.Kind == "奖励" && entity.Quantity != "" {
									ui.Text("× "+entity.Quantity).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(timingColor), s.Padding(3, 7), s.Radius(7), s.Background(func() s.Color { return timingColor().Alpha(.10) }))
								}
							})
						})
					}
				})
			}
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(10), s.Align(s.Center)).Children(func() {
				period := "时间待公布"
				if item.Start > 0 && item.End > 0 {
					period = eventDates(item)
				} else if item.End > 0 {
					period = "结束：" + time.Unix(item.End, 0).In(time.FixedZone("UTC+8", 8*3600)).Format("01-02 15:04")
				}
				ui.Text(period).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1))
				if officialArtURL(item.URL) {
					url := item.URL
					ui.Button("官方详情 ↗").Style(s.FontSize(11)).OnClick(func() {
						c.OpenURL(url)
					})
				}
			})
		})
	})
}
