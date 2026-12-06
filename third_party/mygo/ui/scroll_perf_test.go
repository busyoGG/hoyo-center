package ui

import (
	"fmt"
	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/scene"
	"testing"
	"time"
)

type scrollBuildHost struct {
	*headless
	builder gpu.Builder
	elapsed time.Duration
	frames  int
	images  map[*scene.Image]uintptr
}

func (h *scrollBuildHost) present(s *scene.Scene) {
	start := time.Now()
	h.last = s
	h.builder.Build(s, func(img *scene.Image) uintptr {
		if v := h.images[img]; v != 0 {
			return v
		}
		v := uintptr(len(h.images) + 1)
		h.images[img] = v
		return v
	})
	h.elapsed += time.Since(start)
	h.frames++
}

func TestSuperellipseScrollBuildCost(t *testing.T) {
	var scroll ScrollState
	tt := NewTester(func(c *Context) {
		theme := *c.Theme()
		theme.SuperellipseCorners = true
		c.SetTheme(&theme)
		Superellipse(c, 48).Fill().Children(func() {
			Scroll(c).Fill().TrackScroll(&scroll).Children(func() {
				for i := 0; i < 30; i++ {
					Column(c).Key(fmt.Sprint(i)).FillWidth().Height(135).Padding(16).Radius(16).Background(c.Theme().Surface).Children(func() {
						Text(c, fmt.Sprintf("周期战绩 %d", i))
						Row(c).Gap(8).Children(func() {
							for j := 0; j < 4; j++ {
								Text(c, "角色 Lv.80").Padding(10).Radius(12).Background(c.Theme().Accent)
							}
						})
					})
				}
			})
		})
	}, 1100, 720)
	tt.SetScale(2)
	h := &scrollBuildHost{headless: tt.h, images: map[*scene.Image]uintptr{}}
	tt.rt.host = h
	start := time.Now()
	for i := 0; i < 90; i++ {
		tt.Scroll(500, 350, 0, 3.25)
	}
	t.Logf("scroll=%v masks=%d images=%d build=%v frames=%d total=%v", scroll.Y, len(tt.rt.pathClips), len(h.images), h.elapsed, h.frames, time.Since(start))
}
