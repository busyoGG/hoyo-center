package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/account"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The statistics index may contain only an avatar. Do not treat missing totals
// as zero, or the returned pools/brief as an account's lifetime history.
func starSummary(snap *account.Snapshot) (total, totalHint, five, fiveHint string) {
	total = accountValue(snap.Index, "total_gacha_count", "total_gacha_num", "total_count", "total_gacha", "total_num")
	five = accountValue(snap.Index, "total_five_star_count", "total_five_star_num", "five_star_count", "five_star_num")
	totalHint, fiveHint = "官方累计统计", "官方五星统计"
	if total == "—" {
		cards := []account.Object{}
		for _, pool := range snap.StarPools {
			cards = append(cards, accountObjects(pool.Stat["cards"])...)
		}
		total = gachaCardTotal(cards, "total_count")
		totalHint = "已返回卡池合计 · 非终身累计"
		if total == "—" {
			totalHint = "官方未返回可汇总的跃迁次数"
		}
	}
	if five == "—" {
		if _, ok := snap.Brief["items"]; ok {
			five = gachaCardTotal(accountObjects(snap.Brief["items"]), "count")
			if len(accountObjects(snap.Brief["items"])) == 0 {
				five = "0"
			}
			fiveHint = "官方五星汇总 · 非完整历史保证"
		} else {
			fiveHint = "官方未返回五星汇总"
		}
	}
	return
}
func renderStarSummary(snap *account.Snapshot) {
	total, totalHint, five, fiveHint := starSummary(snap)
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(12)).Children(func() {
		gachaOverviewMetric("累计跃迁", total, totalHint, gachaAccent())
		gachaOverviewMetric("五星数量", five, fiveHint, gachaGold())
	})
}
