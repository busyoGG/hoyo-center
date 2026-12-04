package desktop

import (
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/account"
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

func (a *App) renderAccountGenshin(c *ui.Context, g *accountGameUI, snap *account.Snapshot) {
	if g.pool == "" {
		g.pool = "301"
	}
	total, five := 0, 0
	for _, p := range snap.GenshinPools {
		v := summarizeGenshin(p.Records)
		total += v.total
		five += v.five
	}
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		gachaMetric(c, "已保存祈愿", strconv.Itoa(total), false)
		gachaMetric(c, "五星数量", strconv.Itoa(five), true)
	})
	ui.Row(c).Gap(8).Wrap().Children(func() {
		for i, kind := range account.GenshinPools() {
			if ui.Button(c, genshinPoolNames[i]).Selected(g.pool == kind).Clicked() {
				g.pool = kind
			}
		}
	})
	var selected *account.GenshinPool
	for i := range snap.GenshinPools {
		if snap.GenshinPools[i].Type == g.pool {
			selected = &snap.GenshinPools[i]
			break
		}
	}
	if selected == nil {
		ui.Text(c, "暂无该卡池记录").TextColor(c.Theme().TextMuted)
		return
	}
	stat := summarizeGenshin(selected.Records)
	ui.Row(c).FillWidth().Gap(10).Wrap().Children(func() {
		gachaMetric(c, "祈愿次数", strconv.Itoa(stat.total), false)
		gachaMetric(c, "平均五星间隔", stat.average, false)
		gachaMetric(c, "距上次五星", fmt.Sprintf("%d 抽", stat.current), true)
	})
	ui.Text(c, "五星记录").FontSize(18).Bold()
	if len(stat.fiveRows) == 0 {
		ui.Text(c, "暂无五星记录").TextColor(c.Theme().TextMuted)
	}
	scale := 90
	if g.pool == "302" {
		scale = 80
	}
	for i := len(stat.fiveRows) - 1; i >= 0; i-- {
		row := stat.fiveRows[i]
		if up, known := account.GenshinUP(g.pool, snap.Role.Region, row); known {
			row["is_up"] = up
		}
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			a.gachaRecord(c, row, row, "count", scale, "hk4e")
			if row["interval_complete"] == false {
				ui.Text(c, "起始记录 · 至少 "+accountText(row["count"])+" 抽").FontSize(11).TextColor(c.Theme().TextMuted)
			}
		})
	}
}
