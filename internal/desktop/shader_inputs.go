package desktop

import (
	"path/filepath"

	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"github.com/busyoGG/hoyo-center/internal/shader"
)

func (a *App) restoreShaderInputs(code string) bool {
	p := a.shaderState(code)
	if p.archive != "" && p.probe != "" {
		return true
	}
	inputs, err := shader.PublishedInputs(p.result, filepath.Join(apppaths.Data(), "shaders"))
	if p.archive == "" {
		p.archive = inputs.Archive
	}
	if p.probe == "" {
		p.probe = inputs.Probe
	}
	if p.archive != "" && p.probe != "" {
		return true
	}
	if err != nil {
		p.message = err.Error()
	}
	return false
}
