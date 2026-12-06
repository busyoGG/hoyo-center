package shader

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// Published lists only direct, non-linked task directories. This is a catalogue,
// not proof of compatibility: CheckCurrent is mandatory before any use.
func Published(root, game string) ([]Result, error) {
	entries, e := os.ReadDir(root)
	if os.IsNotExist(e) {
		return []Result{}, nil
	}
	if e != nil {
		return nil, e
	}
	result := []Result{}
	for _, entry := range entries {
		if !entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		file := filepath.Join(dir, "ready.json")
		st, e := os.Lstat(file)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return nil, e
		}
		if !st.Mode().IsRegular() || st.Size() > 1024*1024 {
			continue
		}
		data, e := os.ReadFile(file)
		if e != nil {
			return nil, e
		}
		var r Result
		if json.Unmarshal(data, &r) != nil || r.State != "ready" || r.Identity.Game != game || r.Key != Key(r.Identity) {
			continue
		}
		r.Directory = dir
		result = append(result, r)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Finished.Equal(result[j].Finished) {
			return result[i].Directory < result[j].Directory
		}
		return result[i].Finished.After(result[j].Finished)
	})
	return result, nil
}
