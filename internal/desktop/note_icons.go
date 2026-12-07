package desktop

import (
	"encoding/json"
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

func (a *App) renderNoteIcon(c *ui.Context, label string) {
	url := noteArtworkURL(label)
	if img := a.gachaIcon(url); img != nil {
		ui.Image(c, img).Size(38, 38).Fit(ui.Contain)
		return
	}
	if url != "" && a.running {
		c.After(30 * time.Second)
	}
	featureIcon(c, featureKind(label), 30, noteTone(c, label))
}
