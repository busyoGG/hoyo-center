package desktop

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// View renders the native shell. It never starts work simply by being rendered,
// allowing screenshot tests to use fixture state without touching real data.
func (a *App) View() {
	if a.maintenance || a.restartRequired {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			a.windowDragBar()
			ui.Column().Style(style.Width(style.Fill), style.Grow(1), style.Padding(30), style.Gap(16)).Children(func() {
				ui.Text("备份恢复维护").Style(style.FontSize(26), style.FontWeight(style.Bold))
				message := "正在恢复，请勿关闭应用…"
				if a.restartRequired {
					message = "恢复已完成。请完全退出并重新打开 Hoyo Center。"
				}
				ui.Text(message).Style(style.Width(style.Fill))
				if a.restartRequired {
					ui.Button("退出应用").OnClick(a.exitSafely)
				}
			})
		})
		return
	}
	dark, color := a.colors()
	a.appearanceContext = ui.Current()
	if a.appearanceRevision == nil {
		a.appearanceRevision = ui.NewSignal(0)
	}
	if a.pageRevision == nil {
		a.pageRevision = ui.NewSignal(0)
	}
	if a.routeRevision == nil {
		a.routeRevision = ui.NewSignal(0)
	}
	if a.pages == nil {
		a.pages = make(map[string]*page)
	}
	if a.selectedSignal == nil {
		a.selectedSignal = ui.NewSignal(a.SelectedCode)
	}
	selectedSignal := a.selectedSignal
	if a.gamesRevision == nil {
		a.gamesRevision = ui.NewSignal(0)
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		a.windowDragBar()
		ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Align(style.Stretch), style.Gap(0), style.Background(a.themeColor(0x1c2a40))).Children(func() {
			ui.Column().Style(style.Width(220), style.NoShrink(true), style.Padding(20), style.Gap(12), a.sidebarGradient()).Children(func() {
				ui.Row().Style(style.Gap(12)).Children(func() {
					ui.Image(picture("app/miyoushe.png")).Style(style.Width(44), style.Height(44), style.Radius(14))
					ui.Text("HOYO CENTER").Style(style.FontSize(14), style.FontWeight(style.Bold))
				})
				ui.Text("你的游戏，随时就绪").Style(style.FontSize(12), style.TextColor(a.themeColor(0x92a6bb)), style.Margin(0, 0, 20, 0))
				ui.Dynamic(func() {
					_ = a.gamesRevision.Get()
					for _, g := range a.Games {
						g := g
						ui.Dynamic(func() {
							selected := selectedSignal.Get() == g.Code
							bg := a.themeColor(0x162234)
							if selected {
								bg = a.themeColor(0x22374a)
							}
							row := ui.ButtonBase().Key(g.Code).Style(style.Width(style.Fill), style.Padding(12), style.Radius(20), style.Background(bg)).Label("选择" + g.Name).AccessSelected(selected).OnClick(func() { a.SelectGame(g.Code) })
							if selected && !dark {
								row.Style(style.BorderWidth(1), style.BorderColor(style.Hex("#69baa9")))
							}
							row.Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
									if image := picture("games/" + g.Code + "-icon.jpg"); image != nil {
										ui.Image(image).Fit(ui.Cover).Style(style.Width(40), style.Height(40), style.Radius(14))
									}
									ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(5)).Children(func() {
										ui.Text(g.Name).Style(style.FontSize(14))
										ui.Text(versionLabel(g.Version)).Style(style.FontSize(11), style.TextColor(a.themeColor(0x92a6bb)))
										if a.page(g.Code).Busy {
											ui.Text("运行中").Style(style.FontSize(11), style.TextColor(color(0x79e2cf)))
										}
									})
								})
							})
						})
					}
				})
				ui.Spacer()
				if a.AddSidebar != nil {
					a.AddSidebar()
				}
				a.appearanceControl(dark, color)
			})
			ui.Box().Style(style.Grow(1), style.MinWidth(0), style.Margin(12, 12, 12, 0), style.Background(a.themeColor(0x0c1220)), style.BorderWidth(1), style.BorderColor(func() style.Color { _ = a.appearanceRevision.Get(); return a.swatchColor(0x30405a).Alpha(.4) }), style.Radius(28), style.Overflow(style.Clip)).Children(func() {
				ui.Dynamic(func() {
					_ = a.routeRevision.Get()
					_ = selectedSignal.Get()
					replaced := false
					if a.RenderPage != nil {
						replaced = a.RenderPage(a.SelectedCode)
					}
					if !replaced {
						a.gamePage(color)
					}
				})
			})
		})
	})
	if a.backupOpenSignal == nil {
		a.backupOpenSignal = ui.NewSignal(false)
	}
	ui.Show(func() bool { return a.backupOpenSignal.Get() }, func() { a.renderBackup() })
	if a.exitSignal == nil {
		a.exitSignal = ui.NewSignal(a.exitConfirm)
	}
	exitProgress := a.exitProgressSignal()
	ui.Dialog(a.exitSignal, func(panel ui.Element) {
		panel.Style(style.MaxWidth(520), style.Padding(20), style.Gap(16), style.Radius(20), style.Background(style.Palette.Surface)).Children(func() {
			ui.Text("任务仍在执行").Style(style.FontSize(22), style.FontWeight(style.Bold))
			ui.Text("退出将中断后台任务，保留已下载资源和安装恢复记录。关闭窗口则继续后台运行。请确认是否退出。")
			ui.Show(exitProgress.Get, func() { ui.Text("正在安全保存任务，完成后退出…") })
			ui.Row().Style(style.Gap(12)).Children(func() {
				ui.Button("继续后台运行").Disabled(exitProgress.Get).OnClick(func() { a.exitConfirm = false; a.exitSignal.Set(false) })
				ui.Button("退出并中断任务").Disabled(exitProgress.Get).OnClick(a.exitSafely)
			})
		})
	})
}

// windowDragBar reserves room for the window controls while leaving the rest
// of the strip draggable and responsive to a double-click.
func (a *App) windowDragBar() {
	bar := ui.Current().TitleBar()
	ui.Row().Key("window-drag").Label("窗口拖动区域").DragWindow().Style(
		style.Width(style.Fill), style.NoShrink(true), style.Background(a.themeColor(0x1c2a40)),
		style.Dynamic(func() style.Attr { return style.Height(max(bar.Get().Height, 32)) }),
	).Children(func() {
		ui.Box().Style(style.Width(220), style.Height(style.Fill), style.NoShrink(true), a.sidebarGradient())
	})
}

func (a *App) sidebarGradient() style.Attr {
	if a.appearanceRevision == nil {
		a.appearanceRevision = ui.NewSignal(0)
	}
	return style.Dynamic(func() style.Attr {
		_ = a.appearanceRevision.Get()
		return ui.GradientFill(ui.LinearGradient{From: a.swatchColor(0x111b2b), To: a.swatchColor(0x1c2a40), Angle: 90})
	})
}

// animateAppearance captures both appearances once and composites them for
// 900 ms, beginning at the appearance button's actual window position.
func (a *App) animateAppearance(animate bool, change func()) {
	if a.appearanceContext == nil {
		change()
		return
	}
	button := a.appearanceButton.Bounds()
	duration := time.Duration(0)
	if animate && button.W > 0 && button.H > 0 {
		duration = 900 * time.Millisecond
	}
	a.appearanceContext.RevealTheme(button.X+button.W/2, button.Y+button.H/2, duration, func() {
		change()
		a.colors()
	})
}

func (a *App) revealAppearance(mode string) {
	if mode != "dark" && mode != "light" && mode != "auto" {
		return
	}
	selected := a.theme.Mode
	if a.appearanceTarget != "" {
		selected = a.appearanceTarget
	}
	if mode == selected {
		return
	}
	systemDark := a.systemDark
	if a.systemDarkPending {
		systemDark = a.systemDarkTarget
	}
	dark := mode == "dark" || mode == "auto" && systemDark
	a.appearanceTarget = mode
	a.animateAppearance(a.appearanceDark() != dark, func() {
		a.setAppearance(mode)
		if a.appearanceTarget == mode {
			a.appearanceTarget = ""
		}
	})
}

func (a *App) systemAppearanceChanged(dark bool) {
	target := a.systemDark
	if a.systemDarkPending {
		target = a.systemDarkTarget
	}
	if target == dark {
		return
	}
	a.systemDarkTarget, a.systemDarkPending = dark, true
	change := func() {
		a.systemDark = dark
		if a.systemDarkTarget == dark {
			a.systemDarkPending = false
		}
		if a.appearanceRevision != nil {
			a.appearanceRevision.Set(a.appearanceRevision.Peek() + 1)
		}
		if a.Window != nil {
			a.Window.Invalidate()
		}
	}
	if a.theme.Mode == "auto" {
		a.animateAppearance(a.systemDark != dark, change)
	} else {
		change()
	}
}

func (a *App) appearanceControl(dark bool, color func(uint32) style.Color) {
	button := ui.ButtonBase().Key("appearance").Style(style.Width(40), style.Height(40), style.Radius(20), style.Background(a.themeColor(0x30405a))).Label("外观设置")
	a.appearanceButton = button
	open := ui.NewSignal(false)
	button.OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		ui.Dynamic(func() {
			if a.appearanceRevision != nil {
				_ = a.appearanceRevision.Get()
			}
			dark, color := a.swatches()
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() { themeGlyph(!dark, color(0xe5edf7)) })
			ui.Show(func() bool { return a.theme.Mode == "auto" }, func() {
				ui.Text("A").Style(style.FontSize(10), style.FontWeight(style.Bold), style.Position(style.Absolute), style.Top(-1), style.Right(-1), style.Padding(1, 4), style.Radius(8), style.Background(color(0x22374a)))
			})
		})
	})
	ui.PopoverBase(button, open, func(panel ui.Element) {
		panel.Style(style.Width(180), style.Padding(8), style.Gap(4), style.Radius(20), style.Background(a.themeColor(0x162234)), style.BorderWidth(1), style.BorderColor(func() style.Color { _ = a.appearanceRevision.Get(); return a.swatchColor(0x263243) })).Children(func() {
			ui.Dynamic(func() {
				if a.appearanceRevision != nil {
					_ = a.appearanceRevision.Get()
				}
				_, color := a.swatches()
				for _, choice := range []struct{ mode, label string }{{"light", "浅色"}, {"dark", "深色"}, {"auto", "自动"}} {
					choice := choice
					bg := func() style.Color {
						if a.theme.Mode == choice.mode {
							return color(0x22374a)
						}
						return style.Transparent
					}
					ui.Button(choice.label).Style(style.Width(style.Fill), style.Padding(12), style.Radius(14), style.Background(bg)).OnClick(func() { open.Set(false); a.revealAppearance(choice.mode) })
				}
			})
		})
	})
}

func (a *App) gamePage(color func(uint32) style.Color) {
	code := a.SelectedCode
	p := a.page(code)
	g := a.game(code)
	if a.pageRevision == nil {
		a.pageRevision = ui.NewSignal(0)
	}
	pageRevision := a.pageRevision
	desktopScroll(&p.Scroll).Key("game-detail-scroll/"+code).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24, 24, 32, 24), style.Gap(20)).Children(func() {
		ui.Show(func() bool { _ = pageRevision.Get(); return a.startupError != "" }, func() {
			ui.Text(func() string { _ = pageRevision.Get(); return a.startupError }).Style(style.Padding(16), style.Radius(16), style.Background(color(0x343045)))
		})
		title := "欢迎使用"
		if g != nil {
			title = g.Name
		}
		image := picture("games/" + code + "-banner.jpg")
		ui.Box().Key("banner").Label("游戏横幅").Style(style.Width(style.Fill), style.Height(318), style.NoShrink(true), style.Radius(24, 24, 0, 0)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.ClipPath(superellipsePath(r, [4]float32{24, 24, 0, 0}), func() {
				if image != nil {
					p.Image(image, r, ui.Cover)
				}
				p.FillGradient(ui.Rect{X: r.X, Y: r.Y + r.H - 198, W: r.W, H: 198}, ui.LinearGradient{From: color(0x0c1220).Alpha(0), To: color(0x0c1220), Angle: 180}, 0)
			})
		}).Children(func() {
			ui.Text(title).Style(style.FontSize(30), style.FontWeight(style.Bold), style.Position(style.Absolute), style.Bottom(16), style.Left(16), style.Right(16))
		})
		if a.AddGameActions != nil {
			ui.Column().Key("game-actions/" + code).Style(style.Gap(12)).Children(func() { a.AddGameActions(code) })
		}
		if g != nil {
			ui.Text(func() string {
				_ = pageRevision.Get()
				return "当前安装版本  " + versionLabel(g.Version)
			}).Style(style.FontSize(13), style.TextColor(a.themeColor(0x92a6bb)))
			ui.Text(func() string {
				_ = pageRevision.Get()
				return "安装目录  " + nonempty(g.Dir, "尚未配置")
			}).Style(style.FontSize(12), style.TextColor(a.themeColor(0x92a6bb)))
		}
		// Keep update and predownload above repair / installation controls.
		ui.Row().Style(style.Align(style.Stretch), style.Gap(16)).Children(func() { a.updateCard(code, false, color); a.updateCard(code, true, color) })
		ui.Show(func() bool { _ = pageRevision.Get(); return p.Confirm == "apply" || p.Confirm == "predownload" }, func() {
			op := p.Confirm
			message, label := a.updateConfirmation(p)
			if op == "predownload" {
				message = "准备完成。确认开始预下载？仅保存缓存，可能占用较多磁盘空间，不会影响当前游戏。"
				label = "确认预下载"
			}
			a.confirmCard(code, op, message, label, color)
		})
		ui.Show(func() bool { _ = pageRevision.Get(); return p.Busy }, func() { a.progressCard(p, color) })
		ui.Show(func() bool { _ = pageRevision.Get(); return p.Completion != "" }, func() {
			ui.Column().Style(style.Padding(20), style.Radius(20), style.Background(color(0x173b34)), style.Gap(8)).Children(func() {
				ui.Text(func() string { _ = pageRevision.Get(); return p.Completion }).Style(style.FontSize(20), style.FontWeight(style.Bold), style.TextColor(color(0x79e2cf)))
				ui.Text("任务已结束，无需继续等待。提示保留到开始下一项操作。").Style(style.FontSize(13))
			})
		})
		ui.Button("重新检查更新").Key("availability").Style(style.Width(style.Fill), style.Height(40), style.Padding(8, 18), style.Radius(14), style.Background(a.themeColor(0x162234)), style.TextColor(a.themeColor(0x92a6bb))).Disabled(func() bool { _ = a.pageRevision.Get(); return !a.can(code, "availability") }).OnClick(func() { a.start(code, "availability", "") })
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Stretch), style.Gap(16)).Children(func() {
			a.repairCard(code, color)
			a.installCard(code, color)
		})
		ui.Show(func() bool { _ = pageRevision.Get(); return a.writing() }, func() {
			ui.Text("任务在后台继续，可切换游戏、检查版本；为避免缓存冲突，请等待当前任务完成后开始另一项下载。").Style(style.FontSize(12), style.TextColor(a.themeColor(0x92a6bb)))
		})
		ui.Text(func() string {
			_ = pageRevision.Get()
			return nonempty(p.Status, "请选择游戏，查看更新与预下载状态。")
		}).Role(ui.RoleStatus).Style(style.Padding(16), style.Radius(20), style.Background(a.themeColor(0x162234)), style.FontSize(13))
		ui.Text("预下载只缓存资源，不安装游戏。关闭窗口后任务继续，缓存不会清除。").Style(style.FontSize(12), style.TextColor(a.themeColor(0x92a6bb)))
	})
}
func (a *App) action(code, op, label string, color style.Color) ui.Element {
	state := launchUIs[a]
	if state != nil && state.viewSignals[code] == nil {
		state.viewSignals[code] = ui.NewSignal(0)
	}
	return ui.Button(label).Key(op).Disabled(func() bool {
		_ = a.pageRevision.Get()
		if state != nil {
			_ = state.viewSignals[code].Get()
		}
		return !a.can(code, op)
	}).Style(style.Padding(12, 20), style.Radius(18), style.Background(color), style.TextColor(style.Hex("#0c1724")))
}
func (a *App) updateCard(code string, pre bool, color func(uint32) style.Color) {
	if a.pageRevision == nil {
		a.pageRevision = ui.NewSignal(0)
	}
	ui.Dynamic(func() {
		_ = a.pageRevision.Get()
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
		ui.Column().Key(op+"-card").Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(20), style.Radius(24), style.Background(func() style.Color {
			if a.appearanceRevision != nil {
				_ = a.appearanceRevision.Get()
			}
			return color(bg)
		}), style.BorderWidth(1), style.BorderColor(func() style.Color {
			if a.appearanceRevision != nil {
				_ = a.appearanceRevision.Get()
			}
			return color(border)
		}), style.Gap(10)).Children(func() {
			ui.Text(tag).Style(style.FontSize(12), style.TextColor(func() style.Color {
				if a.appearanceRevision != nil {
					_ = a.appearanceRevision.Get()
				}
				return color(accent)
			}))
			ui.Text(categoryTitle(pre)).Style(style.FontSize(22), style.FontWeight(style.Bold))
			ui.Text(title).Style(style.FontSize(16), style.TextColor(func() style.Color {
				if a.appearanceRevision != nil {
					_ = a.appearanceRevision.Get()
				}
				return color(accent)
			}))
			ui.Text("目标版本  " + version).Style(style.FontSize(13))
			ui.Text(reason).Style(style.MinHeight(40), style.FontSize(13), style.TextColor(a.themeColor(0xc0cad9)))
			ui.Text(note).Style(style.FontSize(12), style.TextColor(a.themeColor(0x9aabba)))
			label := "准备安装更新"
			if pre {
				label = "准备预下载"
			} else if v != nil && yes(v.CacheComplete) {
				label = "准备从缓存安装"
			}
			a.action(code, op, label, swatch(true, accent)).Disabled(!a.can(code, op) || p.Confirm != "").OnClick(func() { a.start(code, op, "") })
		})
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
func (a *App) confirmCard(code, op, message, label string, color func(uint32) style.Color) {
	if a.pageRevision == nil {
		a.pageRevision = ui.NewSignal(0)
	}
	ui.Dynamic(func() {
		_ = a.pageRevision.Get()
		ui.Column().Key("confirm/"+op).Style(style.Padding(20), style.Radius(20), style.Background(color(0x343045)), style.Gap(12)).Children(func() {
			ui.Text(message).Style(style.FontSize(13))
			ui.Row().Style(style.Gap(12)).Children(func() {
				a.action(code, op, label, swatch(true, 0x79e2cf)).OnClick(func() { a.start(code, op, "") })
				ui.Button("取消").OnClick(func() { a.page(code).Confirm = ""; a.RefreshPage() })
			})
		})
	})
}
func (a *App) progressCard(s *page, color func(uint32) style.Color) {
	ui.Column().Style(style.Padding(20), style.Radius(20), style.Background(a.themeColor(0x162234)), style.Gap(12)).Children(func() {
		ui.Text("后台任务进度").Style(style.FontWeight(style.Bold))
		fraction := float64(0)
		label := "正在获取资源清单…"
		if s.Progress != nil {
			v := s.Progress.visible()
			fraction = v.fraction()
			label = v.label(time.Now())
		}
		ui.ProgressBar(fraction).Style(style.Height(12))
		ui.Text(label).Style(style.FontSize(13), style.TextColor(a.themeColor(0xc0cad9)))
		ui.Text("下载按资源大小统计；网速只统计本次网络传输，缓存复用不计入网速。").Style(style.FontSize(12), style.TextColor(a.themeColor(0x92a6bb)))
	})
}
func (a *App) repairCard(code string, color func(uint32) style.Color) {
	p := a.page(code)
	ui.Column().Key("repair").Style(style.Grow(1), style.Basis(300), style.MinWidth(280), style.Padding(20), style.Radius(20), style.Background(a.themeColor(0x162234)), style.Gap(12)).Children(func() {
		ui.Text("修复游戏").Style(style.FontSize(18), style.FontWeight(style.Bold))
		ui.Text("检查当前已安装版本；仅修复缺失或损坏的官方文件，不升级游戏，不删除截图、配置等额外文件。请先退出游戏。").Style(style.FontSize(13))
		a.action(code, "repair-check", "检查游戏文件", swatch(true, 0x79e2cf)).OnClick(func() { a.start(code, "repair-check", "") })
		ui.Show(func() bool { _ = a.pageRevision.Get(); return p.RepairSummary != "" }, func() {
			ui.Text(func() string { _ = a.pageRevision.Get(); return p.RepairSummary }).Style(style.FontSize(13))
		})
		ui.Show(func() bool { _ = a.pageRevision.Get(); return p.RepairReady }, func() {
			a.action(code, "repair-apply", "准备修复…", swatch(true, 0x79e2cf)).OnClick(func() { p.Confirm = "repair-apply"; a.RefreshPage() })
		})
		ui.Show(func() bool { _ = a.pageRevision.Get(); return p.Confirm == "repair-apply" }, func() {
			a.confirmCard(code, "repair-apply", "确认按上方检查结果修复？优先使用缓存，仅补下载缺失资源；不会修改游戏版本。请先退出游戏。", "确认修复", color)
		})
	})
}
func (a *App) installCard(code string, color func(uint32) style.Color) {
	p := a.page(code)
	ui.Column().Key("install").Style(style.Grow(1), style.Basis(300), style.MinWidth(280), style.Padding(20), style.Radius(20), style.Background(a.themeColor(0x172e34)), style.Gap(12)).Children(func() {
		ui.Text("全新安装 / 恢复安装").Style(style.FontSize(18), style.FontWeight(style.Bold))
		ui.Textf("选择已有游戏目录或新安装的父目录。检测到游戏则直接接入，否则预览安装到其下的“%s”；预览不会下载，确认后才安装。", officialDirectory(code)).Style(style.FontSize(13))
		ui.Show(func() bool {
			_ = a.pageRevision.Get()
			g := a.game(code)
			return g != nil && g.InstallSupport != nil
		}, func() {
			g := a.game(code)
			ui.Text(g.InstallSupport.Title + "：" + g.InstallSupport.Reason).Style(style.FontSize(13))
		})
		ui.Row().Style(style.Gap(12), style.Wrap(true)).Children(func() {
			ui.Button("选择安装位置").Disabled(func() bool { _ = a.pageRevision.Get(); return !a.canPath(code) }).Style(style.Padding(12, 20), style.Radius(18)).OnClick(func() { a.choosePath(code) })
			a.action(code, "install-status", "检查安装恢复状态", swatch(true, 0x92a6bb)).OnClick(func() { a.start(code, "install-status", "") })
		})
		ui.Show(func() bool { _ = a.pageRevision.Get(); return p.Reading }, func() {
			ui.Text("正在读取安装预览 / 恢复状态…").Style(style.FontSize(13))
		})
		ui.Show(func() bool { _ = a.pageRevision.Get(); return p.Plan != nil }, func() {
			if p.Plan == nil {
				return
			}
			ui.Text(func() string {
				_ = a.pageRevision.Get()
				if p.Plan == nil {
					return ""
				}
				return p.Plan.summary()
			}).Style(style.FontSize(13))
			ui.Row().Style(style.Gap(12), style.Wrap(true)).Children(func() {
				a.action(code, "install-apply", "确认此计划…", swatch(true, 0x79e2cf)).OnClick(func() { p.Confirm = "install-apply"; a.RefreshPage() })
				a.action(code, "install-retry", "显式重试原计划…", swatch(true, 0x92a6bb)).OnClick(func() { p.Confirm = "install-retry"; a.RefreshPage() })
			})
		})
		ui.Show(func() bool { _ = a.pageRevision.Get(); return p.InstallState != "" }, func() {
			ui.Text(func() string { _ = a.pageRevision.Get(); return "安装阶段：" + installStateLabel(p.InstallState) }).Style(style.FontSize(13))
		})
		ui.Show(func() bool {
			_ = a.pageRevision.Get()
			return p.Confirm == "install-apply" || p.Confirm == "install-retry"
		}, func() {
			a.confirmCard(code, p.Confirm, "请核对上方版本、目标路径、全部音频及每个存储位置的空间。确认按此计划安装 / 重试？服务会重新校验空间；失败保留缓存，不自动重试。", "确认执行原计划", color)
		})
	})
}
