//go:build linux

package ui

import (
	"image"
	"image/png"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/gpu/gl"
	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/raster"
)

func TestScrollGPUCoverage(t *testing.T) {
	if os.Getenv("HOYO_SCROLL_GPU") == "" {
		t.Skip("explicit local GPU check")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var scroll ScrollState
	tt := NewTester(func(c *Context) {
		theme := *c.Theme()
		theme.SuperellipseCorners = true
		c.SetTheme(&theme)
		Superellipse(c, 48).Fill().Children(func() {
			Scroll(c).Fill().TrackScroll(&scroll).Children(func() {
				Column(c).FillWidth().Gap(12).Padding(12).Children(func() {
					for i := 0; i < 12; i++ {
						Column(c).FillWidth().Height(135).Padding(16).Radius(16).Border(1, c.Theme().Accent).Background(c.Theme().Surface).Children(func() {
							Text(c, "周期战绩 · 配队记录")
							Row(c).Gap(8).Children(func() {
								for j := 0; j < 4; j++ {
									Text(c, "Lv.80").Padding(10).Radius(12).Background(c.Theme().Accent)
								}
							})
						})
					}
				})
			})
		})
	}, 550, 360)
	tt.SetScale(2)
	off, err := gl.NewOffscreen(false, 1100, 720)
	if err != nil {
		t.Fatal(err)
	}
	defer off.Release()
	r, err := gl.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Release()
	var elapsed time.Duration
	for i := 0; i < 45; i++ {
		tt.Scroll(250, 180, 0, 3.25)
		start := time.Now()
		if err := r.Render(tt.h.last); err != nil {
			t.Fatal(err)
		}
		elapsed += time.Since(start)
		if i == 0 || i == 22 || i == 44 {
			pix := make([]byte, 1100*720*4)
			if err := off.Read(pix); err != nil {
				t.Fatal(err)
			}
			gputest.Compare(t, "scroll", pix, 1100*4, tt.h.last)
			if i == 44 {
				if path := os.Getenv("HOYO_SCROLL_PNG"); path != "" {
					img := &raster.Image{W: 1100, H: 720, Stride: 1100 * 4, Pix: pix}
					f, err := os.Create(path)
					if err != nil {
						t.Fatal(err)
					}
					defer f.Close()
					if err := png.Encode(f, &image.RGBA{Pix: img.RGBA(), Stride: 1100 * 4, Rect: image.Rect(0, 0, 1100, 720)}); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	t.Logf("OpenGL Render: %v / 45 frames", elapsed)
}
