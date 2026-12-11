package desktop

import (
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/account"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Shared visual language; game-specific statistics remain with each adapter.
func gachaOverview(totalLabel, total, higherLabel, higher, source string) {
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(12)).Children(func() {
		gachaOverviewMetric(totalLabel, total, source, gachaAccent())
		gachaOverviewMetric(higherLabel, higher, "高稀有度记录", gachaGold())
	})
}
func gachaGold() s.Color {
	return s.LightDark(s.Hex("#98631D"), s.Hex("#E6BC79"))
}
func gachaOverviewMetric(label, value, hint string, tone s.Color) {
	ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(160), s.Gap(8), s.Padding(16, 18), s.Radius(20), s.Background(s.Palette.Surface)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			featureIcon(featureKind(label), 18, tone)
			ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
		ui.Text(value).Style(s.FontSize(30), s.FontWeight(s.Bold), s.TextColor(tone))
		ui.Text(hint).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
	})
}
func gachaPanel(children func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(16), s.Padding(20), s.Radius(24), s.Background(s.Palette.Surface)).Children(children)
}
func gachaPanelTitle(title, subtitle, badge string) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true), s.Align(s.Center)).Children(func() {
		featureBadge(title, 34)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text(title).Style(s.FontSize(18), s.FontWeight(s.Bold))
			ui.Text(subtitle).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
		gachaBadge(badge, gachaGold())
	})
}
func gachaPoolTabs(g *accountGameUI, keys, labels []string) {
	selected := g.poolSelection()
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
		for i, key := range keys {
			ui.Button(labels[i]).Style(s.Padding(9, 14), s.Radius(14)).Selected(func() bool { return selected.Get() == key }).OnClick(func() {
				g.setPool(key)
			})
		}
	})
}
func gachaCountLegend(label string) {
	ui.Row().Style(s.Gap(10), s.Wrap(true), s.Align(s.Center)).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		for _, v := range []struct {
			n     int
			label string
		}{{1, "1–39"}, {40, "40–64"}, {65, "65–79"}, {80, "80+"}} {
			gachaBadge(v.label, gachaTone(v.n, false))
		}
	})
}
func gachaEmpty(text string) {
	ui.Text(text).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.Padding(12, 0))
}

// Progress is separate from completed high-rarity history in every game.
func gachaCurrentProgress(counts []string, source string) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text("当前进度").Style(s.FontSize(15), s.FontWeight(s.Bold))
			ui.Text(source).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
		if len(counts) == 0 {
			gachaEmpty("暂无当前进度")
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(8)).Children(func() {
			for i, count := range counts {
				label := "当前记录进度"
				if len(counts) > 1 {
					label = fmt.Sprintf("进度 %d", i+1)
				}
				gachaBadge(label+" "+count+" 抽", gachaAccent())
			}
		})
	})
}

// Only sum counts that are explicitly present on every returned official card.
func gachaCardTotal(cards []account.Object, key string) string {
	if len(cards) == 0 {
		return "—"
	}
	total := 0
	for _, card := range cards {
		n, ok := gachaCount(card, key)
		if !ok {
			return "—"
		}
		total += n
	}
	return fmt.Sprint(total)
}
