package desktop

import (
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/ui"
)

// This is an explicitly local, descriptive rating, not a percentile or a
// prediction. Only completed, positive high-rarity intervals are sampled.
type gachaLuck struct {
	samples, skipped int
	total            int
	pity             int
}

func (s *gachaLuck) add(n int, known bool) {
	if !known || n <= 0 || n > s.pity {
		s.skipped++
		return
	}
	s.samples++
	s.total += n
}
func (s gachaLuck) average() float64 {
	if s.samples == 0 {
		return 0
	}
	return float64(s.total) / float64(s.samples)
}
func (s gachaLuck) tier() int {
	if s.samples < 3 || s.pity <= 0 {
		return -1
	}
	for i, limit := range []int{40, 60, 75, 88} {
		if int64(s.total)*100 <= int64(s.samples)*int64(s.pity)*int64(limit) {
			return i
		}
	}
	return 4
}
func gachaLuckFromRecords(rows []account.Object, key string, pity int, genshin bool) gachaLuck {
	s := gachaLuck{pity: pity}
	for _, r := range rows {
		if genshin && r["interval_complete"] != true {
			s.skipped++
			continue
		}
		n, ok := gachaCount(r, key)
		s.add(n, ok)
	}
	return s
}

var gachaLuckTitles = []string{"天选欧皇", "欧气满满", "欧非均衡", "小小非酋", "至尊非酋"}
var gachaLuckGrades = []string{"S+", "S", "A", "B", "C"}
var gachaLuckHints = []string{"金色时刻，来得比想象更早。", "这份手气，值得收藏。", "有惊喜，也有耐心的等待。", "这份记录，耐心比惊喜多一些。", "每一次闪耀，都等了好久。"}

func gachaLuckTone(i int, dark bool) ui.Color {
	light := []string{"#99600F", "#197E6D", "#346FAD", "#7C55AC", "#B15335"}
	night := []string{"#F1C778", "#79DEC4", "#89B8F0", "#C0A1EC", "#F1A187"}
	if i < 0 {
		if dark {
			return ui.Hex("#9BACBF")
		}
		return ui.Hex("#596D82")
	}
	if dark {
		return ui.Hex(night[i])
	}
	return ui.Hex(light[i])
}
func renderGachaLuck(c *ui.Context, s gachaLuck, rarity string) {
	tier := s.tier()
	if s.pity == 0 {
		ui.Column(c).FillWidth().Gap(7).Padding(16, 18).Radius(20).Background(c.Theme().Surface).Children(func() {
			ui.Text(c, "欧非评定 · 暂不适用").FontSize(14).Bold()
			ui.Text(c, "新手卡池规则与常规卡池不同，暂不套用常规欧非分档。").FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
		})
		return
	}
	tone := gachaLuckTone(tier, c.Theme().Dark)
	title, grade, hint := "等待好运档案", "—", "至少 3 次有效出货间隔后再评定，避免一发定欧非。"
	if tier >= 0 {
		title, grade, hint = gachaLuckTitles[tier], gachaLuckGrades[tier], gachaLuckHints[tier]
	}
	ui.Column(c).FillWidth().Gap(12).Padding(16, 18).Radius(20).Background(tone.Alpha(.07)).Border(1, tone.Alpha(.23)).Children(func() {
		ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "欧非评定").FontSize(14).Bold()
			ui.Spacer(c)
			gachaBadge(c, fmt.Sprintf("%d 次有效出货", s.samples), tone)
		})
		ui.Row(c).FillWidth().Wrap().Gap(14).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(60, 60).Shrink(0).Radius(18).Background(tone.Alpha(.14)).Border(1, tone.Alpha(.3)).Center().Children(func() { ui.Text(c, grade).FontSize(27).Bold().TextColor(tone) })
			ui.Column(c).Grow(1).MinWidth(150).Gap(5).Children(func() {
				ui.Text(c, title).FontSize(23).Bold().TextColor(tone)
				ui.Text(c, hint).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
			})
			if s.samples > 0 {
				ui.Column(c).Gap(4).Children(func() {
					ui.Text(c, fmt.Sprintf("%.1f 抽", s.average())).FontSize(24).Bold().TextColor(tone)
					ui.Text(c, "平均出"+rarity+"间隔").FontSize(10).TextColor(c.Theme().TextMuted)
				})
			}
		})
		ui.Row(c).FillWidth().Gap(5).Children(func() {
			for i := 0; i < 5; i++ {
				color := gachaLuckTone(i, c.Theme().Dark)
				alpha := float32(.14)
				if i == tier {
					alpha = .9
				}
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(5).Children(func() {
					ui.Box(c).FillWidth().Height(4).Radius(2).Background(color.Alpha(alpha))
					textColor := c.Theme().TextMuted
					if i == tier {
						textColor = color
					}
					ui.Text(c, gachaLuckGrades[i]).FontSize(10).TextColor(textColor)
				})
			}
		})
		detail := fmt.Sprintf("仅当前卡池 · 平均间隔 / %d 抽保底分档：≤40%% / ≤60%% / ≤75%% / ≤88%% / >88%%。", s.pity)
		ui.Text(c, detail).FontSize(10).TextColor(c.Theme().TextMuted).Wrap()
		note := "娱乐评定，非官方排名，不预测下次结果；不计当前垫抽。"
		if s.skipped > 0 {
			note += fmt.Sprintf("已排除 %d 条起始不完整或无效记录。", s.skipped)
		}
		ui.Text(c, note).FontSize(10).TextColor(c.Theme().TextMuted).Wrap()
	})
}
