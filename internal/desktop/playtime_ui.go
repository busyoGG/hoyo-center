package desktop

import (
	"fmt"
	"strings"
	"time"

	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type playtimeCalendar struct {
	month          time.Time
	selected       string
	revision       *ui.Signal[int]
	selectedSignal *ui.Signal[string]
	summary        launch.Summary
	err            string
	scroll         *ui.ScrollState
}

func (s *launchUIState) calendar(code string) *playtimeCalendar {
	if p := s.calendars[code]; p != nil {
		return p
	}
	today := launch.Today()
	selected := today.Format("2006-01-02")
	p := &playtimeCalendar{
		month:          launch.MonthStart(today),
		selected:       selected,
		revision:       ui.NewSignal(0),
		selectedSignal: ui.NewSignal(selected),
	}
	s.calendars[code] = p
	return p
}

// closePlaytime is a routing-only helper for account/sidebar navigation.
func (a *App) closePlaytime() {
	if s := launchUIs[a]; s != nil {
		s.playtimeGame = ""
		a.routeChanged()
	}
}
func (a *App) openPlaytime(code string) {
	if s := launchUIs[a]; s != nil {
		if accountUIs[a] != nil {
			a.closeAccount()
		}
		s.playtimeGame = code
		a.routeChanged()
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
func (p *playtimeCalendar) changed() {
	p.revision.Set(p.revision.Peek() + 1)
}

func (p *playtimeCalendar) selectDay(day string) {
	p.selected = day
	p.selectedSignal.Set(day)
}

func (p *playtimeCalendar) shift(n int) {
	p.month = launch.ShiftMonth(p.month, n)
	p.selectDay(p.month.Format("2006-01-02"))
	p.changed()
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
func playtimeDuration(ms int64, size float32, tone style.Color) {
	ui.Row().Style(style.Wrap(true), style.Gap(5), style.Align(style.Center)).Children(func() {
		if ms > 0 && ms < 60000 {
			ui.Text("不足 1").Style(style.FontSize(size), style.FontWeight(style.Bold), style.TextColor(tone))
			ui.Text("分钟").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			return
		}
		for _, part := range []struct {
			value int64
			unit  string
		}{{ms / 3600000, "小时"}, {ms / 60000 % 60, "分钟"}} {
			ui.Textf("%d", part.value).Style(style.FontSize(size), style.FontWeight(style.Bold), style.TextColor(tone))
			ui.Text(part.unit).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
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
func playtimeSummaryCard(title string, ms int64, caption string, tone style.Color) {
	ui.Column().Style(style.Grow(1), style.Basis(220), style.MinWidth(0), style.Padding(18, 20), style.Gap(10), style.Radius(20), style.Background(style.Palette.Surface)).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			featureIcon("clock", 17, tone)
			ui.Text(title).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		})
		playtimeDuration(ms, 30, tone)
		ui.Text(caption).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
	})
}

// renderPlaytime replaces only the right-hand content; navigation and accounting stay unchanged.
func playtimePalette(dark bool) []uint32 {
	if dark {
		return []uint32{0x172334, 0x1b3a39, 0x20564b, 0x27745c, 0x32916d}
	}
	return []uint32{0xf0f4f8, 0xdaf3e9, 0xa5dec9, 0x70c5aa, 0x369b7d}
}

func (a *App) renderPlaytime(code string) bool {
	c := ui.Current()
	s := launchUIs[a]
	if s == nil || s.playtimeGame != code {
		return false
	}
	p := s.calendar(code)
	if a.appearanceRevision == nil {
		a.appearanceRevision = ui.NewSignal(0)
	}
	today := launch.Today()
	ui.Column().Key("playtime-"+code).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24), style.Gap(18)).Children(func() {
		ui.Row().Style(style.Width(style.Fill)).Children(func() {
			featureButton("‹ 返回游戏详情").Style(style.Padding(8, 12), style.Radius(14)).OnClick(a.closePlaytime)
		})
		desktopScroll(&p.scroll).Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(20)).Children(func() {
				name := code
				for _, g := range a.Games {
					if g.Code == code {
						name = g.Name
						break
					}
				}
				ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
					featureBadge("游玩记录", 46)
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(5)).Children(func() {
						ui.Text(name+" · 游玩记录").Style(style.FontSize(25), style.FontWeight(style.Bold))
						ui.Text("把每一段旅程，留在日历里").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
				})
				ui.Dynamic(func() {
					_ = p.revision.Get()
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
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(12)).Children(func() {
						playtimeSummaryCard("累计游玩", p.summary.TotalMS, "自启用记录以来的有效时长", style.Palette.Accent)
						playtimeSummaryCard("所选月份", monthTotal, fmt.Sprintf("%s · 游玩 %d 天", launch.MonthLabel(p.month), monthDays), style.Palette.Text)
					})
				})
				ui.Column().Style(style.Width(style.Fill), style.Padding(18), style.Gap(12), style.Radius(20), style.Background(style.Palette.Surface)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10), style.Align(style.Center)).Children(func() {
						ui.Text(func() string { _ = p.revision.Get(); return launch.MonthLabel(p.month) }).Style(style.FontSize(20), style.FontWeight(style.Bold), style.Grow(1))
						ui.Button("‹ 上月").Style(style.FontSize(12), style.Padding(7, 10), style.Radius(12)).OnClick(func() {
							p.shift(-1)
						})
						ui.Button("回到本月").Style(style.FontSize(12), style.Padding(7, 10), style.Radius(12)).OnClick(func() {
							p.month = launch.MonthStart(today)
							p.selectDay(today.Format("2006-01-02"))
							p.changed()
						})
						ui.Button("下月 ›").Style(style.FontSize(12), style.Padding(7, 10), style.Radius(12)).OnClick(func() {
							p.shift(1)
						})
					})
					ui.Row().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
						for _, day := range []string{"一", "二", "三", "四", "五", "六", "日"} {
							ui.Text(day).Style(style.Grow(1), style.Basis(0), style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center))
						}
					})
					ui.Dynamic(func() {
						_ = p.revision.Get()
						palette := playtimePalette(c.Theme().Dark)
						grid := launch.MonthDays(p.month)
						for week := 0; week < len(grid)/7; week++ {
							ui.Row().Style(style.Width(style.Fill), style.Gap(6)).Key(fmt.Sprintf("week-%d", week)).Children(func() {
								for _, date := range grid[week*7 : week*7+7] {
									if date == nil {
										ui.Box().Style(style.Grow(1), style.Basis(0), style.Height(66))
										continue
									}
									day := date.Format("2006-01-02")
									ms := p.summary.Days[day]
									level := playtimeLevel(ms)
									color := palette[level]
									fg := style.Palette.Text
									muted := style.Palette.TextMuted
									if !c.Theme().Dark && level >= 3 {
										fg = style.Hex("#123c32")
										muted = fg.Alpha(.85)
									}
									if c.Theme().Dark && level > 0 {
										fg = style.Hex("#e8fff5")
										muted = style.Hex("#bce3d2")
									}
									cell := ui.ButtonBase().Key(day).Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(66), style.Padding(5, 2), style.Radius(13), style.Background(style.RGB(uint8(color>>16), uint8(color>>8), uint8(color)))).Disabled(date.After(today)).Label(day + " · " + formatPlaytime(ms))
									cell.Style(style.BorderWidth(func() float32 {
										if p.selectedSignal.Get() == day {
											return 2
										}
										return 0
									}), style.BorderColor(func() style.Color { return style.Palette.Accent }))
									cell.Children(func() {
										ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(5), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
											ui.Textf("%d", date.Day()).Style(style.FontSize(15), style.FontWeight(style.Bold), style.TextColor(fg))
											label := playtimeCompact(ms)
											if label == "" && day == today.Format("2006-01-02") {
												label = "今天"
											}
											ui.Text(label).Style(style.FontSize(10), style.TextColor(muted))
										})
									})
									cell.OnClick(func() { p.selectDay(day) })
								}
							})
						}
					})
					ui.Dynamic(func() {
						_ = p.revision.Get()
						palette := playtimePalette(c.Theme().Dark)
						ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10), style.Align(style.Center)).Children(func() {
							ui.Text("游玩时长").Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
							for i, label := range []string{"无记录", "＜1 小时", "1–3 小时", "3–6 小时", "≥6 小时"} {
								ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
									color := palette[i]
									ui.Box().Style(style.Width(8), style.Height(8), style.Radius(2), style.Background(style.RGB(uint8(color>>16), uint8(color>>8), uint8(color))))
									ui.Text(label).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
								})
							}
						})
					})
				})
				ui.Dynamic(func() {
					_ = p.revision.Get()
					_ = a.appearanceRevision.Get()
					if p.err != "" {
						ui.Text("统计不可用："+p.err).Style(style.FontSize(12), style.TextColor(style.Palette.Danger))
					}
					_ = p.selectedSignal.Get()
					dayTotal := p.summary.Days[p.selectedSignal.Peek()]
					selectedDay := p.selectedSignal.Peek()
					dateLabel := selectedDay
					if d, e := time.Parse("2006-01-02", selectedDay); e == nil {
						dateLabel = d.Format("1 月 2 日") + " · 周" + []string{"日", "一", "二", "三", "四", "五", "六"}[d.Weekday()]
					}
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10), style.Align(style.Center)).Children(func() {
						ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
							ui.Text("当日会话").Style(style.FontSize(18), style.FontWeight(style.Bold))
							ui.Text(dateLabel).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						})
						playtimeDuration(dayTotal, 23, style.Palette.Text)
					})
					count := 0
					for _, record := range p.summary.Records {
						daily := playtimeDayDuration(record, selectedDay)
						if daily <= 0 {
							continue
						}
						count++
						cross := false
						for _, seg := range record.Segments {
							if seg.Day != selectedDay {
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
						tone := style.Palette.TextMuted
						if record.Active || record.Status == "normal" {
							tone = style.Palette.Accent
						} else if record.Status == "failed" || record.Status == "forced" {
							tone = style.Hex("#bb8544")
							if c.Theme().Dark {
								tone = style.Hex("#e5b97b")
							}
						}
						ui.Column().Style(style.Width(style.Fill), style.Gap(10), style.Padding(17, 18), style.Radius(18), style.Background(style.Palette.Surface)).Key(record.ID).Children(func() {
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
								ui.Text(record.Profile).Style(style.FontSize(15), style.FontWeight(style.Bold), style.Grow(1))
								ui.Text(status).Style(style.FontSize(11), style.TextColor(tone), style.Padding(4, 8), style.Radius(8), style.Background(tone.Alpha(.10)))
								if cross {
									ui.Text("跨日会话").Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
								}
							})
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(6), style.Align(style.Center)).Children(func() {
								featureIcon("clock", 13, style.Palette.TextMuted)
								ui.Text(playtimeSessionRange(record, first, last)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
							})
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
								ui.Text("当日计入").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
								ui.Text(formatPlaytime(daily)).Style(style.FontSize(15), style.FontWeight(style.Bold))
								ui.Spacer()
								ui.Text("本次有效 "+formatPlaytime(record.DurationMS)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
							})
							if record.Partial {
								ui.Text("仅统计受管时段 · 记录不完整").Style(style.FontSize(11), style.TextColor(tone))
							}
						})
					}
					if count == 0 {
						ui.Column().Style(style.Width(style.Fill), style.Padding(24), style.Gap(6), style.Radius(18), style.Background(style.Palette.Surface)).Children(func() {
							ui.Text("当日暂无游玩记录").Style(style.FontSize(14))
							ui.Text("选择日历中有颜色的日期，查看对应会话。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						})
					}
					ui.Text("统计范围 · 仅包含启用记录后，由 Hoyo Center 启动的会话；不含休眠和前后脚本时长。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})
			})
		})
	})
	return true
}
