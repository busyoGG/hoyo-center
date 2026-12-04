package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const scrollHold = 700 * time.Millisecond
const scrollFade = 220 * time.Millisecond

type scrollIndicator struct {
	scroll      ui.ScrollState
	x, y        float32
	until       time.Time
	initialized bool
}

// desktopScroll keeps scrolling native (wheel, keyboard and thumb dragging),
// but only reveals an overlay indicator during use or near the right edge.
func desktopScroll(c *ui.Context, position *ui.ScrollState) ui.Element {
	e := ui.Scroll(c)
	s := ui.Local(e, "quiet-scroll", func() scrollIndicator { return scrollIndicator{} })
	if position == nil {
		position = &s.scroll
	}
	e.TrackScroll(position)
	now := c.Now()
	moved := s.initialized && (position.X != s.x || position.Y != s.y)
	s.initialized = true
	s.x, s.y = position.X, position.Y
	x, _, over := e.PointerPosition()
	near := over && x >= e.Bounds().W-20
	if moved || near || e.Pressed() {
		s.until = now.Add(scrollHold)
	}
	alpha := float32(0)
	if !s.until.IsZero() {
		left := s.until.Sub(now)
		switch {
		case left > 0:
			alpha = 1
			c.After(left)
		case left > -scrollFade:
			alpha = 1 - float32(-left)/float32(scrollFade)
			c.AnimationFrame()
		}
	}
	targetWidth := float32(3)
	if near {
		targetWidth = 5
	}
	width := e.AnimateTo("scroll-thumb-width", targetWidth, ui.Animation{Duration: 120 * time.Millisecond})
	tint := ui.RGBA(75, 101, 125, .22*alpha)
	hover := ui.RGBA(47, 124, 112, .38*alpha)
	active := ui.RGBA(20, 113, 98, .58*alpha)
	if c.Theme().Dark {
		tint = ui.RGBA(168, 191, 214, .20*alpha)
		hover = ui.RGBA(132, 218, 201, .38*alpha)
		active = ui.RGBA(132, 230, 209, .58*alpha)
	}
	if !near {
		hover = tint
	}
	return e.ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 14, ThumbWidth: width, Radius: 3, MinLength: 40, Thumb: tint, Hover: hover, Active: active}).ScrollbarInsets(18, 3, 18, 0).Scrollbars(alpha > 0).KeepScrollbars(alpha > 0)
}
