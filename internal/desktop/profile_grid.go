package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const characterCardMinWidth float32 = 180
const characterCardGap float32 = 10

func characterGridColumns(width float32) int {
	return max(1, int((width+characterCardGap)/(characterCardMinWidth+characterCardGap)))
}

func characterGrid(_ *float32) ui.Element {
	grid := ui.Box().Key("owned-character-grid").Style(s.Width(s.Fill), s.Gap(characterCardGap))
	size := grid.Size()
	return grid.Style(s.Columns(func() s.TrackList { return s.Repeat(characterGridColumns(size.Get().Width), s.Fr(1)) }))
}
