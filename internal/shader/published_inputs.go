package shader

import (
	"fmt"
	"os"
	"path/filepath"
)

// PublishedInputs recovers the preserved inputs of a selected library. It only
// locates files: CheckCurrent must still validate their complete identity.
func PublishedInputs(r Result, dataRoot string) (ActivationInputs, error) {
	id := r.Identity
	if r.State != "ready" || r.Key != Key(id) || filepath.Base(id.Game) != id.Game || filepath.Base(id.GameVersion) != id.GameVersion || !hashPattern.MatchString(id.ArchiveSHA256) {
		return ActivationInputs{}, fmt.Errorf("预热库身份记录无效")
	}
	archiveName := "pre-raster-chains.txt"
	probeName := "compile_pairs.exe"
	switch id.Backend {
	case graphicsBackend:
		archiveName, probeName = "graphics.json", "compile_graphics.exe"
	case computeBackend:
		archiveName, probeName = "roots.json", "compile_compute.exe"
	}
	suffix := filepath.Join(id.Game, id.GameVersion, id.ArchiveSHA256)
	candidates := []string{filepath.Join(dataRoot, suffix)}
	// Early local publications preserved content in per-run data roots. Search
	// only their content-addressed paths, never arbitrary experiment archives.
	legacy, _ := filepath.Glob(filepath.Join(filepath.Dir(filepath.Dir(dataRoot)), "state", "shader-research", "*", suffix))
	candidates = append(candidates, legacy...)
	var inputs ActivationInputs
	for _, path := range candidates {
		if st, err := os.Stat(filepath.Join(path, archiveName)); err == nil && st.Mode().IsRegular() {
			inputs.Archive = path
			break
		}
	}
	inputs.Probe = filepath.Join(r.Directory, probeName)
	if st, err := os.Stat(inputs.Probe); err != nil || !st.Mode().IsRegular() {
		inputs.Probe = ""
	}
	if inputs.Archive == "" {
		return inputs, fmt.Errorf("未找到该库的阶段归档；请选择对应归档后重试")
	}
	if inputs.Probe == "" {
		return inputs, fmt.Errorf("未找到该库保存的预热工具；请选择对应工具后重试")
	}
	return inputs, nil
}
