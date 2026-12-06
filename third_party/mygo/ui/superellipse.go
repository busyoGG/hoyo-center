package ui

import (
	"math"

	"github.com/egoist/mygo/internal/scene"
)

// SuperellipseRect is the shared superellipse rounded rectangle geometry.
// Extents are top-left, top-right, bottom-right, bottom-left in DIPs.
// Painting, clipping and hit testing share this outline on every platform.
type SuperellipseRect struct {
	Rect    Rect
	Extents [4]float32
	circle  bool
}

// SuperellipseRadiusScale compensates for the flatter superellipse curve.
// A 14-DIP circular corner becomes a 21-DIP superellipse corner extent.
const SuperellipseRadiusScale float32 = 1.5

// SuperellipseExponent softens the transition while retaining superellipse corners.
const SuperellipseExponent = 3.5

// RoundedSuperellipse converts a widget's conventional radii to visual extents.
// Fit after enlargement so corners never overlap on small controls. Explicit
// SuperellipseRect.Extents remain literal geometry (also for border insets).
func RoundedSuperellipse(r Rect, radii [4]float32) SuperellipseRect {
	s := SuperellipseRect{Rect: r, Extents: radii}
	if r.W == r.H && r.W > 0 && radii[0] >= r.W/2 && radii[1] >= r.W/2 && radii[2] >= r.W/2 && radii[3] >= r.W/2 {
		s.circle = true
		return s
	}
	for i := range radii {
		radii[i] *= SuperellipseRadiusScale
	}
	s.Extents = scene.FitRadii(scene.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, radii)
	return s
}

// IsCircle preserves deliberate circular avatars, knobs and radio controls.
func (s SuperellipseRect) IsCircle() bool {
	return s.circle
}

func (s SuperellipseRect) Path() *Path {
	r := s.Rect
	radii := scene.FitRadii(scene.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, s.Extents)
	p := &Path{}
	if s.IsCircle() {
		return p.Circle(r.X+r.W/2, r.Y+r.H/2, r.W/2)
	}
	centers := [4][2]float32{{r.X + r.W - radii[1], r.Y + radii[1]}, {r.X + r.W - radii[2], r.Y + r.H - radii[2]}, {r.X + radii[3], r.Y + r.H - radii[3]}, {r.X + radii[0], r.Y + radii[0]}}
	for corner, center := range centers {
		e := radii[[4]int{1, 2, 3, 0}[corner]]
		for i := 0; i <= 64; i++ {
			theta := -math.Pi/2 + float64(corner)*math.Pi/2 + float64(i)*math.Pi/128
			co, si := math.Cos(theta), math.Sin(theta)
			x := center[0] + e*float32(math.Copysign(math.Pow(math.Abs(co), 2/SuperellipseExponent), co))
			y := center[1] + e*float32(math.Copysign(math.Pow(math.Abs(si), 2/SuperellipseExponent), si))
			if corner == 0 && i == 0 {
				p.MoveTo(x, y)
			} else {
				p.LineTo(x, y)
			}
		}
	}
	return p.Close()
}

func (s SuperellipseRect) Contains(x, y float32) bool {
	if !s.Rect.Contains(x, y) {
		return false
	}
	r := s.Rect
	if s.IsCircle() {
		dx, dy := x-r.X-r.W/2, y-r.Y-r.H/2
		return dx*dx+dy*dy <= r.W*r.W/4
	}
	radii := scene.FitRadii(scene.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, s.Extents)
	for i, uv := range [4][2]float32{{x - r.X, y - r.Y}, {r.X + r.W - x, y - r.Y}, {r.X + r.W - x, r.Y + r.H - y}, {x - r.X, r.Y + r.H - y}} {
		e := radii[i]
		if e > 0 && uv[0] < e && uv[1] < e {
			a, b := 1-uv[0]/e, 1-uv[1]/e
			return math.Pow(float64(a), SuperellipseExponent)+math.Pow(float64(b), SuperellipseExponent) <= 1
		}
	}
	return true
}

// Superellipse is a reusable clipped container; standard widgets inherit
// the same geometry when Theme.SuperellipseCorners is enabled.
func Superellipse(c *Context, extent float32) Element {
	e := Box(c).Radius(extent).Clip()
	if n := e.node(); n != nil && !n.theme().SuperellipseCorners {
		t := *n.theme()
		t.SuperellipseCorners = true
		n.themeWith(&t)
	}
	return e
}

func (p *Painter) superellipseOp(op scene.Op) bool {
	if !p.Theme().SuperellipseCorners || op.Radii == [4]float32{} {
		return false
	}
	switch op.Kind {
	case scene.OpFill, scene.OpImage, scene.OpPushClip:
	default:
		return false
	}
	shape := RoundedSuperellipse(Rect{op.Rect.X, op.Rect.Y, op.Rect.W, op.Rect.H}, op.Radii)
	if shape.IsCircle() {
		return false
	}
	path := shape.Path()
	f := &p.rt.paths.flat
	path.flatten(f, 1)
	saved := p.clip
	p.pushPathClip(f)
	// A solid shape is already a coverage image. Tint that image instead of
	// nesting another clip inside the window's rounded content pane.
	// Otherwise scrolling recomputes the product of both masks on the CPU.
	if op.Kind == scene.OpFill && op.Paint == scene.PaintSolid && !op.BorderPaint && !op.Dashed && op.Wide == 0 {
		p.superellipseFill(op, saved)
		if scene.HasBorder(op.Border) {
			inner, in := scene.InnerRadii(op.Rect, shape.Extents, op.Border)
			ring := shape.Path()
			q := (SuperellipseRect{Rect: Rect{inner.X, inner.Y, inner.W, inner.H}, Extents: in}).Path()
			ring.cmds = append(ring.cmds, q.cmds...)
			ring.FillRule(EvenOdd)
			ring.flatten(f, 1)
			p.pushPathClip(f)
			op.Color = op.BorderColor
			p.superellipseFill(op, saved)
		}
		return true
	}
	if op.Kind == scene.OpPushClip {
		return true
	}
	border := op.Border
	borderOp := op
	op.Radii = [4]float32{}
	op.Continuous = false
	op.Border = [4]float32{}
	p.add(op)
	p.popClip()
	p.clip = saved
	if scene.HasBorder(border) {
		inner, in := scene.InnerRadii(op.Rect, shape.Extents, border)
		ring := shape.Path()
		q := (SuperellipseRect{Rect: Rect{inner.X, inner.Y, inner.W, inner.H}, Extents: in}).Path()
		ring.cmds = append(ring.cmds, q.cmds...)
		ring.FillRule(EvenOdd)
		ring.flatten(f, 1)
		p.pushPathClip(f)
		borderOp.Radii, borderOp.Border = [4]float32{}, [4]float32{}
		borderOp.Continuous = false
		borderOp.Color = borderOp.BorderColor
		if !borderOp.BorderPaint {
			borderOp.Paint = scene.PaintSolid
		}
		p.add(borderOp)
		p.popClip()
		p.clip = saved
	}
	return true
}

// superellipseFill turns the just-pushed coverage mask into tinted drawing.
func (p *Painter) superellipseFill(op scene.Op, saved Rect) {
	clip := p.s.Ops[len(p.s.Ops)-1]
	p.s.Ops = p.s.Ops[:len(p.s.Ops)-1]
	p.clip = saved
	if clip.Image == nil || op.Color.A == 0 {
		return
	}
	op.Kind, op.Rect, op.Image, op.Src = scene.OpImage, clip.Rect, clip.Image, clip.Src
	op.Radii, op.Border = [4]float32{}, [4]float32{}
	op.Continuous = false
	p.add(op)
}
