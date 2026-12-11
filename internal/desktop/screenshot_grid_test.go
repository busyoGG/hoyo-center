package desktop

import (
	"fmt"
	"math"
	"testing"

	photos "github.com/busyoGG/hoyo-center/internal/screenshots"
	"github.com/egoist/mygo/ui"
)

func TestScreenshotResponsiveInlinePreview(t *testing.T) {
	a, v := screenshotFixture(t)
	WireFeatures(a)
	a.screenshotGame = "hk4e"
	s := a.screenshotState("hk4e")
	s.dir = "/示例截图目录"
	for i := 0; i < 13; i++ {
		name := fmt.Sprintf("演示-%02d.png", i)
		s.files = append(s.files, photos.File{Path: name, Name: name})
		s.thumbs[name] = v.bitmap
	}
	tt := ui.NewTester(a.View, 1200, 4200)
	for _, width := range []int{1200, 800, 620, 1480} {
		tt.Resize(float32(width), 4200)
		tt.Frame()
		first, ok := tt.Find("预览 演示-00.png")
		if !ok {
			t.Fatal("missing clickable card")
		}
		last, _ := tt.Find("预览 演示-12.png")
		if math.Abs(float64(first.W-last.W)) > 1 {
			t.Fatal("last row stretched", first, last)
		}
		if tt.HasText("查看图片") {
			t.Fatal("obsolete view button")
		}
		for i := 1; i < 13; i++ {
			card, _ := tt.Find(fmt.Sprintf("预览 演示-%02d.png", i))
			if card.X < first.X-1 || card.X+card.W > float32(width)-10 {
				t.Fatal("overflow", float32(width), card)
			}
			if math.Abs(float64(card.W-first.W)) > 1 {
				t.Fatal("unequal widths", float32(width), first, card)
			}
		}
	}
	tt.Resize(1200, 900)
	tt.Frame()
	if err := tt.Click("预览 演示-00.png"); err != nil {
		t.Fatal(err)
	}
	if s.viewer == nil || s.viewer.win != nil {
		t.Fatal("preview not inline")
	}
	s.viewer.bitmap = v.bitmap
	s.viewer.status = ""
	s.viewer.invalidate()
	tt.Frame()
	if !tt.HasText("‹ 返回截图") || !tt.HasText("复制图片") {
		t.Fatal("inline controls missing")
	}
	if err := tt.Click("‹ 返回截图"); err != nil {
		t.Fatal(err)
	}
	if s.viewer != nil || !tt.HasText("游戏截图") {
		t.Fatal("return to gallery failed")
	}
}
