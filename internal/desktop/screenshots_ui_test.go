package desktop

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	photos "github.com/busyoGG/hoyo-center/internal/screenshots"
	"github.com/egoist/mygo/ui"
)

func demoScreenshot() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 1200, 720))
	for y := 0; y < 720; y++ {
		for x := 0; x < 1200; x++ {
			sky := color.RGBA{uint8(40 + y/8), uint8(75 + y/7), uint8(135 + y/10), 255}
			if y > 340+x/9 {
				sky = color.RGBA{uint8(25 + x/60), uint8(80 + y/18), uint8(82 + y/24), 255}
			}
			if y > 520-x/8 {
				sky = color.RGBA{22, 55, 70, 255}
			}
			if (x-920)*(x-920)+(y-160)*(y-160) < 65*65 {
				sky = color.RGBA{245, 207, 139, 255}
			}
			img.SetRGBA(x, y, sky)
		}
	}
	return img
}
func screenshotFixture(t *testing.T) (*App, *screenshotViewer) {
	t.Helper()
	a := fixtureApp(t)
	a.theme.Mode = "dark"
	bitmap := ui.NewBitmap(demoScreenshot())
	v := &screenshotViewer{a: a, path: "旅途留影.png", bitmap: bitmap, zoom: 1}
	return a, v
}
func TestScreenshotViewerGestures(t *testing.T) {
	_, v := screenshotFixture(t)
	tt := ui.NewTester(v.view, 1000, 720)
	tt.Frame()
	if v.box.W < 800 || v.box.H < 400 {
		t.Fatal(v.box)
	}
	x, y := v.box.X+v.box.W/2, v.box.Y+v.box.H/2
	tt.Scroll(ui.Point{X: x, Y: y}, 0, -240)
	if v.zoom <= 1 {
		t.Fatal("wheel did not zoom")
	}
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x + 75, Y: y + 40})
	tt.Release(ui.Point{X: x + 75, Y: y + 40})
	if math.Abs(float64(v.panX-75)) > 1 || math.Abs(float64(v.panY-40)) > 1 || v.dragging {
		t.Fatal(v.panX, v.panY, v.dragging)
	}
	if err := tt.Click("适应窗口"); err != nil {
		t.Fatal(err)
	}
	if v.zoom != 1 || v.panX != 0 || v.panY != 0 {
		t.Fatal("reset failed")
	}
	if err := tt.Click("＋"); err != nil {
		t.Fatal(err)
	}
	if v.zoom <= 1 {
		t.Fatal("button zoom failed")
	}
	for i := 0; i < 100; i++ {
		v.scaleAt(2, x, y)
	}
	if v.zoom != 20 {
		t.Fatal(v.zoom)
	}
	for i := 0; i < 100; i++ {
		v.scaleAt(.5, x, y)
	}
	if v.zoom != .1 {
		t.Fatal(v.zoom)
	}
}
func TestScreenshotPageNavigationAndStates(t *testing.T) {
	a, _ := screenshotFixture(t)
	WireFeatures(a)
	a.screenshotGame = "hk4e"
	s := a.screenshotState("hk4e")
	s.dir = "/screenshots"
	tt := ui.NewTester(a.View, 1200, 820)
	if !tt.HasText("暂无截图") {
		t.Fatal("missing empty state")
	}
	s.err = "无法读取截图目录：permission denied"
	s.revision.Set(s.revision.Peek() + 1)
	tt.Frame()
	if !tt.HasText("permission denied") {
		t.Fatal("missing error state")
	}
	s.err = ""
	s.busy = true
	s.revision.Set(s.revision.Peek() + 1)
	tt.Frame()
	if !tt.HasText("正在读取截图") {
		t.Fatal("missing loading state")
	}
	s.busy = false
	a.SelectGame("hkrpg")
	tt.Frame()
	if a.screenshotGame != "" {
		t.Fatal("game switch kept subpage")
	}
}
func TestScreenshotPreviews(t *testing.T) {
	output := os.Getenv("HOYO_SCREENSHOTS_PREVIEW")
	if output == "" {
		t.Skip("preview only")
	}
	os.MkdirAll(output, 0700)
	a, v := screenshotFixture(t)
	WireFeatures(a)
	a.screenshotGame = "hk4e"
	s := a.screenshotState("hk4e")
	s.dir = "/示例截图目录"
	bitmap := ui.NewBitmap(demoScreenshot())
	for i, name := range []string{"旅途留影.png", "山间日落.png", "探索纪念.png", "海岸风景.png", "旅伴合影.png", "新的旅程.png"} {
		path := filepath.Join(s.dir, name)
		s.files = append(s.files, photos.File{Path: path, Name: name, Size: 2100000, Modified: time.Date(2026, 12, 7, 14, i, 0, 0, time.Local)})
		s.thumbs[path] = bitmap
	}
	write := func(name string, img image.Image) {
		f, err := os.Create(filepath.Join(output, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	gallery := ui.NewTester(a.View, 1200, 960)
	gallery.Frame()
	write("gallery.png", gallery.Image())
	narrow := ui.NewTester(a.View, 720, 1050)
	narrow.Frame()
	write("gallery-narrow.png", narrow.Image())
	s.viewer = v
	v.code = "hk4e"
	write("viewer.png", ui.NewTester(a.View, 1200, 960).Image())
	write("viewer-narrow.png", ui.NewTester(a.View, 720, 850).Image())
}
