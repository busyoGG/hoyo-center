package desktop

import "github.com/egoist/mygo/ui"

const screenshotCardMinWidth float32 = 230
const screenshotCardGap float32 = 14

func screenshotGridColumns(width float32) int {
	return max(1, int((width+screenshotCardGap)/(screenshotCardMinWidth+screenshotCardGap)))
}
func screenshotGrid(c *ui.Context, viewportWidth *float32) ui.Element {
	grid := ui.Grid(c.Key("screenshot-grid")).FillWidth().Gap(screenshotCardGap)
	width := grid.LayoutBounds().W
	windowWidth, _ := c.Size()
	if width <= 0 || *viewportWidth != windowWidth {
		*viewportWidth = windowWidth
		c.AnimationFrame()
	}
	return grid.Columns(screenshotGridColumns(width))
}

// Paint the photo without introducing a second moving path clip under the
// window's superellipse. Cover only its corners with the card's solid color.
// This keeps the shared superellipse geometry but avoids CPU mask products.
func screenshotThumbnail(c *ui.Context, bitmap *ui.Bitmap, background ui.Color) {
	box := ui.Box(c).FillWidth().Height(150).Background(background)
	if bitmap == nil {
		box.Children(func() { ui.Text(c, "图片无法解码").Padding(12).FontSize(12) })
		return
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Image(bitmap, r, ui.Cover)
		screenshotCornerCover(p, r, 12, background)
	})
}

func screenshotCornerCover(p *ui.Painter, r ui.Rect, radius float32, background ui.Color) {
	shape := ui.RoundedSuperellipse(r, [4]float32{radius, radius, radius, radius})
	path := shape.Path().MoveTo(r.X, r.Y).LineTo(r.X+r.W, r.Y).LineTo(r.X+r.W, r.Y+r.H).LineTo(r.X, r.Y+r.H).Close().FillRule(ui.EvenOdd)
	p.FillPath(path, background)
}
