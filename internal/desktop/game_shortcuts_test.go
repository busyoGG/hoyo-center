package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"math"
	"testing"
)

func TestGameShortcutsHorizontalAndWrap(t *testing.T) {
	a, _ := launchFixture(t)
	for _, item := range []struct{ code, label string }{{"hk4e", "祈愿记录 ›"}, {"hkrpg", "跃迁统计 ›"}, {"nap", "调频统计 ›"}} {
		t.Run(item.code, func(t *testing.T) {
			labels := []string{"游玩记录 · " + formatPlaytime(0) + " ›", item.label, "着色器预热 ›"}
			for _, width := range []float32{780, 340} {
				tt := ui.NewTester(func() {
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { a.renderGameShortcuts(item.code) })
				}, width, 420)
				first, ok := tt.Find(labels[0])
				if !ok {
					t.Fatal(tt.Texts())
				}
				previous := first
				for _, label := range labels[1:] {
					r, ok := tt.Find(label)
					if !ok {
						t.Fatal(tt.Texts())
					}
					if width == 780 && (math.Abs(float64(first.Y-r.Y)) > 1 || r.X <= previous.X) {
						t.Fatalf("shortcuts not horizontal: %v %v", first, r)
					}
					if width == 340 && r.Y <= previous.Y {
						t.Fatal("narrow layout did not wrap")
					}
					if r.X < 0 || r.X+r.W > width+1 {
						t.Fatal("shortcut exceeds available width", r)
					}
					previous = r
				}
			}
		})
	}
}
