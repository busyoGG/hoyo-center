package desktop

import (
	"context"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"path/filepath"

	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/busyoGG/hoyo-center/internal/shader"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type shaderPage struct {
	archive, probe  string
	message         string
	progress        shader.Progress
	busy, picking   bool
	confirmEnable   bool
	confirmProfile  string
	cancel          context.CancelFunc
	result          shader.Result
	lastOptions     shader.Options
	published       []shader.Result
	catalogueLoaded bool
	scroll          ui.ScrollState
	advanced        bool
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
	if p.busy || p.picking {
		return
	}
	p.picking = true
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.Window, Title: "选择预热任务输入", Directory: archive})
		a.Update(func() {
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
		a.shaderState(code).message = napDX12PrecompileDisabled
		return
	}
	p := a.shaderState(code)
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
		progress := func(progress shader.Progress) { a.Update(func() { p.progress = progress }) }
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
			p.busy = false
			if err != nil {
				p.message = "缓存不可用：" + err.Error()
			} else {
				p.message = "缓存校验通过 · 尚未启用到游戏"
			}
		})
	}()
}
func (a *App) renderShader(c *ui.Context, code string) bool {
	if a.shaderGame != code {
		return false
	}
	p := a.shaderState(code)
	if a.running && !p.catalogueLoaded {
		a.refreshShaderLibraries(code)
	}
	ui.Column(c).Fill().Padding(24).Gap(12).Children(func() {
		ui.Row(c).FillWidth().Children(func() {
			if featureButton(c, "‹ 返回游戏详情").Radius(14).Clicked() {
				a.shaderGame = ""
			}
		})
		desktopScroll(c, &p.scroll).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(14).Children(func() {
				ui.Text(c, "着色器预热").FontSize(26).Bold()
				if a.shaderPrecompileBlocked(code) {
					ui.Text(c, napDX12PrecompileDisabled).FontSize(13)
				}
				ui.Text(c, "独立任务 · 保留现有缓存路径").FontSize(13).TextColor(c.Theme().TextMuted)
				ui.Column(c).Padding(16).Radius(18).Background(c.Theme().Surface).Gap(10).Children(func() {
					ui.Text(c, "一键预热").FontSize(18).Bold()
					ui.Text(c, "首次使用也无需手动准备归档或工具").FontSize(12).TextColor(c.Theme().TextMuted)
					ui.Text(c, "识别本机资源 → 自动准备工具 → 提取 → 构建 → 验证").FontSize(13).TextColor(c.Theme().TextMuted).Wrap()
					ui.Text(c, "工具仅下载到应用缓存，不安装系统包，不修改游戏文件。构建完成后需单独启用；资源预热不代表所有运行时管线状态已覆盖。").FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
					if ui.PrimaryButton(c, "一键构建并验证").Disabled(a.shaderPrecompileBlocked(code) || p.busy || p.picking).Clicked() {
						a.startShaderBuild(code, true)
					}
					if p.busy {
						ui.Text(c, fmt.Sprintf("%s · %d / %d", p.progress.Phase, p.progress.Done, p.progress.Total)).FontSize(14)
					}
					if p.busy && p.cancel != nil {
						if featureButton(c, "取消任务").Clicked() && p.cancel != nil {
							p.cancel()
						}
					}
					if p.message != "" {
						ui.Text(c, p.message).FontSize(13).Wrap()
					}
				})
				ui.Column(c).Padding(16).Radius(18).Background(c.Theme().Surface).Gap(10).Children(func() {
					ui.Text(c, "已发布库").FontSize(18).Bold()
					ui.Row(c).Gap(8).Children(func() {
						if p.result.State == "ready" {
							if featureButton(c, "检查缓存状态").Disabled(p.busy || p.picking).Clicked() {
								a.checkShader(code)
							}
						}
						if p.result.State == "ready" && shaderBackendActivatable(code, p.result.Identity.Backend) {
							label := "启用到当前方案…"
							if p.confirmEnable {
								label = "确认启用"
							}
							if featureButton(c, label).Disabled(a.shaderPrecompileBlocked(code) || p.busy || p.picking).Clicked() {
								a.enableShader(code)
							}
							if p.confirmEnable && featureButton(c, "暂不启用").Disabled(p.busy).Clicked() {
								p.confirmEnable = false
								p.message = "未更改启动配置"
							}
						}
						if shaderBackendActivatable(code, p.result.Identity.Backend) && featureButton(c, "停用当前方案").Disabled(p.busy || p.picking).Clicked() {
							a.disableShader(code)
						}
					})
					if featureButton(c, "刷新已发布任务").Disabled(p.busy || p.picking).Clicked() {
						a.refreshShaderLibraries(code)
					}
					for _, row := range p.published {
						row := row
						label := fmt.Sprintf("%s · %s · %s", row.Identity.GameVersion, row.Finished.Local().Format("01-02 15:04"), row.Key[:min(12, len(row.Key))])
						if code == "nap" {
							label = row.Identity.Backend + " · " + label
						}
						if featureButton(c, label).Disabled(p.busy || p.picking).Clicked() {
							p.confirmEnable = false
							p.result = row
							p.archive, p.probe = "", ""
							if a.restoreShaderInputs(code) {
								p.message = "已选历史任务 · 已恢复归档与预热工具，尚未检查当前兼容性，未启用"
							}
						}
					}
					if p.result.Directory != "" {
						ui.Text(c, "任务记录："+p.result.Directory).FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
					}
				})
				ui.Column(c).Padding(16).Radius(18).Background(c.Theme().Surface).Gap(10).Children(func() {
					advancedLabel := "高级选项 ›"
					if p.advanced {
						advancedLabel = "高级选项 ‹"
					}
					if featureButton(c, advancedLabel).Disabled(p.busy || p.picking).Clicked() {
						p.advanced = !p.advanced
					}
					if p.advanced {
						ui.Text(c, "仅用于导入外部归档或调试；一键构建无需设置这些路径。").FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
						if code == "nap" {
							ui.Text(c, "DX11：含 backend.json 的资源归档走 compile_pairs.exe，不依赖游玩录制；仅对明确的 DX11 方案启用。D3D12：含 roots.json 的归档走计算 PSO（compile_compute.exe），仅计算库不可启用；含 graphics.json 的归档走图形 PSO（compile_graphics.exe），已覆盖抓取到的管线，未抓取的管线保持未覆盖。").FontSize(13)
						}
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							if featureButton(c, "选择阶段归档…").Disabled(p.busy || p.picking).Clicked() {
								p.confirmEnable = false
								a.pickShaderPath(code, true)
							}
							ui.Text(c, p.archive).FontSize(12)
						})
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							if featureButton(c, "选择预热工具…").Disabled(p.busy || p.picking).Clicked() {
								p.confirmEnable = false
								a.pickShaderPath(code, false)
							}
							ui.Text(c, p.probe).FontSize(12)
						})
						ui.Row(c).Gap(8).Children(func() {
							if ui.PrimaryButton(c, "构建并验证").Disabled(a.shaderPrecompileBlocked(code) || p.busy || p.picking).Clicked() {
								a.startShader(code)
							}
						})
					}
				})
			})
		})
	})
	return true
}
