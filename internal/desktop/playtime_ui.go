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

// renderPlaytime replaces only the existing right-hand card, never opens a
// window. Each game's calendar, selection and scroll survive navigation.
func (a *App) renderPlaytime(c *ui.Context, code string) bool {
	s := launchUIs[a]
	if s == nil || s.playtimeGame != code {
		return false
	}
	p := s.calendar(code)
	today := launch.Today()
	ui.Column(c).Key("playtime-" + code).Fill().Padding(24).Gap(12).Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, "‹ 返回游戏详情").Padding(8, 12).Radius(14).Clicked() {
				s.playtimeGame = ""
			}
		})
		desktopScroll(c, &p.scroll).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				name := code
				for _, g := range a.Games {
					if g.Code == code {
						name = g.Name
						break
					}
				}
				ui.Text(c, name+" · 游玩记录").FontSize(26).Bold()
				var monthTotal int64
				key := launch.MonthKey(p.month)
				for day, ms := range p.summary.Days {
					if strings.HasPrefix(day, key) {
						monthTotal += ms
					}
				}
				ui.Text(c, "累计 "+formatPlaytime(p.summary.TotalMS)+"    该月 "+formatPlaytime(monthTotal))
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					if ui.Button(c, "‹ 上月").Radius(14).Clicked() {
						p.shift(-1)
					}
					ui.Text(c, launch.MonthLabel(p.month)).Grow(1)
					if ui.Button(c, "回到本月").Radius(14).Clicked() {
						p.month = launch.MonthStart(today)
						p.selected = today.Format("2006-01-02")
					}
					if ui.Button(c, "下月 ›").Radius(14).Clicked() {
						p.shift(1)
					}
				})
				ui.Row(c).Gap(6).Children(func() {
					for _, day := range []string{"一", "二", "三", "四", "五", "六", "日"} {
						ui.Text(c, day).Grow(1).Basis(0).TextAlign(ui.Center)
					}
				})
				palette := []uint32{0xffffff, 0xdaf3e9, 0xa5dec9, 0x70c5aa, 0x369b7d}
				if c.Theme().Dark {
					palette = []uint32{0x172334, 0x1b3a39, 0x20564b, 0x27745c, 0x32916d}
				}
				grid := launch.MonthDays(p.month)
				for week := 0; week < len(grid)/7; week++ {
					ui.Row(c).Key(fmt.Sprintf("week-%d", week)).Gap(6).Children(func() {
						for _, date := range grid[week*7 : week*7+7] {
							if date == nil {
								ui.Box(c).Grow(1).Basis(0).Height(60)
								continue
							}
							day := date.Format("2006-01-02")
							ms := p.summary.Days[day]
							color := palette[playtimeLevel(ms)]
							label := fmt.Sprintf("%d", date.Day())
							if ms > 0 {
								label += "\n" + formatPlaytime(ms)
							}
							cell := ui.Button(c.Key(day), label).Grow(1).Basis(0).MinWidth(0).Height(60).Padding(4).Radius(14).Background(ui.RGB(uint8(color>>16), uint8(color>>8), uint8(color))).TextColor(c.Theme().Text).Disabled(date.After(today)).Label(day + " · " + formatPlaytime(ms))
							if day == p.selected {
								cell.Border(2, c.Theme().Accent)
							}
							if cell.Clicked() {
								p.selected = day
							}
						}
					})
				}
				ui.Text(c, "颜色深浅：无记录 · ＜1 小时 · 1–3 小时 · 3–6 小时 · ≥6 小时").FontSize(12).TextColor(c.Theme().TextMuted)
				if p.err != "" {
					ui.Text(c, "统计不可用："+p.err).TextColor(c.Theme().Danger)
				}
				dayTotal := p.summary.Days[p.selected]
				detail := "暂无游玩记录"
				if dayTotal > 0 {
					detail = formatPlaytime(dayTotal)
				}
				ui.Text(c, p.selected+" · "+detail).FontSize(16)
				for _, record := range p.summary.Records {
					daily := playtimeDayDuration(record, p.selected)
					if daily <= 0 {
						continue
					}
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
					end := "运行中"
					if !record.Active {
						end = launch.DateLabel(record.End, last)
					}
					label := record.Profile + " · " + playtimeStatus(record)
					if cross {
						label += " · 跨日会话"
					}
					ui.Column(c).Key(record.ID).Gap(4).Padding(12).Radius(16).Background(c.Theme().Surface).Children(func() {
						ui.Text(c, label)
						ui.Text(c, launch.DateLabel(record.Start, first)+" → "+end).FontSize(12).TextColor(c.Theme().TextMuted)
						ui.Text(c, "当日 "+formatPlaytime(daily)+" · 本次有效时长 "+formatPlaytime(record.DurationMS)).FontSize(12)
					})
				}
				ui.Text(c, "仅记录功能启用后由 Hoyo Center 启动的会话；不含休眠与前后脚本。").FontSize(12).TextColor(c.Theme().TextMuted)
			})
		})
	})
	return true
}
