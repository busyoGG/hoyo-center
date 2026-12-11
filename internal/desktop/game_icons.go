package desktop

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
)

// Functional symbols are vectors, not bundled game artwork. They remain legible offline.
func featureKind(label string) string {
	switch {
	case strings.Contains(label, "快捷方式"):
		return "external"
	case strings.Contains(label, "Wiki") || strings.Contains(label, "词条") || strings.Contains(label, "百科"):
		return "note"
	case strings.Contains(label, "取消"):
		return "refresh"
	case strings.Contains(label, "定时") || strings.Contains(label, "提醒"):
		return "clock"
	case strings.HasPrefix(label, "刷新前瞻"):
		return "refresh"
	case strings.Contains(label, "前瞻") || strings.Contains(label, "直播"):
		return "broadcast"
	case strings.HasPrefix(label, "刷新") || strings.HasPrefix(label, "更新") || strings.HasPrefix(label, "重新同步"):
		return "refresh"
	case strings.HasPrefix(label, "保存"):
		return "save"
	case strings.HasPrefix(label, "计算"):
		return "growth"
	case strings.HasPrefix(label, "读取") || strings.HasPrefix(label, "加载") || strings.HasPrefix(label, "选择已拥有"):
		return "person"
	case strings.Contains(label, "模拟宇宙") || strings.Contains(label, "差分宇宙"):
		return "star"
	case strings.Contains(label, "历战余响") || strings.Contains(label, "周本") || strings.Contains(label, "记忆战场") || strings.Contains(label, "往世乐土") || strings.Contains(label, "超弦空间") || strings.Contains(label, "量子奇点"):
		return "trophy"
	case strings.Contains(label, "委托") || strings.Contains(label, "实训") || strings.Contains(label, "每日活跃") || strings.Contains(label, "派遣"):
		return "note"
	case strings.Contains(label, "刮刮卡"):
		return "ticket"
	case strings.Contains(label, "洞天宝钱"):
		return "coin"
	case strings.Contains(label, "录像店"):
		return "photo"
	case len(label) == 7 && label[4] == '-':
		return "calendar"
	case strings.Contains(label, "截图") || strings.Contains(label, "图片"):
		return "photo"
	case strings.Contains(label, "养成") || strings.Contains(label, "技能") || strings.Contains(label, "行迹"):
		return "growth"
	case strings.Contains(label, "收入") || strings.Contains(label, "月历") || strings.Contains(label, "札记"):
		return "income"
	case strings.Contains(label, "预热") || strings.Contains(label, "着色器"):
		return "shader"
	case strings.Contains(label, "游玩") || strings.Contains(label, "活跃") || strings.Contains(label, "登录") || strings.Contains(label, "时间"):
		return "clock"
	case strings.Contains(label, "成就") || strings.Contains(label, "战绩") || strings.Contains(label, "挑战") || strings.Contains(label, "深渊"):
		return "trophy"
	case strings.Contains(label, "角色") || strings.Contains(label, "居民") || strings.Contains(label, "装甲"):
		return "person"
	case strings.Contains(label, "卡池"):
		return "star"
	case strings.Contains(label, "周期战斗") || strings.Contains(label, "战斗"):
		return "trophy"
	case strings.Contains(label, "活动") || strings.Contains(label, "奖励"):
		return "gift"
	case strings.Contains(label, "武器") || strings.Contains(label, "光锥") || strings.Contains(label, "音擎"):
		return "weapon"
	case strings.Contains(label, "抽") || strings.Contains(label, "祈愿") || strings.Contains(label, "跃迁") || strings.Contains(label, "调频") || strings.Contains(label, "星琼") || strings.Contains(label, "原石") || strings.Contains(label, "菲林"):
		return "star"
	case strings.Contains(label, "树脂") || strings.Contains(label, "开拓力") || strings.Contains(label, "电量") || strings.Contains(label, "体力"):
		return "energy"
	case strings.Contains(label, "票") || strings.Contains(label, "券") || strings.Contains(label, "母带"):
		return "ticket"
	case strings.Contains(label, "摩拉") || strings.Contains(label, "信用点"):
		return "coin"
	case strings.Contains(label, "刷新") || strings.Contains(label, "更新"):
		return "refresh"
	case strings.Contains(label, "保存") || strings.Contains(label, "备份"):
		return "save"
	case strings.Contains(label, "清空") || strings.Contains(label, "删除"):
		return "trash"
	case strings.Contains(label, "概览"):
		return "overview"
	case strings.Contains(label, "便笺") || strings.Contains(label, "任务"):
		return "note"
	default:
		return "item"
	}
}
func drawFeatureIcon(p *ui.Painter, r ui.Rect, kind string, tone style.Color) {
	x, y := r.X+r.W/2, r.Y+r.H/2
	s := r.W / 24
	path := &ui.Path{}
	move := func(a, b float32) { path.MoveTo(x+a*s, y+b*s) }
	line := func(a, b float32) { path.LineTo(x+a*s, y+b*s) }
	circle := func(a, b, rad float32) { path.Circle(x+a*s, y+b*s, rad*s) }
	switch kind {
	case "external":
		move(-2, -8)
		line(-8, -8)
		line(-8, 8)
		line(8, 8)
		line(8, 2)
		move(0, 0)
		line(8, -8)
		move(1, -8)
		line(8, -8)
		line(8, -1)
	case "broadcast":
		move(-8, -5)
		line(4, -5)
		line(4, 5)
		line(-8, 5)
		path.Close()
		move(4, -2)
		line(9, -5)
		line(9, 5)
		line(4, 2)
		move(-5, -9)
		line(-2, -7)
		move(-5, 9)
		line(-2, 7)
	case "star":
		move(0, -9)
		line(2.5, -3)
		line(9, 0)
		line(2.5, 3)
		line(0, 9)
		line(-2.5, 3)
		line(-9, 0)
		line(-2.5, -3)
		path.Close()
	case "energy":
		move(2, -9)
		line(-6, 1)
		line(0, 1)
		line(-2, 9)
		line(7, -2)
		line(1, -2)
		path.Close()
	case "person":
		circle(0, -4, 3)
		move(-7, 8)
		path.CubeTo(x-7*s, y, x+7*s, y, x+7*s, y+8*s)
	case "coin":
		circle(0, 0, 8)
		move(-3, -3)
		line(3, -3)
		line(-3, 3)
		line(3, 3)
	case "ticket":
		move(-9, -6)
		line(9, -6)
		line(9, -2)
		line(6, 0)
		line(9, 2)
		line(9, 6)
		line(-9, 6)
		path.Close()
		move(2, -4)
		line(2, 4)
	case "clock":
		circle(0, 0, 8)
		move(0, -5)
		line(0, 0)
		line(4, 2)
	case "calendar":
		move(-8, -6)
		line(8, -6)
		line(8, 8)
		line(-8, 8)
		path.Close()
		move(-8, -1)
		line(8, -1)
		move(-4, -9)
		line(-4, -4)
		move(4, -9)
		line(4, -4)
		move(-4, 3)
		line(0, 3)
	case "photo":
		move(-9, -7)
		line(9, -7)
		line(9, 7)
		line(-9, 7)
		path.Close()
		circle(4, -3, 1.5)
		move(-8, 5)
		line(-3, 0)
		line(1, 4)
		line(4, 1)
		line(8, 5)
	case "growth":
		move(-8, 8)
		line(-8, 2)
		move(-2, 8)
		line(-2, -2)
		move(4, 8)
		line(4, -6)
		move(-9, -5)
		line(-3, -9)
		line(1, -5)
		line(8, -10)
	case "income":
		move(-9, 8)
		line(-9, -7)
		line(9, -7)
		line(9, 8)
		path.Close()
		move(-5, 4)
		line(-1, 0)
		line(2, 2)
		line(6, -3)
	case "trophy":
		move(-5, -8)
		line(5, -8)
		line(4, 0)
		line(0, 4)
		line(-4, 0)
		path.Close()
		move(-5, -5)
		line(-9, -5)
		line(-8, 0)
		line(-4, 2)
		move(5, -5)
		line(9, -5)
		line(8, 0)
		line(4, 2)
		move(0, 4)
		line(0, 8)
		move(-4, 8)
		line(4, 8)
	case "gift":
		move(-8, -2)
		line(8, -2)
		line(8, 8)
		line(-8, 8)
		path.Close()
		move(-9, -5)
		line(9, -5)
		line(9, -1)
		line(-9, -1)
		path.Close()
		move(0, -5)
		line(0, 8)
		circle(-3, -8, 3)
		circle(3, -8, 3)
	case "shader":
		move(-6, -6)
		line(6, -6)
		line(6, 6)
		line(-6, 6)
		path.Close()
		for _, d := range []float32{-3, 3} {
			move(d, -9)
			line(d, -6)
			move(d, 6)
			line(d, 9)
			move(-9, d)
			line(-6, d)
			move(6, d)
			line(9, d)
		}
	case "weapon":
		move(-7, 8)
		line(7, -8)
		line(8, -3)
		line(-3, 8)
		move(-6, 1)
		line(0, 7)
	case "refresh":
		move(7, -1)
		line(7, -7)
		line(1, -7)
		path.MoveTo(x+7*s, y-3*s).CubeTo(x-1*s, y-12*s, x-12*s, y-2*s, x-5*s, y+6*s)
		move(-7, 1)
		line(-7, 7)
		line(-1, 7)
		path.MoveTo(x-7*s, y+3*s).CubeTo(x+1*s, y+12*s, x+12*s, y+2*s, x+5*s, y-6*s)
	case "save":
		move(-8, -8)
		line(5, -8)
		line(8, -5)
		line(8, 8)
		line(-8, 8)
		path.Close()
		move(-4, -8)
		line(-4, -2)
		line(4, -2)
		line(4, -8)
		move(-4, 8)
		line(-4, 3)
		line(4, 3)
		line(4, 8)
	case "trash":
		move(-7, -5)
		line(7, -5)
		move(-5, -5)
		line(-4, 8)
		line(4, 8)
		line(5, -5)
		move(-3, -8)
		line(3, -8)
		move(-1, -1)
		line(-1, 4)
		move(2, -1)
		line(2, 4)
	case "overview":
		for _, a := range []float32{-7, 2} {
			for _, b := range []float32{-7, 2} {
				move(a, b)
				line(a+5, b)
				line(a+5, b+5)
				line(a, b+5)
				path.Close()
			}
		}
	case "note":
		move(-7, -8)
		line(7, -8)
		line(7, 8)
		line(-7, 8)
		path.Close()
		move(-3, -3)
		line(3, -3)
		move(-3, 1)
		line(3, 1)
		move(-3, 5)
		line(1, 5)
	default:
		move(0, -8)
		line(8, -4)
		line(8, 5)
		line(0, 9)
		line(-8, 5)
		line(-8, -4)
		path.Close()
		move(-8, -4)
		line(0, 0)
		line(8, -4)
		move(0, 0)
		line(0, 9)
	}
	p.StrokePath(path, 1.6*s, tone)
}
func featureIcon(kind string, size float32, tone style.Color) {
	ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) { drawFeatureIcon(p, r, kind, tone) })
}
func featureBadge(label string, size float32) {
	ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(size*.28), style.Background(style.Palette.Accent.Alpha(.10)), style.Align(style.Center), style.Justify(style.Center)).Children(func() { featureIcon(featureKind(label), size*.60, style.Palette.Accent) })
}
func featureButton(label string) ui.Element {
	return ui.Button("").Label(label).Style(style.Gap(8)).Children(func() { featureIcon(featureKind(label), 17, style.Palette.Text); ui.Text(label) })
}
func featureHeading(title, subtitle string) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(13), style.Align(style.Center)).Children(func() {
		featureBadge(title, 46)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(5)).Children(func() {
			ui.Text(title).Style(style.FontSize(24), style.FontWeight(style.Bold))
			if subtitle != "" {
				ui.Text(subtitle).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			}
		})
	})
}
