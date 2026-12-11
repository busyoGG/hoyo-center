package desktop

import (
	"context"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"path/filepath"

	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/busyoGG/hoyo-center/internal/shader"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type shaderPage struct {
	archive, probe   string
	message          string
	progress         shader.Progress
	busy, picking    bool
	confirmEnable    bool
	confirmProfile   string
	cancel           context.CancelFunc
	result           shader.Result
	lastOptions      shader.Options
	published        []shader.Result
	catalogueLoaded  bool
	scroll           *ui.ScrollState
	advanced         bool
	revision         *ui.Signal[int]
	progressRevision *ui.Signal[int]
}

func (p *shaderPage) changed() {
	if p.revision != nil {
		p.revision.Set(p.revision.Peek() + 1)
	}
}
func (p *shaderPage) progressChanged() {
	if p.progressRevision != nil {
		p.progressRevision.Set(p.progressRevision.Peek() + 1)
	}
}

func (a *App) shaderState(code string) *shaderPage {
	if a.shaderPages == nil {
		a.shaderPages = map[string]*shaderPage{}
	}
	p := a.shaderPages[code]
	if p == nil {
		p = &shaderPage{}
		a.shaderPages[code] = p
	}
	return p
}
func (a *App) pickShaderPath(code string, archive bool) {
	p := a.shaderState(code)
	defer p.changed()
	if p.busy || p.picking {
		return
	}
	p.picking = true
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.Window, Title: "选择预热任务输入", Directory: archive})
		a.Update(func() {
			defer p.changed()
			p.picking = false
			if e != nil {
				p.message = e.Error()
			} else if len(paths) > 0 {
				if archive {
					p.archive = paths[0]
				} else {
					p.probe = paths[0]
				}
			}
		})
	}()
}
func (a *App) shaderPrecompileBlocked(code string) bool {
	if code != "nap" {
		return false
	}
	s := launchUIs[a]
	if s == nil {
		return false
	}
	for _, profile := range s.profiles[code] {
		if profile.ID == s.defaults[code] {
			return shader.UsesDX12(profile)
		}
	}
	return false
}

const napDX12PrecompileDisabled = "绝区零当前使用 DX12，已禁用着色器预编译；请在启动设置中关闭 DX12 后使用。"

func (a *App) startShader(code string) { a.startShaderBuild(code, false) }

func (a *App) startShaderBuild(code string, automatic bool) {
	if a.shaderPrecompileBlocked(code) {
		p := a.shaderState(code)
		p.message = napDX12PrecompileDisabled
		p.changed()
		return
	}
	p := a.shaderState(code)
	defer p.changed()
	if p.busy || p.picking {
		return
	}
	s := launchUIs[a]
	if s == nil {
		return
	}
	var profile *launch.Profile
	for _, v := range s.profiles[code] {
		if v.ID == s.defaults[code] {
			v := v
			profile = &v
			break
		}
	}
	if profile == nil || profile.Method.Kind != "compatibility" || profile.Method.Runner != launch.Proton {
		p.message = "请选择 Proton 兼容层方案"
		return
	}
	g := a.game(code)
	if g == nil || g.Version == "" {
		p.message = "未读取到本机游戏版本"
		return
	}
	if !automatic && (p.archive == "" || p.probe == "") {
		p.message = "请先选择阶段归档和预热工具"
		return
	}
	o := shader.Options{Game: code, Archive: p.archive, Probe: p.probe, GameVersion: g.Version, Tool: profile.Method.Tool, CacheRoot: apppaths.Path("shaders"), DataRoot: filepath.Join(apppaths.Data(), "shaders")}
	p.lastOptions = o
	gameDir := g.Dir
	ctx, cancel := context.WithCancel(a.ctx)
	p.cancel = cancel
	p.busy = true
	p.message = "正在核对任务输入"
	p.result = shader.Result{}
	p.confirmEnable = false
	p.progress = shader.Progress{Phase: "准备构建"}
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		defer cancel()
		progress := func(progress shader.Progress) { a.Update(func() { p.progress = progress; p.progressChanged() }) }
		driver, e := shader.DriverIdentity(ctx)
		o.Driver = driver
		if e == nil && automatic {
			inputs, err := shader.PrepareFirstBuild(ctx, shader.FirstBuildOptions{Game: code, GameVersion: o.GameVersion, GameDir: gameDir, Root: apppaths.Path("shaders", "first-build")}, progress)
			e = err
			if e == nil {
				o.Archive, o.Probe = inputs.Archive, inputs.Probe
			}
		}
		var result shader.Result
		if e == nil {
			result, e = shader.Run(ctx, o, progress)
		}
		a.Update(func() {
			defer p.changed()
			p.busy = false
			p.cancel = nil
			p.result = result
			p.lastOptions = o
			if automatic && o.Archive != "" && o.Probe != "" {
				p.archive, p.probe = o.Archive, o.Probe
			}
			if e != nil {
				p.message = e.Error()
			} else {
				p.message = "只读缓存验证通过 · 尚未启用到游戏"
				p.catalogueLoaded = false
			}
		})
	}()
}
func (a *App) refreshShaderLibraries(code string) {
	p := a.shaderState(code)
	defer p.changed()
	if p.busy || p.picking {
		return
	}

	p.catalogueLoaded = true
	p.busy = true
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		rows, err := shader.Published(apppaths.Path("shaders"), code)
		a.Update(func() {
			defer p.changed()
			p.busy = false
			if err != nil {
				p.message = err.Error()
			} else {
				p.published = rows
				p.message = fmt.Sprintf("找到 %d 个已发布任务 · 使用前需检查当前兼容性", len(rows))
			}
		})
	}()
}
func (a *App) checkShader(code string) {
	p := a.shaderState(code)
	defer p.changed()
	if p.busy || p.picking || p.result.State != "ready" {
		return
	}
	options := p.lastOptions
	options.Game = code
	options.Archive = p.archive
	options.Probe = p.probe
	if !a.restoreShaderInputs(code) {
		return
	}
	options.Archive, options.Probe = p.archive, p.probe
	state := launchUIs[a]
	if state == nil {
		p.message = "无法读取当前启动方案"
		return
	}
	found := false
	for _, profile := range state.profiles[code] {
		if profile.ID == state.defaults[code] && profile.Method.Kind == "compatibility" && profile.Method.Runner == launch.Proton {
			options.Tool = profile.Method.Tool
			found = true
			break
		}
	}
	if !found {
		p.message = "当前默认方案不支持此预热库"
		return
	}
	game := a.game(code)
	if game == nil || game.Version == "" {
		p.message = "未读取到当前游戏版本"
		return
	}
	options.GameVersion = game.Version
	directory := p.result.Directory
	p.busy = true
	p.message = "正在核对当前驱动、工具与缓存文件"
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		_, err := shader.CheckCurrent(a.ctx, directory, options)
		a.Update(func() {
			defer p.changed()
			p.busy = false
			if err != nil {
				p.message = "缓存不可用：" + err.Error()
			} else {
				p.message = "缓存校验通过 · 尚未启用到游戏"
			}
		})
	}()
}
func (a *App) renderShader(code string) bool {
	if a.shaderGame != code {
		return false
	}
	p := a.shaderState(code)
	revision := ui.NewSignal(0)
	progressRevision := ui.NewSignal(0)
	p.revision, p.progressRevision = revision, progressRevision
	ui.OnCleanup(func() {
		if p.revision == revision {
			p.revision = nil
		}
		if p.progressRevision == progressRevision {
			p.progressRevision = nil
		}
	})
	if a.running && !p.catalogueLoaded {
		a.refreshShaderLibraries(code)
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24), style.Gap(12)).Children(func() {
		ui.Row().Style(style.Width(style.Fill)).Children(func() {
			featureButton("‹ 返回游戏详情").Style(style.Radius(14)).OnClick(func() {
				a.shaderGame = ""
				a.routeChanged()
			})
		})
		desktopScroll(&p.scroll).Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
				ui.Text("着色器预热").Style(style.FontSize(26), style.FontWeight(style.Bold))
				ui.Dynamic(func() {
					_ = revision.Get()
					ui.Text(a.shaderActivationStatus(code)).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
				})
				if a.shaderPrecompileBlocked(code) {
					ui.Text(napDX12PrecompileDisabled).Style(style.FontSize(13))
				}
				ui.Text("独立任务 · 保留现有缓存路径").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
				ui.Dynamic(func() {
					_ = revision.Get()
					ui.Column().Style(style.Padding(16), style.Radius(18), style.Background(style.Palette.Surface), style.Gap(10)).Children(func() {
						ui.Text("一键预热").Style(style.FontSize(18), style.FontWeight(style.Bold))
						ui.Text("首次使用也无需手动准备归档或工具").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						ui.Text("识别本机资源 → 自动准备工具 → 提取 → 构建 → 验证").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
						ui.Text("工具仅下载到应用缓存，不安装系统包，不修改游戏文件。构建完成后需单独启用；资源预热不代表所有运行时管线状态已覆盖。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						ui.PrimaryButton("一键构建并验证").Disabled(a.shaderPrecompileBlocked(code) || p.busy || p.picking).OnClick(func() {
							a.startShaderBuild(code, true)
						})
						if p.busy {
							ui.Text(func() string {
								_ = progressRevision.Get()
								return fmt.Sprintf("%s · %d / %d", p.progress.Phase, p.progress.Done, p.progress.Total)
							}).Style(style.FontSize(14))
						}
						if p.busy && p.cancel != nil {
							featureButton("取消任务").OnClick(func() {
								if p.cancel != nil {
									p.cancel()
								}
							})
						}
						if p.message != "" {
							ui.Text(p.message).Style(style.FontSize(13))
						}
					})
				})
				ui.Dynamic(func() {
					_ = revision.Get()
					ui.Column().Style(style.Padding(16), style.Radius(18), style.Background(style.Palette.Surface), style.Gap(10)).Children(func() {
						ui.Text("已发布库").Style(style.FontSize(18), style.FontWeight(style.Bold))
						ui.Row().Style(style.Gap(8)).Children(func() {
							if p.result.State == "ready" {
								featureButton("检查缓存状态").Disabled(p.busy || p.picking).OnClick(func() {
									a.checkShader(code)
								})
							}
							if p.result.State == "ready" && shaderBackendActivatable(code, p.result.Identity.Backend) {
								label := "启用到当前方案…"
								if p.confirmEnable {
									label = "确认启用"
								}
								featureButton(label).Disabled(a.shaderPrecompileBlocked(code) || p.busy || p.picking).OnClick(func() {
									a.enableShader(code)
								})
								if p.confirmEnable {
									featureButton("暂不启用").Disabled(p.busy).OnClick(func() { p.confirmEnable = false; p.message = "未更改启动配置"; p.changed() })
								}
							}
							if shaderBackendActivatable(code, p.result.Identity.Backend) {
								featureButton("停用当前方案").Disabled(p.busy || p.picking).OnClick(func() { a.disableShader(code) })
							}
						})
						featureButton("刷新已发布任务").Disabled(p.busy || p.picking).OnClick(func() {
							a.refreshShaderLibraries(code)
						})
						for _, row := range p.published {
							row := row
							label := fmt.Sprintf("%s · %s · %s", row.Identity.GameVersion, row.Finished.Local().Format("01-02 15:04"), row.Key[:min(12, len(row.Key))])
							if code == "nap" {
								label = row.Identity.Backend + " · " + label
							}
							featureButton(label).Disabled(p.busy || p.picking).OnClick(func() {
								p.confirmEnable = false
								p.result = row
								p.archive, p.probe = "", ""
								if a.restoreShaderInputs(code) {
									p.message = "已选历史任务 · 已恢复归档与预热工具，尚未检查当前兼容性，未启用"
								}
								p.changed()
							})
						}
						if p.result.Directory != "" {
							ui.Text("任务记录："+p.result.Directory).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						}
					})
				})
				ui.Dynamic(func() {
					_ = revision.Get()
					ui.Column().Style(style.Padding(16), style.Radius(18), style.Background(style.Palette.Surface), style.Gap(10)).Children(func() {
						advancedLabel := "高级选项 ›"
						if p.advanced {
							advancedLabel = "高级选项 ‹"
						}
						featureButton(advancedLabel).Disabled(p.busy || p.picking).OnClick(func() {
							p.advanced = !p.advanced
							p.changed()
						})
						if p.advanced {
							ui.Text("仅用于导入外部归档或调试；一键构建无需设置这些路径。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
							if code == "nap" {
								ui.Text("DX11：含 backend.json 的资源归档走 compile_pairs.exe，不依赖游玩录制；仅对明确的 DX11 方案启用。D3D12：含 roots.json 的归档走计算 PSO（compile_compute.exe），仅计算库不可启用；含 graphics.json 的归档走图形 PSO（compile_graphics.exe），已覆盖抓取到的管线，未抓取的管线保持未覆盖。").Style(style.FontSize(13))
							}
							ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
								featureButton("选择阶段归档…").Disabled(p.busy || p.picking).OnClick(func() {
									p.confirmEnable = false
									a.pickShaderPath(code, true)
								})
								ui.Text(p.archive).Style(style.FontSize(12))
							})
							ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
								featureButton("选择预热工具…").Disabled(p.busy || p.picking).OnClick(func() {
									p.confirmEnable = false
									a.pickShaderPath(code, false)
								})
								ui.Text(p.probe).Style(style.FontSize(12))
							})
							ui.Row().Style(style.Gap(8)).Children(func() {
								ui.PrimaryButton("构建并验证").Disabled(a.shaderPrecompileBlocked(code) || p.busy || p.picking).OnClick(func() {
									a.startShader(code)
								})
							})
						}
					})
				})
			})
		})
	})
	return true
}
