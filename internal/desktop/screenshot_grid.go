package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const screenshotCardMinWidth float32 = 230
const screenshotCardGap float32 = 14

func screenshotGridColumns(width float32) int {
	return max(1, int((width+screenshotCardGap)/(screenshotCardMinWidth+screenshotCardGap)))
}
func screenshotGrid(_ *float32) ui.Element {
	grid := ui.Box().Key("screenshot-grid").Style(s.Width(s.Fill), s.Gap(screenshotCardGap))
	size := grid.Size()
	return grid.Style(s.Columns(func() s.TrackList { return s.Repeat(screenshotGridColumns(size.Get().Width), s.Fr(1)) }))
}

// Paint the photo without introducing a second moving path clip under the
// window's superellipse. Cover only its corners with the card's solid color.
// This keeps the shared superellipse geometry but avoids CPU mask products.
func screenshotThumbnail(bitmap *ui.Bitmap, background func() s.Color) {
	box := ui.Box().Style(s.Width(s.Fill), s.Height(150), s.Background(background))
	if bitmap == nil {
		box.Children(func() { ui.Text("图片无法解码").Style(s.Padding(12), s.FontSize(12)) })
		return
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Image(bitmap, r, ui.Cover)
		screenshotCornerCover(p, r, 12, background())
	})
}

func screenshotCornerCover(p *ui.Painter, r ui.Rect, radius float32, background s.Color) {
	shape := superellipsePath(r, [4]float32{radius, radius, radius, radius})
	path := shape.MoveTo(r.X, r.Y).LineTo(r.X+r.W, r.Y).LineTo(r.X+r.W, r.Y+r.H).LineTo(r.X, r.Y+r.H).Close().FillRule(ui.EvenOdd)
	p.FillPath(path, background)
}
