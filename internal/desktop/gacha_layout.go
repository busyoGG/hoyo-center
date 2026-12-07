package desktop

import (
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/ui"
)

// Shared visual language; game-specific statistics remain with each adapter.
func gachaOverview(c *ui.Context, totalLabel, total, higherLabel, higher, source string) {
	ui.Row(c).FillWidth().Wrap().Gap(12).Children(func() {
		gachaOverviewMetric(c, totalLabel, total, source, gachaAccent(c))
		gachaOverviewMetric(c, higherLabel, higher, "高稀有度记录", gachaGold(c))
	})
}
func gachaGold(c *ui.Context) ui.Color {
	if c.Theme().Dark {
		return ui.Hex("#E6BC79")
	}
	return ui.Hex("#98631D")
}
func gachaOverviewMetric(c *ui.Context, label, value, hint string, tone ui.Color) {
	ui.Column(c).Grow(1).Basis(0).MinWidth(160).Gap(8).Padding(16, 18).Radius(20).Background(c.Theme().Surface).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			featureIcon(c, featureKind(label), 18, tone)
			ui.Text(c, label).FontSize(12).TextColor(c.Theme().TextMuted)
		})
		ui.Text(c, value).FontSize(30).Bold().TextColor(tone)
		ui.Text(c, hint).FontSize(10).TextColor(c.Theme().TextMuted)
	})
}
func gachaPanel(c *ui.Context, children func()) {
	ui.Column(c).FillWidth().Gap(16).Padding(20).Radius(24).Background(c.Theme().Surface).Children(children)
}
func gachaPanelTitle(c *ui.Context, title, subtitle, badge string) {
	ui.Row(c).FillWidth().Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
		featureBadge(c, title, 34)
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, title).FontSize(18).Bold()
			ui.Text(c, subtitle).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
		})
		gachaBadge(c, badge, gachaGold(c))
	})
}
func gachaPoolTabs(c *ui.Context, selected *string, keys, labels []string) {
	ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
		for i, key := range keys {
			if ui.Button(c, labels[i]).Padding(9, 14).Radius(14).Selected(*selected == key).Clicked() {
				*selected = key
			}
		}
	})
}
func gachaCountLegend(c *ui.Context, label string) {
	ui.Row(c).Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(c.Theme().TextMuted)
		for _, v := range []struct {
			n     int
			label string
		}{{1, "1–39"}, {40, "40–64"}, {65, "65–79"}, {80, "80+"}} {
			gachaBadge(c, v.label, gachaTone(v.n, c.Theme().Dark))
		}
	})
}
func gachaEmpty(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(13).TextColor(c.Theme().TextMuted).Padding(12, 0).Wrap()
}

// Progress is separate from completed high-rarity history in every game.
func gachaCurrentProgress(c *ui.Context, counts []string, source string) {
	ui.Column(c).FillWidth().Gap(9).Children(func() {
		ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "当前进度").FontSize(15).Bold()
			ui.Text(c, source).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
		})
		if len(counts) == 0 {
			gachaEmpty(c, "暂无当前进度")
			return
		}
		ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
			for i, count := range counts {
				label := "当前记录进度"
				if len(counts) > 1 {
					label = fmt.Sprintf("进度 %d", i+1)
				}
				gachaBadge(c, label+" "+count+" 抽", gachaAccent(c))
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
