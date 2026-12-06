package shader

import (
	"encoding/json"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/launch"
	"os"
	"path/filepath"
)

// D3D11Backend explicitly distinguishes NAP DXVK archives from its D3D12 PSOs.
const D3D11Backend = "d3d11-v1"

func napDX11Archive(root string) (bool, error) {
	b, err := os.ReadFile(filepath.Join(root, "backend.json"))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var m struct {
		Version       int
		Backend, Game string
	}
	if err = json.Unmarshal(b, &m); err != nil {
		return false, err
	}
	if m.Version != 1 || m.Backend != D3D11Backend || m.Game != "nap" {
		return false, fmt.Errorf("无效的绝区零 DX11 后端清单")
	}
	return true, nil
}

// API selection is explicit; merely finding a D3D11 string in Unity is not consent.
// UsesDX12 detects explicit DX12 launch arguments.
func UsesDX12(p launch.Profile) bool {
	if p.Method.Kind != "compatibility" {
		return false
	}
	for _, arg := range p.Method.Arguments {
		if arg == "-use-d3d12" || arg == "-force-d3d12" {
			return true
		}
	}
	return false
}

func CheckProfileAPI(p launch.Profile, id Identity) error {
	if p.Game == "nap" && UsesDX12(p) {
		return fmt.Errorf("绝区零使用 DX12，已禁用着色器预编译；请切换为 DX11")
	}
	if p.Game != "nap" || id.Backend != D3D11Backend {
		return nil
	}
	dx11 := false
	for _, a := range p.Method.Arguments {
		switch a {
		case "-force-d3d11":
			dx11 = true
		case "-use-d3d12", "-force-d3d12", "-force-vulkan":
			return fmt.Errorf("DX11 预热库不能用于 DX12／Vulkan 启动方案")
		}
	}
	if !dx11 {
		return fmt.Errorf("启用 DX11 库需要明确使用 -force-d3d11 的独立启动方案")
	}
	return nil
}
