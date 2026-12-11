package ui

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/internal/scene"
)

// themeRevealRunner keeps the optional transition out of ordinary frames.
type themeRevealRunner interface {
	present(*engine, *scene.Scene, time.Time)
}

type themeReveal struct {
	x, y        float32
	duration    time.Duration
	apply       func()
	old, target *scene.Image
	out         scene.Scene
	start       time.Time
}

// RevealTheme closes over a theme change and reveals it from (x, y), in
// window coordinates. Each side is rendered once to a texture; subsequent
// frames composite those textures through a circular clip. The change runs
// even when animation is disabled or a snapshot cannot be made.
func (c *Context) RevealTheme(x, y float32, duration time.Duration, apply func()) {
	if apply == nil {
		return
	}
	e := c.e
	if e.themeReveal != nil {
		// A new selection supersedes any pending transition.
		if old, ok := e.themeReveal.(*themeReveal); ok && old.apply != nil {
			change := old.apply
			old.apply = nil
			e.handle(change)
		}
		e.themeReveal = nil
	}
	if duration <= 0 || e.reduceMotion || e.instant || e.prev.Width <= 0 || e.prev.Height <= 0 {
		e.handle(apply)
		return
	}
	e.themeReveal = &themeReveal{x: x, y: y, duration: duration, apply: apply}
	e.wake()
}

func (e *engine) presentFrame(s *scene.Scene, now time.Time) {
	if e.themeReveal != nil {
		e.themeReveal.present(e, s, now)
		return
	}
	e.host.present(s)
}

func freezeThemeScene(s *scene.Scene) *scene.Image {
	copy := *s
	copy.Ops = slices.Clone(s.Ops)
	copy.Glyphs = slices.Clone(s.Glyphs)
	copy.Stops = slices.Clone(s.Stops)
	copy.Effects = slices.Clone(s.Effects)
	copy.Words = slices.Clone(s.Words)
	copy.Wide = slices.Clone(s.Wide)
	copy.Canvases = slices.Clone(s.Canvases)
	copy.Kept = nil
	copy.KeptFrom = 0
	if !copy.Own(&scene.Owned{}) {
		return nil
	}
	image := scene.NewCanvas(s.Width, s.Height)
	image.Transient = true
	image.Scene = &copy
	return image
}

func (r *themeReveal) present(e *engine, current *scene.Scene, now time.Time) {
	if r.old == nil {
		// The popover can close and paint before capturing the old scene.
		r.old = freezeThemeScene(current)
		if r.old != nil {
			r.compose(current, 0)
			e.host.present(&r.out)
		} else {
			e.themeReveal = nil
			e.host.present(current)
		}
		change := r.apply
		r.apply = nil
		if change != nil {
			e.handle(change)
		}
		return
	}
	if current.Width != r.old.W || current.Height != r.old.H {
		e.themeReveal = nil
		e.host.present(current)
		return
	}
	if r.target == nil {
		r.target = freezeThemeScene(current)
		if r.target == nil {
			e.themeReveal = nil
			e.host.present(current)
			return
		}
		r.start = now
	}
	elapsed := now.Sub(r.start)
	if elapsed >= r.duration {
		e.themeReveal = nil
		e.host.present(current)
		return
	}
	t := max(float32(0), min(float32(1), float32(elapsed)/float32(r.duration)))
	t = 1 - (1-t)*(1-t)*(1-t)
	r.compose(current, t)
	e.host.present(&r.out)
}

func (r *themeReveal) compose(current *scene.Scene, progress float32) {
	s := &r.out
	s.Reset(current.Width, current.Height, scene.Color{})
	s.Scale, s.Zoom, s.Background = current.Scale, current.Zoom, current.Background
	rect := scene.Rect{W: float32(s.Width), H: float32(s.Height)}
	s.Ops = append(s.Ops, scene.Op{Kind: scene.OpImage, Rect: rect, Src: rect, Image: r.old, Opacity: 1})
	if progress <= 0 || r.target == nil {
		return
	}
	x, y := r.x*s.Scale, r.y*s.Scale
	radius := float32(math.Hypot(float64(max(x, rect.W-x)), float64(max(y, rect.H-y)))) * progress
	circle := scene.Rect{X: x - radius, Y: y - radius, W: 2 * radius, H: 2 * radius}
	s.Ops = append(s.Ops,
		scene.Op{Kind: scene.OpPushClip, Rect: circle, Radii: scene.Uniform(radius)},
		scene.Op{Kind: scene.OpImage, Rect: rect, Src: rect, Image: r.target, Opacity: 1},
		scene.Op{Kind: scene.OpPopClip},
	)
}
