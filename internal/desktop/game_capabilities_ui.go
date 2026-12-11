package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/account"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func characterListLabel(code string) string {
	switch code {
	case "hyg":
		return "居民信息"
	case "bh3":
		return "女武神信息"
	}
	return "角色信息"
}
func (a *App) renderResidentDetail(ch account.CharacterItem) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
		a.profileArtwork(ch.Icon, ch.Name, 90)
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Text(ch.Name).Style(s.FontSize(24), s.FontWeight(s.Bold))
			ui.Text("居民 · 官方图鉴数据").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
	})
	renderProfilePairs(ch.Properties)
	ui.Text("居民列表展示官方名称与好感等级；仅显示该玩法实际提供的信息。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
}
func (a *App) renderGameCapabilities(code string) {
	game := account.Game(code)
	ui.Text(game.Name+" · 账号功能").Style(s.FontSize(23), s.FontWeight(s.Bold))
	ui.Text("只展示已核实的官方数据；各游戏玩法不同，不强行复制不适用的功能。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	ui.Row().Style(s.Wrap(true), s.Gap(10)).Children(func() {
		ui.Button("账号概览 ›").OnClick(func() {
			a.closeAccount()
			a.SelectGame(code)
		})
		ui.Button(characterListLabel(code) + " ›").OnClick(func() {
			a.openCharacters(code)
		})
		if len(account.BattleModes(game.Biz)) > 0 {
			ui.Button("战绩 · 配队 ›").OnClick(func() { a.openChronicle(code) })
		}
	})
	messages := []string{}
	if !game.Gacha {
		messages = append(messages, "抽卡记录／欧非评定：尚未核实可用的官方记录来源，不显示空统计或套用其他游戏规则。")
	}
	if !game.Calendar {
		messages = append(messages, "卡池／活动日历及奖励：尚未核实可用的官方日历接口，因此不生成对应到期提醒。")
	}
	if !game.Notes {
		messages = append(messages, "实时便笺：尚未核实可用来源，不展示虚构体力或日常进度。")
	}
	for _, msg := range messages {
		ui.Column().Style(s.Width(s.Fill), s.Padding(16), s.Radius(16), s.Background(s.Palette.Surface)).Children(func() { ui.Text(msg).Style(s.FontSize(13)) })
	}
	ui.Text("游玩记录、启动设置、截图查看不依赖米游社接口，仍可正常使用。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
}

func characterViewLabel(code string) string {
	if code == "hyg" {
		return "查看居民 ›"
	}
	return "查看角色 ›"
}

func officialCommunityURL(code string) string {
	switch code {
	case "bh3":
		return "https://act.mihoyo.com/app/mihoyo-bh3-game-record/index.html"
	case "hyg":
		return "https://act.mihoyo.com/app/hyg-game-record/index.html"
	}
	return "https://bbs.mihoyo.com/zzz/"
}

func characterBackLabel(code string) string {
	if code == "hyg" {
		return "‹ 返回居民列表"
	}
	if code == "bh3" {
		return "‹ 返回女武神列表"
	}
	return "‹ 返回角色列表"
}
