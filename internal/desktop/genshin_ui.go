package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strconv"
)

var genshinPoolNames = []string{"角色祈愿", "武器祈愿", "常驻祈愿", "新手祈愿", "集录祈愿"}

type genshinSummary struct {
	total, five, current int
	fiveRows             []account.Object
	average              string
}

func summarizeGenshin(rows []account.Object) genshinSummary {
	s := genshinSummary{total: len(rows), average: "—"}
	interval := 0
	previous := false
	completeTotal, completeCount := 0, 0
	for _, row := range rows {
		interval++
		rank := accountText(row["rank_type"])
		if rank != "5" {
			continue
		}
		s.five++
		rec := account.Object{}
		for k, v := range row {
			rec[k] = v
		}
		rec["count"] = interval
		rec["interval_complete"] = previous
		if previous {
			completeTotal += interval
			completeCount++
		}
		s.fiveRows = append(s.fiveRows, rec)
		interval = 0
		previous = true
	}
	s.current = interval
	if completeCount > 0 {
		s.average = strconv.FormatFloat(float64(completeTotal)/float64(completeCount), 'f', 1, 64)
	}
	return s
}

func (a *App) renderAccountGenshin(g *accountGameUI, snap *account.Snapshot) {
	c := ui.Current()
	if g.pool == "" {
		g.pool = "301"
	}
	total, five := 0, 0
	for _, p := range snap.GenshinPools {
		v := summarizeGenshin(p.Records)
		total += v.total
		five += v.five
	}
	gachaOverview("已保存祈愿", strconv.Itoa(total), "五星数量", strconv.Itoa(five), "本机保存的逐抽记录")
	gachaPanel(func() {
		gachaPanelTitle("卡池统计", "选择卡池，查看高稀有度记录", "五星历史")
		gachaPoolTabs(g, account.GenshinPools(), genshinPoolNames)
		ui.Dynamic(func() {
			_ = g.poolSelection().Get()
			var selected *account.GenshinPool
			for i := range snap.GenshinPools {
				if snap.GenshinPools[i].Type == g.pool {
					selected = &snap.GenshinPools[i]
					break
				}
			}
			if selected == nil {
				gachaEmpty("暂无该卡池记录")
				return
			}
			stat := summarizeGenshin(selected.Records)
			ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Wrap(true)).Children(func() {
				gachaChannelMetric("祈愿次数", strconv.Itoa(stat.total), gachaAccent())
				gachaChannelMetric("五星数量", strconv.Itoa(stat.five), gachaGold())
				gachaChannelMetric("平均五星间隔", stat.average, zzzRarityTone("2", c.Theme().Dark))
			})
			progress := []string{}
			if len(selected.Records) > 0 {
				progress = append(progress, strconv.Itoa(stat.current))
			}
			pity := 90
			if g.pool == "302" {
				pity = 80
			}
			if g.pool == "100" {
				pity = 0
			}
			renderGachaLuck(gachaLuckFromRecords(stat.fiveRows, "count", pity, true), "五星")
			gachaCurrentProgress(progress, "按本机已保存记录统计")
			gachaCountLegend("出五星抽数")
			ui.Text("五星记录").Style(style.FontSize(17), style.FontWeight(style.Bold))
			if len(stat.fiveRows) == 0 {
				gachaEmpty("暂无五星记录")
			}
			scale := 90
			if g.pool == "302" {
				scale = 80
			}
			ordered := []account.Object{}
			for i := len(stat.fiveRows) - 1; i >= 0; i-- {
				ordered = append(ordered, stat.fiveRows[i])
			}
			for _, group := range genshinVersionGroups(ordered, snap.Role.Region) {
				ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
					gachaVersionHeading("hk4e", group.version)
					if group.version == "" {
						ui.Text("记录时间不在已有版本日历内，或该区服暂无对应日历。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					}
					for _, row := range group.rows {
						if up, known := account.GenshinUP(g.pool, snap.Role.Region, row); known {
							row["is_up"] = up
						}
						ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
							a.gachaRecord(row, row, "count", scale, "hk4e")
							if row["interval_complete"] == false {
								ui.Text("起始记录 · 至少 "+accountText(row["count"])+" 抽").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
							}
						})
					}
				})
			}
		})
	})
}
