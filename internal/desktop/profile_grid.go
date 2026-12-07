package desktop

import "github.com/egoist/mygo/ui"

const characterCardMinWidth float32 = 180
const characterCardGap float32 = 10

func characterGridColumns(width float32) int {
	return max(1, int((width+characterCardGap)/(characterCardMinWidth+characterCardGap)))
}

func characterGrid(c *ui.Context, viewportWidth *float32) ui.Element {
	grid := ui.Grid(c.Key("owned-character-grid")).FillWidth().Gap(characterCardGap)
	width := grid.LayoutBounds().W
	windowWidth, _ := c.Size()
	// Use the pane's actual width (excluding sidebar/padding), not window breakpoints.
	// Initial layout and resize each need one settling frame, never a polling loop.
	if width <= 0 || *viewportWidth != windowWidth {
		*viewportWidth = windowWidth
		c.AnimationFrame()
	}
	return grid.Columns(characterGridColumns(width))
}
