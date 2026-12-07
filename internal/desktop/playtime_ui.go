package desktop

import (
	"fmt"
	"strings"
	"time"

	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/egoist/mygo/ui"
)

type playtimeCalendar struct {
	month    time.Time
	selected string
	summary  launch.Summary
	err      string
	scroll   ui.ScrollState
}

func (s *launchUIState) calendar(code string) *playtimeCalendar {
	if p := s.calendars[code]; p != nil {
		return p
	}
	today := launch.Today()
	p := &playtimeCalendar{month: launch.MonthStart(today), selected: today.Format("2006-01-02")}
	s.calendars[code] = p
	return p
}

// closePlaytime is a routing-only helper for account/sidebar navigation.
func (a *App) closePlaytime() {
	if s := launchUIs[a]; s != nil {
		s.playtimeGame = ""
	}
}
func (a *App) openPlaytime(code string) {
	if s := launchUIs[a]; s != nil {
		if accountUIs[a] != nil {
			a.closeAccount()
		}
		s.playtimeGame = code
	}
}

func formatPlaytime(ms int64) string { return launch.FormatTime(ms) }
func playtimeLevel(ms int64) int {
	switch {
	case ms <= 0:
		return 0
	case ms < 3600000:
		return 1
	case ms < 10800000:
		return 2
	case ms < 21600000:
		return 3
	default:
		return 4
	}
}
func (p *playtimeCalendar) shift(n int) {
	p.month = launch.ShiftMonth(p.month, n)
	p.selected = p.month.Format("2006-01-02")
}
func playtimeDayDuration(r launch.Record, day string) int64 {
	var total int64
	for _, s := range r.Segments {
		if s.Day == day {
			total += s.DurationMS
		}
	}
	return total
}
func playtimeStatus(r launch.Record) string {
	status := "记录不完整"
	if r.Active {
		status = "运行中"
	} else {
		switch r.Status {
		case "normal":
			status = "正常结束"
		case "forced":
			status = "强制停止"
		case "failed":
			status = "异常退出"
		}
	}
	if r.Partial {
		status += " · 仅统计受管时段／记录不完整"
	}
	return status
}

// playtimeDuration gives the quantity priority without changing time accounting.
func playtimeDuration(c *ui.Context, ms int64, size float32, tone ui.Color) {
	ui.Row(c).Wrap().Gap(5).AlignItems(ui.Center).Children(func() {
		if ms > 0 && ms < 60000 {
			ui.Text(c, "不足 1").FontSize(size).Bold().TextColor(tone)
			ui.Text(c, "分钟").FontSize(12).TextColor(c.Theme().TextMuted)
			return
		}
		for _, part := range []struct {
			value int64
			unit  string
		}{{ms / 3600000, "小时"}, {ms / 60000 % 60, "分钟"}} {
			ui.Text(c, fmt.Sprintf("%d", part.value)).FontSize(size).Bold().TextColor(tone)
			ui.Text(c, part.unit).FontSize(12).TextColor(c.Theme().TextMuted)
		}
	})
}

// Same-day ranges omit repeated date/seconds; timezone is stated once per record.
func playtimeSessionRange(r launch.Record, first, last int) string {
	start := time.UnixMilli(r.Start).In(time.FixedZone("", first))
	if r.Active {
		return start.Format("01-02 15:04") + " → 运行中 · UTC" + start.Format("-07:00")
	}
	end := time.UnixMilli(r.End).In(time.FixedZone("", last))
	if first == last {
		endFormat := "15:04"
		if start.Format("2006-01-02") != end.Format("2006-01-02") {
			endFormat = "01-02 15:04"
		}
		return start.Format("01-02 15:04") + " → " + end.Format(endFormat) + " · UTC" + start.Format("-07:00")
	}
	return start.Format("01-02 15:04 -07:00") + " → " + end.Format("01-02 15:04 -07:00")
}
func playtimeCompact(ms int64) string {
	if ms <= 0 {
		return ""
	}
	if ms < 60000 {
		return "＜1分"
	}
	h, m := ms/3600000, ms/60000%60
	if h == 0 {
		return fmt.Sprintf("%d分", m)
	}
	if m == 0 {
		return fmt.Sprintf("%d时", h)
	}
	return fmt.Sprintf("%d时%d分", h, m)
}
func playtimeSummaryCard(c *ui.Context, title string, ms int64, caption string, tone ui.Color) {
	ui.Column(c).Grow(1).Basis(220).MinWidth(0).Padding(18, 20).Gap(10).Radius(20).Background(c.Theme().Surface).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			featureIcon(c, "clock", 17, tone)
			ui.Text(c, title).FontSize(12).TextColor(c.Theme().TextMuted)
		})
		playtimeDuration(c, ms, 30, tone)
		ui.Text(c, caption).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
	})
}

// renderPlaytime replaces only the right-hand content; navigation and accounting stay unchanged.
func (a *App) renderPlaytime(c *ui.Context, code string) bool {
	s := launchUIs[a]
	if s == nil || s.playtimeGame != code {
		return false
	}
	p := s.calendar(code)
	today := launch.Today()
	ui.Column(c).Key("playtime-" + code).Fill().Padding(24).Gap(18).Children(func() {
		ui.Row(c).FillWidth().Children(func() {
			if featureButton(c, "‹ 返回游戏详情").Padding(8, 12).Radius(14).Clicked() {
				s.playtimeGame = ""
			}
		})
		desktopScroll(c, &p.scroll).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(20).Children(func() {
				name := code
				for _, g := range a.Games {
					if g.Code == code {
						name = g.Name
						break
					}
				}
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					featureBadge(c, "游玩记录", 46)
					ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
						ui.Text(c, name+" · 游玩记录").FontSize(25).Bold().Wrap()
						ui.Text(c, "把每一段旅程，留在日历里").FontSize(12).TextColor(c.Theme().TextMuted)
					})
				})
				var monthTotal int64
				monthDays := 0
				key := launch.MonthKey(p.month)
				for day, ms := range p.summary.Days {
					if strings.HasPrefix(day, key) {
						monthTotal += ms
						if ms > 0 {
							monthDays++
						}
					}
				}
				ui.Row(c).FillWidth().Wrap().Gap(12).Children(func() {
					playtimeSummaryCard(c, "累计游玩", p.summary.TotalMS, "自启用记录以来的有效时长", c.Theme().Accent)
					playtimeSummaryCard(c, "所选月份", monthTotal, fmt.Sprintf("%s · 游玩 %d 天", launch.MonthLabel(p.month), monthDays), c.Theme().Text)
				})
				ui.Column(c).FillWidth().Padding(18).Gap(12).Radius(20).Background(c.Theme().Surface).Children(func() {
					ui.Row(c).FillWidth().Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, launch.MonthLabel(p.month)).FontSize(20).Bold().Grow(1)
						if ui.Button(c, "‹ 上月").FontSize(12).Padding(7, 10).Radius(12).Clicked() {
							p.shift(-1)
						}
						if ui.Button(c, "回到本月").FontSize(12).Padding(7, 10).Radius(12).Clicked() {
							p.month = launch.MonthStart(today)
							p.selected = today.Format("2006-01-02")
						}
						if ui.Button(c, "下月 ›").FontSize(12).Padding(7, 10).Radius(12).Clicked() {
							p.shift(1)
						}
					})
					ui.Row(c).FillWidth().Gap(6).Children(func() {
						for _, day := range []string{"一", "二", "三", "四", "五", "六", "日"} {
							ui.Text(c, day).Grow(1).Basis(0).FontSize(11).TextColor(c.Theme().TextMuted).TextAlign(ui.Center)
						}
					})
					palette := []uint32{0xf0f4f8, 0xdaf3e9, 0xa5dec9, 0x70c5aa, 0x369b7d}
					if c.Theme().Dark {
						palette = []uint32{0x172334, 0x1b3a39, 0x20564b, 0x27745c, 0x32916d}
					}
					grid := launch.MonthDays(p.month)
					for week := 0; week < len(grid)/7; week++ {
						ui.Row(c).FillWidth().Key(fmt.Sprintf("week-%d", week)).Gap(6).Children(func() {
							for _, date := range grid[week*7 : week*7+7] {
								if date == nil {
									ui.Box(c).Grow(1).Basis(0).Height(66)
									continue
								}
								day := date.Format("2006-01-02")
								ms := p.summary.Days[day]
								level := playtimeLevel(ms)
								color := palette[level]
								fg := c.Theme().Text
								muted := c.Theme().TextMuted
								if !c.Theme().Dark && level >= 3 {
									fg = ui.Hex("#123c32")
									muted = fg.Alpha(.85)
								}
								if c.Theme().Dark && level > 0 {
									fg = ui.Hex("#e8fff5")
									muted = ui.Hex("#bce3d2")
								}
								cell := ui.ButtonBase(c.Key(day)).Grow(1).Basis(0).MinWidth(0).Height(66).Padding(5, 2).Radius(13).Background(ui.RGB(uint8(color>>16), uint8(color>>8), uint8(color))).Disabled(date.After(today)).Label(day + " · " + formatPlaytime(ms))
								if day == p.selected {
									cell.Border(2, c.Theme().Accent)
								}
								cell.Children(func() {
									ui.Column(c).Fill().Gap(5).Center().Children(func() {
										ui.Text(c, fmt.Sprintf("%d", date.Day())).FontSize(15).Bold().TextColor(fg)
										label := playtimeCompact(ms)
										if label == "" && day == today.Format("2006-01-02") {
											label = "今天"
										}
										ui.Text(c, label).FontSize(10).TextColor(muted)
									})
								})
								if cell.Clicked() {
									p.selected = day
								}
							}
						})
					}
					ui.Row(c).FillWidth().Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "游玩时长").FontSize(10).TextColor(c.Theme().TextMuted)
						for i, label := range []string{"无记录", "＜1 小时", "1–3 小时", "3–6 小时", "≥6 小时"} {
							ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
								color := palette[i]
								ui.Box(c).Size(8, 8).Radius(2).Background(ui.RGB(uint8(color>>16), uint8(color>>8), uint8(color)))
								ui.Text(c, label).FontSize(10).TextColor(c.Theme().TextMuted)
							})
						}
					})
				})
				if p.err != "" {
					ui.Text(c, "统计不可用："+p.err).FontSize(12).TextColor(c.Theme().Danger).Wrap()
				}
				dayTotal := p.summary.Days[p.selected]
				dateLabel := p.selected
				if d, e := time.Parse("2006-01-02", p.selected); e == nil {
					dateLabel = d.Format("1 月 2 日") + " · 周" + []string{"日", "一", "二", "三", "四", "五", "六"}[d.Weekday()]
				}
				ui.Row(c).FillWidth().Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).Gap(4).Children(func() {
						ui.Text(c, "当日会话").FontSize(18).Bold()
						ui.Text(c, dateLabel).FontSize(12).TextColor(c.Theme().TextMuted)
					})
					playtimeDuration(c, dayTotal, 23, c.Theme().Text)
				})
				count := 0
				for _, record := range p.summary.Records {
					daily := playtimeDayDuration(record, p.selected)
					if daily <= 0 {
						continue
					}
					count++
					cross := false
					for _, seg := range record.Segments {
						if seg.Day != p.selected {
							cross = true
						}
					}
					first, last := 0, 0
					if len(record.Segments) > 0 {
						first = record.Segments[0].OffsetSeconds
						last = record.Segments[len(record.Segments)-1].OffsetSeconds
					}
					base := record
					base.Partial = false
					status := playtimeStatus(base)
					tone := c.Theme().TextMuted
					if record.Active || record.Status == "normal" {
						tone = c.Theme().Accent
					} else if record.Status == "failed" || record.Status == "forced" {
						tone = ui.Hex("#bb8544")
						if c.Theme().Dark {
							tone = ui.Hex("#e5b97b")
						}
					}
					ui.Column(c).FillWidth().Key(record.ID).Gap(10).Padding(17, 18).Radius(18).Background(c.Theme().Surface).Children(func() {
						ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, record.Profile).FontSize(15).Bold().Grow(1).Wrap()
							ui.Text(c, status).FontSize(11).TextColor(tone).Padding(4, 8).Radius(8).Background(tone.Alpha(.10))
							if cross {
								ui.Text(c, "跨日会话").FontSize(10).TextColor(c.Theme().TextMuted)
							}
						})
						ui.Row(c).FillWidth().Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
							featureIcon(c, "clock", 13, c.Theme().TextMuted)
							ui.Text(c, playtimeSessionRange(record, first, last)).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
						})
						ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "当日计入").FontSize(11).TextColor(c.Theme().TextMuted)
							ui.Text(c, formatPlaytime(daily)).FontSize(15).Bold()
							ui.Spacer(c)
							ui.Text(c, "本次有效 "+formatPlaytime(record.DurationMS)).FontSize(11).TextColor(c.Theme().TextMuted)
						})
						if record.Partial {
							ui.Text(c, "仅统计受管时段 · 记录不完整").FontSize(11).TextColor(tone).Wrap()
						}
					})
				}
				if count == 0 {
					ui.Column(c).FillWidth().Padding(24).Gap(6).Radius(18).Background(c.Theme().Surface).Children(func() {
						ui.Text(c, "当日暂无游玩记录").FontSize(14)
						ui.Text(c, "选择日历中有颜色的日期，查看对应会话。").FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
					})
				}
				ui.Text(c, "统计范围 · 仅包含启用记录后，由 Hoyo Center 启动的会话；不含休眠和前后脚本时长。").FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
			})
		})
	})
	return true
}
