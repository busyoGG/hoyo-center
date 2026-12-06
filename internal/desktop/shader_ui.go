package desktop

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/busyoGG/hoyo-center/internal/shader"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type shaderPage struct {
	archive, probe string
	message        string
	progress       shader.Progress
	busy, picking  bool
	confirmEnable  bool
	confirmProfile string
	cancel         context.CancelFunc
	result         shader.Result
	lastOptions    shader.Options
	published      []shader.Result
	scroll         ui.ScrollState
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

func (a *App) startShader(code string) {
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
	if p.archive == "" || p.probe == "" {
		p.message = "请先选择阶段归档和预热工具"
		return
	}
	cache, e := os.UserCacheDir()
	if e != nil {
		p.message = e.Error()
		return
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, _ := os.UserHomeDir()
		data = filepath.Join(home, ".local/share")
	}
	o := shader.Options{Game: code, Archive: p.archive, Probe: p.probe, GameVersion: g.Version, Tool: profile.Method.Tool, CacheRoot: filepath.Join(cache, "hoyo_center/shaders"), DataRoot: filepath.Join(data, "hoyo-center/shaders")}
	p.lastOptions = o
	ctx, cancel := context.WithCancel(a.ctx)
	p.cancel = cancel
	p.busy = true
	p.message = "正在核对任务输入"
	p.result = shader.Result{}
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		defer cancel()
		driver, e := shader.DriverIdentity(ctx)
		o.Driver = driver
		var result shader.Result
		if e == nil {
			result, e = shader.Run(ctx, o, func(progress shader.Progress) { a.Update(func() { p.progress = progress }) })
		}
		a.Update(func() {
			p.busy = false
			p.cancel = nil
			p.result = result
			if e != nil {
				p.message = e.Error()
			} else {
				p.message = "只读缓存验证通过 · 尚未启用到游戏"
			}
		})
	}()
}
func (a *App) refreshShaderLibraries(code string) {
	p := a.shaderState(code)
	if p.busy || p.picking {
		return
	}
	root, err := os.UserCacheDir()
	if err != nil {
		p.message = err.Error()
		return
	}
	p.busy = true
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		rows, err := shader.Published(filepath.Join(root, "hoyo_center/shaders"), code)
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
	if options.Archive == "" || options.Probe == "" {
		p.message = "请先选择对应归档与预热工具，以核对当前身份"
		return
	}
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
	ui.Column(c).Fill().Padding(24).Gap(12).Children(func() {
		ui.Row(c).FillWidth().Children(func() {
			if ui.Button(c, "‹ 返回游戏详情").Radius(14).Clicked() {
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
					ui.Text(c, "当前为实验任务：需要已提取的 DXBC 与阶段归档，不代表全游戏管线覆盖。").FontSize(13)
					if code == "nap" {
						ui.Text(c, "DX11：含 backend.json 的资源归档走 compile_pairs.exe，不依赖游玩录制；仅对明确的 DX11 方案启用。D3D12：含 roots.json 的归档走计算 PSO（compile_compute.exe），仅计算库不可启用；含 graphics.json 的归档走图形 PSO（compile_graphics.exe），已覆盖抓取到的管线，未抓取的管线保持未覆盖。").FontSize(13)
					}
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						if ui.Button(c, "选择阶段归档…").Disabled(p.busy || p.picking).Clicked() {
							p.confirmEnable = false
							a.pickShaderPath(code, true)
						}
						ui.Text(c, p.archive).FontSize(12)
					})
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						if ui.Button(c, "选择预热工具…").Disabled(p.busy || p.picking).Clicked() {
							p.confirmEnable = false
							a.pickShaderPath(code, false)
						}
						ui.Text(c, p.probe).FontSize(12)
					})
					ui.Row(c).Gap(8).Children(func() {
						if ui.PrimaryButton(c, "构建并验证").Disabled(a.shaderPrecompileBlocked(code) || p.busy || p.picking).Clicked() {
							a.startShader(code)
						}
						if p.result.State == "ready" {
							if ui.Button(c, "检查缓存状态").Disabled(p.busy || p.picking).Clicked() {
								a.checkShader(code)
							}
						}
						if p.result.State == "ready" && shaderBackendActivatable(code, p.result.Identity.Backend) {
							label := "启用到当前方案…"
							if p.confirmEnable {
								label = "确认启用"
							}
							if ui.Button(c, label).Disabled(a.shaderPrecompileBlocked(code) || p.busy || p.picking).Clicked() {
								a.enableShader(code)
							}
							if p.confirmEnable && ui.Button(c, "暂不启用").Disabled(p.busy).Clicked() {
								p.confirmEnable = false
								p.message = "未更改启动配置"
							}
						}
						if shaderBackendActivatable(code, p.result.Identity.Backend) && ui.Button(c, "停用当前方案").Disabled(p.busy || p.picking).Clicked() {
							a.disableShader(code)
						}
						if p.busy && p.cancel != nil {
							if ui.Button(c, "取消任务").Clicked() && p.cancel != nil {
								p.cancel()
							}
						}
					})
					if p.busy {
						ui.Text(c, fmt.Sprintf("%s · %d / %d", p.progress.Phase, p.progress.Done, p.progress.Total)).FontSize(14)
					}
					if p.message != "" {
						ui.Text(c, p.message).FontSize(13)
					}
					if ui.Button(c, "刷新已发布任务").Disabled(p.busy || p.picking).Clicked() {
						a.refreshShaderLibraries(code)
					}
					for _, row := range p.published {
						row := row
						label := fmt.Sprintf("%s · %s · %s", row.Identity.GameVersion, row.Finished.Local().Format("01-02 15:04"), row.Key[:min(12, len(row.Key))])
						if code == "nap" {
							label = row.Identity.Backend + " · " + label
						}
						if ui.Button(c, label).Disabled(p.busy || p.picking).Clicked() {
							p.confirmEnable = false
							p.result = row
							p.message = "已选历史任务 · 尚未检查当前兼容性，未启用"
						}
					}
					if p.result.Directory != "" {
						ui.Text(c, "任务记录："+p.result.Directory).FontSize(12).TextColor(c.Theme().TextMuted)
					}
				})
			})
		})
	})
	return true
}
