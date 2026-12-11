package desktop

import (
	"encoding/json"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"sync"
	"time"
)

// The manifest holds source URLs only; images are downloaded into the runtime cache.
var noteURLs = sync.OnceValue(func() map[string]string {
	m := map[string]string{}
	_ = json.Unmarshal(assetBytes("notes/sources.json"), &m)
	return m
})

func noteArtworkURL(label string) string {
	name := map[string]string{"原粹树脂": "genshin-resin.png", "洞天宝钱": "genshin-home.png", "每日委托": "genshin-task.png", "探索派遣": "genshin-expedition.png", "开拓力": "starrail-stamina.png", "后备开拓力": "starrail-reserve.png", "电量": "zzz-battery.png"}[label]
	return noteURLs()[name]
}

// artworkSignal retries an unavailable official image while its view remains mounted.
func (a *App) artworkSignal(url string) *ui.Signal[*ui.Bitmap] {
	image := ui.NewSignal(a.gachaIcon(url))
	if image.Peek() != nil || !a.running || !officialArtURL(url) {
		return image
	}
	c := ui.Current()
	var cancel func()
	var retry func()
	retry = func() {
		cancel = c.After(30*time.Second, func() {
			img := a.gachaIcon(url)
			image.Set(img)
			if img == nil {
				retry()
			}
		})
	}
	retry()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	return image
}

func (a *App) renderNoteIcon(label string) {
	image := a.artworkSignal(noteArtworkURL(label))
	ui.DynamicOn(image.Get, func(img *ui.Bitmap) {
		if img != nil {
			ui.Image(img).Fit(ui.Contain).Style(s.Width(38), s.Height(38))
			return
		}
		tone := a.noteTone(label)
		ui.Dynamic(func() {
			featureIcon(featureKind(label), 30, tone())
		})
	})
}
