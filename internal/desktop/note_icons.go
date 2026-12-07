package desktop

import (
	"embed"
	"github.com/egoist/mygo/ui"
	"sync"
)

// Official artwork is bundled unchanged; sources are recorded beside the PNGs.
//
//go:embed assets/notes/*.png
var noteArtwork embed.FS
var noteBitmaps sync.Map

func noteArtworkName(label string) string {
	return map[string]string{"原粹树脂": "genshin-resin.png", "洞天宝钱": "genshin-home.png", "每日委托": "genshin-task.png", "探索派遣": "genshin-expedition.png", "开拓力": "starrail-stamina.png", "后备开拓力": "starrail-reserve.png", "电量": "zzz-battery.png"}[label]
}
func noteBitmap(label string) *ui.Bitmap {
	name := noteArtworkName(label)
	if name == "" {
		return nil
	}
	if b, ok := noteBitmaps.Load(name); ok {
		return b.(*ui.Bitmap)
	}
	raw, err := noteArtwork.ReadFile("assets/notes/" + name)
	if err != nil {
		return nil
	}
	b, err := ui.DecodeBitmap(raw)
	if err != nil {
		return nil
	}
	actual, _ := noteBitmaps.LoadOrStore(name, b)
	return actual.(*ui.Bitmap)
}
func renderNoteIcon(c *ui.Context, label string) {
	if img := noteBitmap(label); img != nil {
		ui.Image(c, img).Size(38, 38).Fit(ui.Contain)
		return
	}
	// Generic functional symbols for entries without confirmed official artwork.
	color := noteTone(c, label)
	ui.Box(c).Size(38, 38).Draw(func(p *ui.Painter, r ui.Rect) {
		x, y := r.X+r.W/2, r.Y+r.H/2
		path := &ui.Path{}
		switch label {
		case "体力":
			path.MoveTo(x+2, y-13).LineTo(x-8, y+1).LineTo(x, y+1).LineTo(x-2, y+13).LineTo(x+9, y-3).LineTo(x+1, y-3).Close()
		case "录像店":
			path.MoveTo(x-11, y-8).LineTo(x+11, y-8).LineTo(x+11, y+8).LineTo(x-11, y+8).Close()
			path.Circle(x-5, y, 3)
			path.Circle(x+5, y, 3)
		case "刮刮卡":
			path.MoveTo(x-10, y-12).LineTo(x+10, y-12).LineTo(x+10, y+12).LineTo(x-10, y+12).Close()
			path.MoveTo(x-5, y+5).LineTo(x+5, y-5)
			path.MoveTo(x-5, y-5).LineTo(x+5, y+5)
		case "往世乐土", "模拟宇宙积分", "差分宇宙周奖励":
			path.Circle(x, y, 7)
			path.MoveTo(x-13, y+6).LineTo(x+13, y-6)
			path.Circle(x+11, y-6, 2)
		case "记忆战场", "超弦空间", "量子奇点", "历战余响剩余", "周本减半次数剩余":
			path.MoveTo(x, y-12).LineTo(x+10, y-7).LineTo(x+8, y+5).LineTo(x, y+12).LineTo(x-8, y+5).LineTo(x-10, y-7).Close()
			path.MoveTo(x-4, y).LineTo(x-1, y+3).LineTo(x+5, y-4)
		default:
			path.MoveTo(x-9, y-11).LineTo(x+9, y-11).LineTo(x+9, y+11).LineTo(x-9, y+11).Close()
			path.MoveTo(x-4, y-3).LineTo(x-1, y).LineTo(x+5, y-6)
			path.MoveTo(x-4, y+6).LineTo(x+4, y+6)
		}
		p.StrokePath(path, 1.8, color)
	})
}
