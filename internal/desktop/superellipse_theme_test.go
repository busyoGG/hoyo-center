//go:build linux

package desktop

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	style "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSuperellipseThemePaintAndClip(t *testing.T) {
	for _, tc := range []struct {
		name                                                               string
		width                                                              float32
		maskBox                                                            ui.MaskBox
		clip, border, masked, singleMask, gradient, drawn, picture, inside bool
	}{
		{name: "card fill", width: 200, inside: true},
		{name: "clipped content", width: 200, clip: true, inside: true},
		{name: "border and clipped content", width: 200, clip: true, border: true, inside: true},
		{name: "gradient", width: 200, gradient: true, inside: true},
		{name: "drawn rectangle", width: 200, drawn: true, inside: true},
		{name: "picture", width: 200, picture: true, inside: true},
		{name: "single mask", width: 200, masked: true, singleMask: true, inside: true},
		{name: "multiple mask layers", width: 200, masked: true, inside: true},
		{name: "border and mask layers", width: 200, border: true, masked: true, inside: true},
		{name: "padding-box mask", width: 200, border: true, masked: true, maskBox: ui.MaskPaddingBox, inside: true},
		{name: "content-box mask", width: 200, border: true, masked: true, maskBox: ui.MaskContentBox, inside: true},
		{name: "round control", width: 80},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &App{theme: appearance{Mode: "dark"}}
			pixels := image.NewRGBA(image.Rect(0, 0, 200, 80))
			draw.Draw(pixels, pixels.Bounds(), image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{}, draw.Src)
			bitmap := ui.NewBitmap(pixels)
			tt := ui.NewTester(func() {
				a.colors()
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(0, 0, 0))).Children(func() {
					box := ui.Element{}
					if tc.picture {
						box = ui.Image(bitmap).Fit(ui.Cover).Element
					} else {
						box = ui.Box().Style(style.Background(style.RGB(255, 0, 0)))
					}
					box.Label("shape").Style(style.Width(tc.width), style.Height(80), style.Radius(40))
					if tc.border {
						box.Style(style.BorderWidth(2), style.BorderColor(style.RGB(255, 0, 0)))
					}
					red := style.RGB(255, 0, 0)
					if tc.gradient {
						box.Style(style.Background(style.Transparent), ui.GradientFill(ui.LinearGradient{From: red, To: red}))
					}
					if tc.drawn {
						box.Style(style.Background(style.Transparent)).Draw(func(p *ui.Painter, r ui.Rect) {
							p.Fill(r, red, 40)
						})
					}
					if tc.masked {
						if tc.maskBox == ui.MaskContentBox {
							box.Style(style.Padding(2))
						}
						white := style.RGB(255, 255, 255)
						solid := ui.LinearGradient{From: white, To: white}
						mask := ui.Mask{Image: solid, Box: tc.maskBox}
						if tc.singleMask {
							box.Mask(mask)
						} else {
							box.Mask(mask, mask)
						}
					}
					if tc.clip {
						box.Style(style.Overflow(style.Clip)).Children(func() {
							ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 0, 0)))
						})
					}
				})
			}, 220, 100)
			r, ok := tt.Find("shape")
			if !ok {
				t.Fatal("shape is missing")
			}
			img := tt.Image()
			x, y := int(r.X), int(r.Y)
			if got := img.RGBAAt(x, y); got.R > 16 {
				t.Fatalf("content escaped the outer corner: %v", got)
			}
			// At this pixel the original continuous corner is inside the
			// shape, while a circle of the same radius remains outside.
			if got := img.RGBAAt(x+14, y+8); (got.R > 128) != tc.inside {
				t.Fatalf("incorrect corner curve at (%d, %d): %v", x+14, y+8, got)
			}
			if got := img.RGBAAt(x+40, y+40); got.R < 240 {
				t.Fatalf("shape center is not filled: %v", got)
			}
		})
	}
}

func TestDefaultButtonCornersAndExplicitOverride(t *testing.T) {
	for _, tc := range []struct {
		name              string
		primary, explicit bool
	}{
		{name: "button"},
		{name: "primary", primary: true},
		{name: "explicit smaller radius", explicit: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &App{theme: appearance{Mode: "dark"}}
			tt := ui.NewTester(func() {
				a.colors()
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(0, 0, 0))).Children(func() {
					var b ui.Element
					if tc.primary {
						b = ui.PrimaryButton("")
					} else {
						b = ui.Button("")
					}
					b.Label("shape").Style(style.Width(140), style.Height(40), style.Background(style.RGB(255, 0, 0)), style.BorderWidth(0))
					if tc.explicit {
						b.Style(style.Radius(6))
					}
				})
			}, 160, 60)
			box, ok := tt.Find("shape")
			if !ok {
				t.Fatal("button missing")
			}
			img := tt.Image()
			x, y := int(box.X), int(box.Y)
			pixel := img.RGBAAt(x+4, y+1)
			if (pixel.R > 128) != tc.explicit {
				t.Fatalf("button corner does not match the desired size: %v", pixel)
			}
			if center := img.RGBAAt(x+70, y+20); center.R < 240 {
				t.Fatalf("button center not filled: %v", center)
			}
		})
	}
}
