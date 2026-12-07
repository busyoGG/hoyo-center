package desktop

import (
	"encoding/json"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"os"
	"path/filepath"
	"sync"
)

// Runtime metadata is learned from official snapshots, never a frozen list of
// game items. Only names and public image URLs enter this file, not account IDs.
var gameArtworkCatalog = struct {
	sync.Mutex
	path    string
	entries map[string]map[string]string
}{}

func loadArtworkCatalogLocked() {
	path := filepath.Join(apppaths.Root(), "artwork", "catalog.json")
	if gameArtworkCatalog.path == path && gameArtworkCatalog.entries != nil {
		return
	}
	gameArtworkCatalog.path = path
	gameArtworkCatalog.entries = map[string]map[string]string{}
	if b, e := os.ReadFile(path); e == nil {
		_ = json.Unmarshal(b, &gameArtworkCatalog.entries)
	}
	if gameArtworkCatalog.entries == nil {
		gameArtworkCatalog.entries = map[string]map[string]string{}
	}
}
func gameArtworkURL(code, name string) string {
	gameArtworkCatalog.Lock()
	defer gameArtworkCatalog.Unlock()
	loadArtworkCatalogLocked()
	u := gameArtworkCatalog.entries[code][name]
	if officialArtURL(u) {
		return u
	}
	return ""
}
func (a *App) rememberGameArtwork(code string, snapshot any) {
	if !a.running {
		return
	}
	rememberGameArtwork(code, snapshot)
}
func rememberGameArtwork(code string, snapshot any) {
	raw, e := json.Marshal(snapshot)
	if e != nil {
		return
	}
	var tree any
	if json.Unmarshal(raw, &tree) != nil {
		return
	}
	updates := map[string]string{}
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			name, _ := v["Name"].(string)
			icon, _ := v["Icon"].(string)
			if name != "" && officialArtURL(icon) {
				updates[name] = icon
			}
			for _, x := range v {
				walk(x)
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	walk(tree)
	if len(updates) == 0 {
		return
	}
	gameArtworkCatalog.Lock()
	defer gameArtworkCatalog.Unlock()
	loadArtworkCatalogLocked()
	entries := gameArtworkCatalog.entries[code]
	if entries == nil {
		entries = map[string]string{}
		gameArtworkCatalog.entries[code] = entries
	}
	changed := false
	for n, u := range updates {
		if entries[n] != u {
			entries[n] = u
			changed = true
		}
	}
	if !changed {
		return
	}
	b, e := json.Marshal(gameArtworkCatalog.entries)
	if e != nil {
		return
	}
	path := gameArtworkCatalog.path
	if os.MkdirAll(filepath.Dir(path), 0700) != nil {
		return
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".catalog-*")
	if e != nil {
		return
	}
	name := f.Name()
	defer os.Remove(name)
	_, e = f.Write(b)
	closeErr := f.Close()
	if e == nil && closeErr == nil {
		_ = os.Rename(name, path)
	}
}
