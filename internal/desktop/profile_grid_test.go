package desktop

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCharacterCardsResponsiveGrid(t *testing.T) {
	for _, code := range []string{"hk4e", "hkrpg", "nap", "bh3", "hyg"} {
		t.Run(code, func(t *testing.T) {
			a, s, r := profileTestApp(t, code)
			_ = r
			chars := make([]account.CharacterItem, 13)
			for i := range chars {
				chars[i] = account.CharacterItem{ID: fmt.Sprint(1000 + i), Name: fmt.Sprintf("演示角色%02d", i+1), Level: "80", Rank: "1"}
			}
			s.game(code).profile.cache["characters"] = &account.Chronicle{Characters: chars}
			var bounds ui.Rect
			tt := ui.NewTester(func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(12)).Children(func() {
					ui.Text("演示数据 · 非真实账号角色").Style(style.FontSize(12))
					ui.Column().Style(style.Width(style.Fill)).Draw(func(_ *ui.Painter, r ui.Rect) { bounds = r }).Children(func() { a.renderCharacters(code) })
				})
			}, 1000, 1400)
			for _, width := range []int{1000, 620, 420, 1480, 1000} {
				tt.Resize(float32(width), 1400)
				tt.Frame()
				columns := characterGridColumns(bounds.W)
				var firstY, lastRight, cardWidth float32
				for i := range chars {
					box, ok := tt.Find(chars[i].Name + " · 角色卡片")
					if !ok {
						t.Fatal("card missing", i)
					}
					expectedWidth := (bounds.W - float32(columns-1)*characterCardGap) / float32(columns)
					if math.Abs(float64(box.W-expectedWidth)) > 1 {
						t.Fatalf("window=%.0f columns=%d card width=%v want=%v", float32(width), columns, box.W, expectedWidth)
					}
					if i == 0 {
						firstY = box.Y
						cardWidth = box.W
					}
					if i < columns && box.Y != firstY {
						t.Fatal("unexpected column count", columns, box)
					}
					if i == columns && box.Y <= firstY {
						t.Fatal("missing row wrap")
					}
					if box.X < bounds.X-1 || box.X+box.W > bounds.X+bounds.W+1 {
						t.Fatal("card overflow", box, bounds)
					}
					if box.Y == firstY {
						lastRight = box.X + box.W
					}
					if math.Abs(float64(box.W-cardWidth)) > 1 {
						t.Fatal("last row stretched")
					}
				}
				if math.Abs(float64(lastRight-(bounds.X+bounds.W))) > 1 {
					t.Fatal("unused right edge", lastRight, bounds)
				}
				if tt.Stats().Frames == 0 {
					t.Fatal("grid never settled")
				}
				if out := os.Getenv("HOYO_CHARACTER_GRID_PREVIEW"); out != "" && code == "hkrpg" {
					if err := os.MkdirAll(out, 0755); err != nil {
						t.Fatal(err)
					}
					f, err := os.Create(filepath.Join(out, fmt.Sprintf("characters-%d.png", width)))
					if err != nil {
						t.Fatal(err)
					}
					err = png.Encode(f, tt.Image())
					f.Close()
					if err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}
