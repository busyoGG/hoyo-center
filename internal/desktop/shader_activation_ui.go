package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/busyoGG/hoyo-center/internal/shader"
)

// napGraphicsBackend identifies a captured graphics PSO library; compute-only
// libraries stay non-activatable because they cannot warm a graphics pipeline.
const napGraphicsBackend = "d3d12-graphics-v1"

func shaderBackendActivatable(code, backend string) bool {
	return code != "nap" || backend == napGraphicsBackend || backend == shader.D3D11Backend
}

func (a *App) shaderActivationStatus(code string) string {
	state := launchUIs[a]
	if state == nil || state.manager == nil {
		return "启动方案尚未就绪"
	}
	profile, err := state.manager.DefaultProfile(code)
	if err != nil {
		return "无法读取当前默认启动方案：" + err.Error()
	}
	if profile == nil {
		return "当前没有默认启动方案"
	}
	_, err = shader.LoadActivation(shader.ActivationRoot(), profile.ID)
	if os.IsNotExist(err) {
		return "当前默认启动方案未启用预编译库"
	}
	if err != nil {
		return "无法读取当前方案的预编译库状态：" + err.Error()
	}
	return "当前默认启动方案已启用预编译库：" + profile.Name
}

func (a *App) shaderProfile(code string) (*launch.Profile, error) {
	state := launchUIs[a]
	if state == nil || state.manager == nil {
		return nil, fmt.Errorf("启动方案尚未就绪")
	}
	p, err := state.manager.DefaultProfile(code)
	if err != nil {
		return nil, err
	}
	if p == nil || p.Method.Kind != "compatibility" || p.Method.Runner != launch.Proton {
		return nil, fmt.Errorf("请选择 Proton 兼容层方案")
	}
	return p, nil
}

func shaderWritableRoot(env map[string]string) (string, error) {
	if root, ok := env["MESA_SHADER_CACHE_DIR"]; ok {
		if !filepath.IsAbs(root) {
			return "", fmt.Errorf("手动 Mesa 缓存路径需要绝对目录")
		}
		return root, nil
	}
	// Preserve Mesa's ordinary default root, rather than redirect all writes to
	// the isolated prewarm task directory.
	if root := env["XDG_CACHE_HOME"]; root != "" {
		if !filepath.IsAbs(root) {
			return "", fmt.Errorf("XDG_CACHE_HOME需要绝对目录")
		}
		return root, nil
	}
	home := env["HOME"]
	if !filepath.IsAbs(home) {
		return "", fmt.Errorf("无法确定游戏当前环境的缓存根目录")
	}
	return filepath.Join(home, ".cache"), nil
}

func (a *App) enableShader(code string) {
	if a.shaderPrecompileBlocked(code) {
		a.shaderState(code).confirmEnable = false
		p := a.shaderState(code)
		p.message = napDX12PrecompileDisabled
		p.changed()
		return
	}
	p := a.shaderState(code)
	defer p.changed()
	if p.busy || p.picking || p.result.State != "ready" || !shaderBackendActivatable(code, p.result.Identity.Backend) {
		return
	}
	profile, err := a.shaderProfile(code)
	if err != nil {
		p.message = err.Error()
		p.confirmEnable = false
		return
	}
	if !a.restoreShaderInputs(code) {
		p.confirmEnable = false
		return
	}
	profileJSON, _ := json.Marshal(profile)
	if p.confirmEnable && p.confirmProfile != string(profileJSON) {
		p.confirmEnable = false
		p.message = "默认方案已变化，请重新确认"
		return
	}
	if !p.confirmEnable {
		p.confirmProfile = string(profileJSON)
		p.confirmEnable = true
		p.message = "启用将新增独立只读库副本，保留现有缓存路径；仅作用于当前默认启动方案。"
		return
	}
	p.confirmEnable = false
	snap, err := launch.BuildSnapshot(*profile)
	if err != nil {
		p.message = err.Error()
		return
	}
	options := shader.Options{Game: code, Archive: p.archive, Probe: p.probe, Tool: profile.Method.Tool}
	directory := p.result.Directory
	root, err := shaderWritableRoot(snap.Command.Environment)
	if err != nil {
		p.message = err.Error()
		return
	}
	p.busy = true
	p.message = "正在核对并启用只读库"
	ctx, cancel := context.WithCancel(a.ctx)
	p.cancel = cancel
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		defer cancel()
		// Read version from disk, not the UI's possibly stale game catalogue.
		version, e := a.Engine.Config.Version(code)
		options.GameVersion = version
		var result shader.Result
		if e == nil {
			result, e = shader.CheckCurrent(ctx, directory, options)
		}
		var installed shader.Installation
		if e == nil {
			_, loadErr := shader.LoadActivation(shader.ActivationRoot(), profile.ID)
			if !os.IsNotExist(loadErr) {
				if loadErr == nil {
					e = fmt.Errorf("此方案已有启用记录，请先停用")
				} else {
					e = loadErr
				}
			}
		}
		if e == nil {
			e = shader.CheckProfileAPI(*profile, result.Identity)
		}
		if e == nil {
			installed, e = shader.InstallMount(ctx, directory, root, result.Identity, snap.Command.Environment)
		}
		if e == nil {
			// Re-read the profile after the async validation; never enable a profile
			// that changed while the copy/check was running.
			latest, readErr := launchUIsProfile(profile, a.Root)
			if readErr != nil {
				e = readErr
			} else {
				binding, bindErr := shader.BindProfile(*profile, result.Identity)
				if bindErr != nil {
					e = bindErr
				} else {
					e = binding.Check(*latest, result.Identity)
				}
			}
			if e == nil {
				e = ctx.Err()
			}
			if e == nil {
				_, e = shader.SaveActivation(shader.ActivationRoot(), snap, installed, directory, root, result.Identity, shader.ActivationInputs{Archive: options.Archive, Probe: options.Probe})
			}
			if e != nil {
				if cleanup := shader.UninstallMount(installed); cleanup != nil {
					e = fmt.Errorf("%v；副本回退未完成：%v", e, cleanup)
				}
			}
		}
		a.Update(func() {
			defer p.changed()
			p.busy = false
			p.cancel = nil
			if e != nil {
				p.message = "未启用：" + e.Error()
			} else {
				p.message = "已为此启动方案启用 · 下次启动前仍会校验兼容性"
			}
		})
	}()
}

// Read-only store access without reaching UI-owned maps from a worker.
func launchUIsProfile(profile *launch.Profile, root string) (*launch.Profile, error) {
	manager, err := launch.New(root)
	if err != nil {
		return nil, err
	}
	latest, err := manager.DefaultProfile(profile.Game)
	if err != nil {
		return nil, err
	}
	if latest == nil {
		return nil, fmt.Errorf("默认方案已变化")
	}
	return latest, nil
}

func (a *App) disableShader(code string) {
	p := a.shaderState(code)
	defer p.changed()
	if p.busy || p.picking {
		return
	}
	profile, err := a.shaderProfile(code)
	if err != nil {
		p.message = err.Error()
		return
	}
	p.confirmEnable = false
	p.busy = true
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		e := shader.RevokeActivation(shader.ActivationRoot(), profile.ID)
		a.Update(func() {
			defer p.changed()
			p.busy = false
			if os.IsNotExist(e) {
				p.message = "此方案未启用预热库"
			} else if e != nil {
				p.message = "停用失败：" + e.Error()
			} else {
				p.message = "已停用 · 已有缓存文件保持不变"
			}
		})
	}()
}
