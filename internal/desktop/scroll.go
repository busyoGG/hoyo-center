package desktop

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const scrollHold = 700 * time.Millisecond
const scrollFade = 220 * time.Millisecond

// desktopScroll keeps the native scroll container and retains its position
// when a page is reconstructed. Its indicator appears during scrolling and
// when the pointer approaches the right edge.
func desktopScroll(position **ui.ScrollState) ui.Element {
	c := ui.Current()
	if position == nil {
		position = new(*ui.ScrollState)
	}
	if *position == nil {
		*position = ui.NewScrollState()
	}
	state := *position
	e := ui.ScrollView().TrackScroll(state)
	opacity := ui.NewAnimated(0, ui.Animation{Duration: scrollFade})
	width := ui.NewAnimated(3, ui.Animation{Duration: 120 * time.Millisecond})
	near := false
	var cancel func()
	show := func() {
		if cancel != nil {
			cancel()
		}
		opacity.Jump(1)
		cancel = c.After(scrollHold, func() {
			cancel = nil
			if !near {
				opacity.Set(0)
			}
		})
	}
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	e.OnPointerMove(func(x, y float32) {
		next := x >= e.Bounds().W-20
		if next != near {
			near = next
			if near {
				width.Set(5)
				show()
			} else {
				width.Set(3)
				show()
			}
		}
	}).OnHover(func(in bool) {
		if !in && near {
			near = false
			width.Set(3)
			show()
		}
	})
	ui.Watch(func() [2]float32 { return [2]float32{state.X(), state.Y()} }, func(_, _ [2]float32) { show() })
	paint := func(alpha, thumbWidth float32) {
		tint := style.RGBA(75, 101, 125, .22*alpha)
		hover := style.RGBA(47, 124, 112, .38*alpha)
		active := style.RGBA(20, 113, 98, .58*alpha)
		if c.Theme().Dark {
			tint = style.RGBA(168, 191, 214, .20*alpha)
			hover = style.RGBA(132, 218, 201, .38*alpha)
			active = style.RGBA(132, 230, 209, .58*alpha)
		}
		e.ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 14, ThumbWidth: thumbWidth, Radius: 3, MinLength: 40, Thumb: tint, Hover: hover, Active: active}).Scrollbars(alpha > 0).KeepScrollbars(alpha > 0)
	}
	e.ScrollbarInsets(style.Pad(18, 3, 18, 0))
	paint(0, 3)
	ui.Watch(func() [2]float32 { return [2]float32{opacity.Get(), width.Get()} }, func(v, _ [2]float32) { paint(v[0], v[1]) })
	return e
}

func resetDesktopScroll(position **ui.ScrollState) {
	if *position == nil {
		*position = ui.NewScrollState()
	}
	(*position).ScrollTo(0, 0)
}
