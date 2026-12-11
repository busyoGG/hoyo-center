package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Explicit offscreen layout inspection. No history/database access or game launch.
func TestPlaytimeTypographyPreview(t *testing.T) {
	dir := os.Getenv("HOYO_PLAYTIME_PREVIEW")
	if dir == "" {
		t.Skip("explicit preview")
	}
	os.MkdirAll(dir, 0700)
	for _, mode := range []string{"dark", "light"} {
		for _, width := range []int{620, 1100} {
			a, s := launchFixture(t)
			a.theme.Mode = mode
			now := launch.Today()
			day := now.Format("2006-01-02")
			p := s.calendar("hk4e")
			p.summary = launch.Summary{TotalMS: 147*3600000 + 27*60000, Days: map[string]int64{}, Records: []launch.Record{}}
			for d := 1; d <= now.Day(); d++ {
				if d%3 == 0 {
					continue
				}
				date := time.Date(now.Year(), now.Month(), d, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
				p.summary.Days[date] = int64((d%5)*3600000 + 23*60000)
			}
			p.summary.Days[day] = 103 * 60000
			p.summary.Records = []launch.Record{{ID: "demo1", Profile: "日常游玩 · 推荐方案", Status: "normal", Start: now.Add(10 * time.Hour).UnixMilli(), End: now.Add(11*time.Hour + 16*time.Minute).UnixMilli(), DurationMS: 76 * 60000, Segments: []launch.Segment{{Day: day, DurationMS: 76 * 60000, OffsetSeconds: 8 * 3600}}}, {ID: "demo2", Profile: "画质对照 · 自定义方案", Status: "forced", Partial: true, Start: now.Add(13 * time.Hour).UnixMilli(), End: now.Add(13*time.Hour + 27*time.Minute).UnixMilli(), DurationMS: 27 * 60000, Segments: []launch.Segment{{Day: day, DurationMS: 27 * 60000, OffsetSeconds: 8 * 3600}}}}
			a.openPlaytime("hk4e")
			tt := ui.NewTester(func() {
				a.colors()
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background)).Children(func() {
					ui.Text("演示数据 · 非真实游玩时长").Style(style.FontSize(11), style.Padding(8, 24))
					a.renderPlaytime("hk4e")
				})
			}, float32(width), 1250)
			for _, label := range []string{"累计游玩", "所选月份", "当日会话", "日常游玩 · 推荐方案", "正常结束"} {
				if !tt.HasText(label) {
					t.Fatal(label, tt.Texts())
				}
			}
			size := "wide"
			if width == 620 {
				size = "narrow"
			}
			f, e := os.Create(filepath.Join(dir, mode+"-"+size+".png"))
			if e != nil {
				t.Fatal(e)
			}
			e = png.Encode(f, tt.Image())
			f.Close()
			if e != nil {
				t.Fatal(e)
			}
		}
	}
}
