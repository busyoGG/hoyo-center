package ui

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/internal/scene"
)

// themeReveal keeps two render-to-texture layers. Intermediate frames only
// composite them through an analytic circle; they never rebuild the view.
type themeReveal struct {
	dark, pending bool
	old, target   *scene.Image
	x, y          float32
	start         time.Time
	duration      time.Duration
	capture       func(*engine)
	composite     func(*engine) bool
}

// RevealTheme reveals a changed appearance from (x,y) in window DIPs.
// Call after selecting the theme. The first call never animates. System
// ReduceMotion and Instant skip the transition. GPU renderers cache both
// frames as textures, without CPU screenshots or animated path masks.
func (c *Context) RevealTheme(dark bool, x, y float32, duration time.Duration) {
	ctx := c.build()
	if ctx == nil {
		return
	}
	rt := ctx.rt
	if rt.themeReveal == nil {
		rt.themeReveal = &themeReveal{dark: dark, capture: (*engine).captureThemeTarget, composite: (*engine).compositeThemeReveal}
		return
	}
	r := rt.themeReveal
	if dark == r.dark {
		return
	}
	r.dark = dark
	r.old, r.target = nil, nil
	r.pending = false
	if duration <= 0 || ctx.Preferences().ReduceMotion || ctx.Instant() || rt.scene.Width == 0 {
		return
	}
	r.old = freezeThemeScene(&rt.scene)
	r.x, r.y = x, y
	r.duration = duration
	r.pending = true
}

func freezeThemeScene(s *scene.Scene) *scene.Image {
	img := scene.NewCanvas(s.Width, s.Height)
	img.Transient = true
	cp := *s
	cp.Ops = slices.Clone(s.Ops)
	cp.Glyphs = slices.Clone(s.Glyphs)
	cp.Stops = slices.Clone(s.Stops)
	cp.Effects = slices.Clone(s.Effects)
	cp.Words = slices.Clone(s.Words)
	cp.Wide = slices.Clone(s.Wide)
	// Nested canvases are discovered through the scene's ops, not repainted.
	cp.Canvases = nil
	img.Scene = &cp
	cp.Own(&scene.Owned{})
	return img
}

func (rt *engine) captureThemeTarget() {
	r := rt.themeReveal
	if !r.pending {
		if r.target != nil {
			if r.target.W != rt.scene.Width || r.target.H != rt.scene.Height {
				r.old, r.target = nil, nil
				return
			}
			// A background update may rebuild the view while the reveal runs.
			// Keep the captured texture; rebuilding it would upload a full
			// window and its atlases every time instead of compositing.
			rt.compositeThemeReveal()
		}
		return
	}
	r.pending = false
	if r.old.W != rt.scene.Width || r.old.H != rt.scene.Height {
		r.old = nil
		return
	}
	r.target = freezeThemeScene(&rt.scene)
	r.start = rt.c.now
	rt.compositeThemeReveal()
}

func (rt *engine) compositeThemeReveal() bool {
	r := rt.themeReveal
	if r.old == nil || r.target == nil {
		return false
	}
	if rt.scene.Width != r.target.W || rt.scene.Height != r.target.H {
		r.old, r.target = nil, nil
		return false
	}
	t := float32(rt.c.now.Sub(r.start)) / float32(r.duration)

	done := t >= 1
	t = min(1, max(0, t))
	// Cubic ease-out: expand immediately, then settle gently.
	t = 1 - (1-t)*(1-t)*(1-t)
	s := &rt.scene
	w, h, scale, zoom, bg := s.Width, s.Height, s.Scale, s.Zoom, s.Background
	x, y := r.x*scale, r.y*scale
	radius := float32(math.Hypot(float64(max(x, float32(w)-x)), float64(max(y, float32(h)-y)))) * t
	s.Reset(w, h, scene.Color{})
	s.Scale, s.Zoom, s.Background = scale, zoom, bg
	rect := scene.Rect{W: float32(w), H: float32(h)}
	s.Ops = append(s.Ops, scene.Op{Kind: scene.OpImage, Rect: rect, Src: rect, Image: r.old, Opacity: 1})
	if radius > 0 {
		circle := scene.Rect{X: x - radius, Y: y - radius, W: 2 * radius, H: 2 * radius}
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpPushClip, Rect: circle, Radii: scene.Uniform(radius)}, scene.Op{Kind: scene.OpImage, Rect: rect, Src: rect, Image: r.target, Opacity: 1}, scene.Op{Kind: scene.OpPopClip})
	}
	if done {
		// Present the already-cached target texture for the last frame.
		// Rendering its owned scene here would re-upload glyph atlases.
		r.old, r.target = nil, nil
		rt.animating = true
	}
	rt.repainting, rt.repaintFull = true, true
	return true
}
