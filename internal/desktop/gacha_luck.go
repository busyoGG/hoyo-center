package desktop

import (
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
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

func gachaLuckTone(i int, _ bool) style.Color {
	light := []string{"#99600F", "#197E6D", "#346FAD", "#7C55AC", "#B15335", "#596D82"}
	night := []string{"#F1C778", "#79DEC4", "#89B8F0", "#C0A1EC", "#F1A187", "#9BACBF"}
	if i < 0 {
		i = len(light) - 1
	}
	return style.LightDark(style.Hex(light[i]), style.Hex(night[i]))
}
func renderGachaLuck(s gachaLuck, rarity string) {
	c := ui.Current()
	tier := s.tier()
	if s.pity == 0 {
		ui.Column().Style(style.Width(style.Fill), style.Gap(7), style.Padding(16, 18), style.Radius(20), style.Background(style.Palette.Surface)).Children(func() {
			ui.Text("欧非评定 · 暂不适用").Style(style.FontSize(14), style.FontWeight(style.Bold))
			ui.Text("新手卡池规则与常规卡池不同，暂不套用常规欧非分档。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		})
		return
	}
	tone := gachaLuckTone(tier, c.Theme().Dark)
	title, grade, hint := "等待好运档案", "—", "至少 3 次有效出货间隔后再评定，避免一发定欧非。"
	if tier >= 0 {
		title, grade, hint = gachaLuckTitles[tier], gachaLuckGrades[tier], gachaLuckHints[tier]
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(12), style.Padding(16, 18), style.Radius(20), style.Background(tone.Alpha(.07)), style.BorderWidth(1), style.BorderColor(tone.Alpha(.23))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text("欧非评定").Style(style.FontSize(14), style.FontWeight(style.Bold))
			ui.Spacer()
			gachaBadge(fmt.Sprintf("%d 次有效出货", s.samples), tone)
		})
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(14), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(60), style.Height(60), style.NoShrink(true), style.Radius(18), style.Background(tone.Alpha(.14)), style.BorderWidth(1), style.BorderColor(tone.Alpha(.3)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Text(grade).Style(style.FontSize(27), style.FontWeight(style.Bold), style.TextColor(tone))
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(150), style.Gap(5)).Children(func() {
				ui.Text(title).Style(style.FontSize(23), style.FontWeight(style.Bold), style.TextColor(tone))
				ui.Text(hint).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			})
			if s.samples > 0 {
				ui.Column().Style(style.Gap(4)).Children(func() {
					ui.Textf("%.1f 抽", s.average()).Style(style.FontSize(24), style.FontWeight(style.Bold), style.TextColor(tone))
					ui.Text("平均出"+rarity+"间隔").Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
				})
			}
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(5)).Children(func() {
			for i := 0; i < 5; i++ {
				color := gachaLuckTone(i, c.Theme().Dark)
				alpha := float32(.14)
				if i == tier {
					alpha = .9
				}
				ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(5)).Children(func() {
					ui.Box().Style(style.Width(style.Fill), style.Height(4), style.Radius(2), style.Background(color.Alpha(alpha)))
					textColor := style.Palette.TextMuted
					if i == tier {
						textColor = color
					}
					ui.Text(gachaLuckGrades[i]).Style(style.FontSize(10), style.TextColor(textColor))
				})
			}
		})
		detail := fmt.Sprintf("仅当前卡池 · 平均间隔 / %d 抽保底分档：≤40%% / ≤60%% / ≤75%% / ≤88%% / >88%%。", s.pity)
		ui.Text(detail).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
		note := "娱乐评定，非官方排名，不预测下次结果；不计当前垫抽。"
		if s.skipped > 0 {
			note += fmt.Sprintf("已排除 %d 条起始不完整或无效记录。", s.skipped)
		}
		ui.Text(note).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
	})
}
