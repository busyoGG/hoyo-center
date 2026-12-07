package desktop

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// View renders the native shell. It never starts work simply by being rendered,
// allowing screenshot tests to use fixture state without touching real data.
func (a *App) View(c *ui.Context) {
	if a.maintenance || a.restartRequired {
		ui.Column(c).Fill().Padding(30).Gap(16).Children(func() {
			ui.Text(c, "备份恢复维护").FontSize(26).Bold()
			message := "正在恢复，请勿关闭应用…"
			if a.restartRequired {
				message = "恢复已完成。请完全退出并重新打开 Hoyo Center。"
			}
			ui.Text(c, message).Wrap()
			if a.restartRequired && ui.Button(c, "退出应用").Clicked() {
				a.exitSafely()
			}
		})
		return
	}
	dark, color := a.colors(c)
	if a.pages == nil {
		a.pages = make(map[string]*page)
	}
	ui.Row(c).Fill().AlignItems(ui.Stretch).Gap(0).Background(color(0x1c2a40)).Children(func() {
		ui.Column(c).Width(220).Shrink(0).Padding(20).Gap(12).Gradient(color(0x111b2b), color(0x1c2a40), 90).Children(func() {
			ui.Row(c).Gap(12).Children(func() {
				ui.Image(c, picture("app/miyoushe.png")).Size(44, 44).Radius(14)
				ui.Text(c, "HOYO CENTER").FontSize(14).Bold()
			})
			ui.Text(c, "你的游戏，随时就绪").FontSize(12).TextColor(color(0x92a6bb)).MarginBottom(20)
			for _, g := range a.Games {
				g := g
				selected := g.Code == a.SelectedCode
				bg := color(0x162234)
				if selected {
					bg = color(0x22374a)
				}
				row := ui.ButtonBase(c.Key(g.Code)).FillWidth().Padding(12).Radius(20).Background(bg).Label("选择" + g.Name).AccessSelected(selected).OnClick(func() { a.SelectGame(g.Code) })
				if selected && !dark {
					row.Border(1, ui.Hex("#69baa9"))
				}
				row.Children(func() {
					ui.Row(c).FillWidth().Gap(12).Children(func() {
						if image := picture("games/" + g.Code + "-icon.jpg"); image != nil {
							ui.Image(c, image).Size(40, 40).Radius(14).Fit(ui.Cover).Shrink(0)
						}
						ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
							ui.Text(c, g.Name).FontSize(14)
							ui.Text(c, versionLabel(g.Version)).FontSize(11).TextColor(color(0x92a6bb))
							if a.page(g.Code).Busy {
								ui.Text(c, "运行中").FontSize(11).TextColor(color(0x79e2cf))
							}
						})
					})
				})
			}
			ui.Spacer(c)
			if a.AddSidebar != nil {
				a.AddSidebar(c)
			}
			a.appearanceControl(c, dark, color)
		})
		ui.Superellipse(c, 48).Grow(1).MinWidth(0).Margin(12, 12, 12, 0).Background(color(0x0c1220)).Border(1, color(0x30405a).Alpha(.4)).Children(func() {
			replaced := false
			if a.RenderPage != nil {
				replaced = a.RenderPage(c, a.SelectedCode)
			}
			if !replaced {
				a.gamePage(c, color)
			}
		})
	})
	if a.exitConfirm {
		ui.Modal(c, &a.exitConfirm, func() {
			ui.Column(c).MaxWidth(520).Padding(20).Gap(16).Children(func() {
				ui.Text(c, "任务仍在执行").FontSize(22).Bold()
				ui.Text(c, "退出将中断后台任务，保留已下载资源和安装恢复记录。关闭窗口则继续后台运行。请确认是否退出。")
				if a.exiting {
					ui.Text(c, "正在安全保存任务，完成后退出…")
				}
				ui.Row(c).Gap(12).Children(func() {
					ui.Button(c, "继续后台运行").Disabled(a.exiting).OnClick(func() { a.exitConfirm = false })
					ui.Button(c, "退出并中断任务").Disabled(a.exiting).OnClick(a.exitSafely)
				})
			})
		})
	}
}
func (a *App) appearanceControl(c *ui.Context, dark bool, color func(uint32) ui.Color) {
	// Popup state belongs to the control, rather than global game page state.
	button := ui.ButtonBase(c.Key("appearance")).Size(40, 40).Radius(20).Background(color(0x30405a)).Label("外观设置")
	origin := button.Bounds()
	c.RevealTheme(dark, origin.X+origin.W/2, origin.Y+origin.H/2, 900*time.Millisecond)
	open := ui.Local(button, "open", func() bool { return false })
	button.OnClick(func() { *open = !*open }).Children(func() {
		ui.Box(c).Fill().Center().Children(func() { themeGlyph(c, !dark, color(0xe5edf7)) })
		if a.theme.Mode == "auto" {
			ui.Text(c, "A").FontSize(10).Bold().Absolute().Top(-1).Right(-1).Padding(1, 4).Radius(8).Background(color(0x22374a))
		}
	})
	ui.PopoverBase(c, button, open, func(panel ui.Element) {
		panel.Width(180).Padding(8).Gap(4).Radius(20).Background(color(0x162234)).Border(1, color(0x263243)).Shadow(0, 4, 16, 0, ui.RGBA(0, 0, 0, .2))
		// A growing native popup respects reduced-motion preferences.
		panel.AttachedOrigin().Transition(ui.ElementTransition{Duration: 180 * time.Millisecond, Enter: &ui.Motion{Scale: 0.92, Y: 8, Flip: true}})
		panel.Children(func() {
			for _, choice := range []struct{ mode, label string }{{"light", "浅色"}, {"dark", "深色"}, {"auto", "自动"}} {
				choice := choice
				bg := ui.Transparent
				if a.theme.Mode == choice.mode {
					bg = color(0x22374a)
				}
				ui.Button(c, choice.label).FillWidth().Padding(12).Radius(14).Background(bg).OnClick(func() { a.setAppearance(choice.mode); *open = false })
			}
		})
	})
}
func (a *App) gamePage(c *ui.Context, color func(uint32) ui.Color) {
	code := a.SelectedCode
	p := a.page(code)
	g := a.game(code)
	desktopScroll(c.Key("game/"+code), &p.Scroll).Fill().Padding(24, 24, 32, 24).Gap(20).Children(func() {
		if a.startupError != "" {
			ui.Text(c, a.startupError).Padding(16).Radius(16).Background(color(0x343045))
		}
		title := "欢迎使用"
		if g != nil {
			title = g.Name
		}
		image := picture("games/" + code + "-banner.jpg")
		ui.Superellipse(c.Key("banner"), 24).Label("游戏横幅").Radius(24, 24, 0, 0).FillWidth().Height(318).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
			p.ClipPath(ui.RoundedSuperellipse(r, [4]float32{24, 24, 0, 0}).Path(), func() {
				if image != nil {
					p.Image(image, r, ui.Cover)
				}
				p.FillGradient(ui.Rect{X: r.X, Y: r.Y + r.H - 198, W: r.W, H: 198}, ui.LinearGradient{From: color(0x0c1220).Alpha(0), To: color(0x0c1220), Angle: 180}, 0)
			})
		}).Children(func() { ui.Text(c, title).FontSize(30).Bold().Absolute().Bottom(16).Left(16).Right(16) })
		if a.AddGameActions != nil {
			ui.Column(c.Key("game-actions/" + code)).Gap(12).Children(func() { a.AddGameActions(c, code) })
		}
		if g != nil {
			ui.Text(c, "当前安装版本  "+versionLabel(g.Version)).FontSize(13).TextColor(color(0x92a6bb))
			ui.Text(c, "安装目录  "+nonempty(g.Dir, "尚未配置")).FontSize(12).TextColor(color(0x92a6bb))
		}
		// Keep update and predownload above repair / installation controls.
		ui.Row(c).AlignItems(ui.Stretch).Gap(16).Children(func() { a.updateCard(c, code, false, color); a.updateCard(c, code, true, color) })
		if p.Confirm == "apply" || p.Confirm == "predownload" {
			op := p.Confirm
			message, label := a.updateConfirmation(p)
			if op == "predownload" {
				message = "准备完成。确认开始预下载？仅保存缓存，可能占用较多磁盘空间，不会影响当前游戏。"
				label = "确认预下载"
			}
			a.confirmCard(c, code, op, message, label, color)
		}
		if p.Busy {
			a.progressCard(c, p, color)
			c.After(time.Second)
		}
		if p.Completion != "" {
			ui.Column(c).Padding(20).Radius(20).Background(color(0x173b34)).Gap(8).Children(func() {
				ui.Text(c, p.Completion).FontSize(20).Bold().TextColor(color(0x79e2cf))
				ui.Text(c, "任务已结束，无需继续等待。提示保留到开始下一项操作。").FontSize(13)
			})
		}
		ui.Button(c.Key("availability"), "重新检查更新").FillWidth().Height(40).Disabled(!a.can(code, "availability")).Padding(8, 18).Radius(14).Background(color(0x162234)).TextColor(color(0x92a6bb)).OnClick(func() { a.start(code, "availability", "") })
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Stretch).Gap(16).Children(func() {
			a.repairCard(c, code, color)
			a.installCard(c, code, color)
		})
		if a.writing() {
			ui.Text(c, "任务在后台继续，可切换游戏、检查版本；为避免缓存冲突，请等待当前任务完成后开始另一项下载。").FontSize(12).TextColor(color(0x92a6bb))
		}
		ui.Text(c, nonempty(p.Status, "请选择游戏，查看更新与预下载状态。")).Role(ui.RoleStatus).Padding(16).Radius(20).Background(color(0x162234)).FontSize(13)
		ui.Text(c, "预下载只缓存资源，不安装游戏。关闭窗口后任务继续，缓存不会清除。").FontSize(12).TextColor(color(0x92a6bb))
	})
}
func (a *App) action(c *ui.Context, code, op, label string, color ui.Color) ui.Element {
	return ui.Button(c.Key(op), label).Disabled(!a.can(code, op)).Padding(12, 20).Radius(18).Background(color).TextColor(ui.Hex("#0c1724"))
}
func (a *App) updateCard(c *ui.Context, code string, pre bool, color func(uint32) ui.Color) {
	p := a.page(code)
	v := p.Release
	accent, bg, border := uint32(0x79e2cf), uint32(0x172e34), uint32(0x2b615d)
	op := "check"
	tag := "立即体验 / 正式版本"
	note := "下载并安装 · 会更新游戏文件与版本"
	if pre {
		v = p.Predownload
		accent = 0xb6a0ff
		bg = 0x231e37
		border = 0x514276
		op = "precheck"
		tag = "仅缓存资源 / 不安装"
		note = "只存入缓存 · 不安装 · 不改变当前版本"
	}
	title, reason, version := "等待检查", "检查完成后显示是否可下载。", "—"
	if p.Querying {
		title = "正在检查版本…"
	}
	if g := a.game(code); g == nil || g.Error != "" {
		title = "未安装或未配置"
		reason = "请先选择已有游戏目录，或在下方预览全新安装。"
	}
	if v != nil {
		title = v.Title
		reason = v.Reason
		version = nonempty(v.Version, "—")
	}
	ui.Column(c.Key(op+"-card")).Grow(1).Basis(0).MinWidth(0).Padding(20).Radius(24).Background(color(bg)).Border(1, color(border)).Gap(10).Children(func() {
		ui.Text(c, tag).FontSize(12).TextColor(color(accent))
		ui.Text(c, categoryTitle(pre)).FontSize(22).Bold()
		ui.Text(c, title).FontSize(16).TextColor(color(accent))
		ui.Text(c, "目标版本  "+version).FontSize(13)
		ui.Text(c, reason).MinHeight(40).FontSize(13).TextColor(color(0xc0cad9))
		ui.Text(c, note).FontSize(12).TextColor(color(0x9aabba))
		label := "准备安装更新"
		if pre {
			label = "准备预下载"
		} else if v != nil && yes(v.CacheComplete) {
			label = "准备从缓存安装"
		}
		a.action(c, code, op, label, swatch(true, accent)).Disabled(!a.can(code, op) || p.Confirm != "").OnClick(func() { a.start(code, op, "") })
	})
}
func (a *App) updateConfirmation(p *page) (string, string) {
	if p.Release != nil && p.Release.CacheComplete != nil {
		if *p.Release.CacheComplete {
			return "资源已缓存。确认从缓存安装更新？安装时仍会校验，损坏资源才补下载。请先退出游戏。", "确认从缓存安装"
		}
		return "资源未缓存完整。确认补下载缺失资源并安装更新？已有缓存会复用，请先退出游戏。", "确认下载并安装"
	}
	return "缓存状态尚未确认。确认安装更新？会先复用缓存，必要时补下载。请先退出游戏。", "确认安装（缓存待核对）"
}
func (a *App) confirmCard(c *ui.Context, code, op, message, label string, color func(uint32) ui.Color) {
	ui.Column(c.Key("confirm/" + op)).Padding(20).Radius(20).Background(color(0x343045)).Gap(12).Children(func() {
		ui.Text(c, message).FontSize(13)
		ui.Row(c).Gap(12).Children(func() {
			a.action(c, code, op, label, swatch(true, 0x79e2cf)).OnClick(func() { a.start(code, op, "") })
			ui.Button(c, "取消").OnClick(func() { a.page(code).Confirm = "" })
		})
	})
}
func (a *App) progressCard(c *ui.Context, s *page, color func(uint32) ui.Color) {
	ui.Column(c).Padding(20).Radius(20).Background(color(0x162234)).Gap(12).Children(func() {
		ui.Text(c, "后台任务进度").Bold()
		fraction := float64(0)
		label := "正在获取资源清单…"
		if s.Progress != nil {
			v := s.Progress.visible()
			fraction = v.fraction()
			label = v.label(time.Now())
		}
		ui.Progress(c, fraction).Height(12)
		ui.Text(c, label).FontSize(13).TextColor(color(0xc0cad9))
		ui.Text(c, "下载按资源大小统计；网速只统计本次网络传输，缓存复用不计入网速。").FontSize(12).TextColor(color(0x92a6bb))
	})
}
func (a *App) repairCard(c *ui.Context, code string, color func(uint32) ui.Color) {
	p := a.page(code)
	ui.Column(c.Key("repair")).Grow(1).Basis(300).MinWidth(280).Padding(20).Radius(20).Background(color(0x162234)).Gap(12).Children(func() {
		ui.Text(c, "修复游戏").FontSize(18).Bold()
		ui.Text(c, "检查当前已安装版本；仅修复缺失或损坏的官方文件，不升级游戏，不删除截图、配置等额外文件。请先退出游戏。").FontSize(13)
		a.action(c, code, "repair-check", "检查游戏文件", swatch(true, 0x79e2cf)).OnClick(func() { a.start(code, "repair-check", "") })
		if p.RepairSummary != "" {
			ui.Text(c, p.RepairSummary).FontSize(13)
		}
		if p.RepairReady {
			a.action(c, code, "repair-apply", "准备修复…", swatch(true, 0x79e2cf)).OnClick(func() { p.Confirm = "repair-apply" })
		}
		if p.Confirm == "repair-apply" {
			a.confirmCard(c, code, "repair-apply", "确认按上方检查结果修复？优先使用缓存，仅补下载缺失资源；不会修改游戏版本。请先退出游戏。", "确认修复", color)
		}
	})
}
func (a *App) installCard(c *ui.Context, code string, color func(uint32) ui.Color) {
	p := a.page(code)
	ui.Column(c.Key("install")).Grow(1).Basis(300).MinWidth(280).Padding(20).Radius(20).Background(color(0x172e34)).Gap(12).Children(func() {
		ui.Text(c, "全新安装 / 恢复安装").FontSize(18).Bold()
		ui.Text(c, fmt.Sprintf("选择已有游戏目录或新安装的父目录。检测到游戏则直接接入，否则预览安装到其下的“%s”；预览不会下载，确认后才安装。", officialDirectory(code))).FontSize(13)
		if g := a.game(code); g != nil && g.InstallSupport != nil {
			ui.Text(c, g.InstallSupport.Title+"："+g.InstallSupport.Reason).FontSize(13)
		}
		ui.Row(c).Gap(12).Wrap().Children(func() {
			ui.Button(c, "选择安装位置").Disabled(!a.canPath(code)).Padding(12, 20).Radius(18).OnClick(func() { a.choosePath(code) })
			a.action(c, code, "install-status", "检查安装恢复状态", swatch(true, 0x92a6bb)).OnClick(func() { a.start(code, "install-status", "") })
		})
		if p.Reading {
			ui.Text(c, "正在读取安装预览 / 恢复状态…").FontSize(13)
		}
		if p.Plan != nil {
			ui.Text(c, p.Plan.summary()).FontSize(13)
			ui.Row(c).Gap(12).Wrap().Children(func() {
				a.action(c, code, "install-apply", "确认此计划…", swatch(true, 0x79e2cf)).OnClick(func() { p.Confirm = "install-apply" })
				a.action(c, code, "install-retry", "显式重试原计划…", swatch(true, 0x92a6bb)).OnClick(func() { p.Confirm = "install-retry" })
			})
		}
		if p.InstallState != "" {
			ui.Text(c, "安装阶段："+installStateLabel(p.InstallState)).FontSize(13)
		}
		if p.Confirm == "install-apply" || p.Confirm == "install-retry" {
			a.confirmCard(c, code, p.Confirm, "请核对上方版本、目标路径、全部音频及每个存储位置的空间。确认按此计划安装 / 重试？服务会重新校验空间；失败保留缓存，不自动重试。", "确认执行原计划", color)
		}
	})
}
