package desktop

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/ui"
)

func TestGachaLuckThresholdsAndSampleValidity(t *testing.T) {
	for _, pity := range []int{80, 90} {
		for _, tc := range []struct{ total, tier int }{{pity * 40, 0}, {pity*40 + 1, 1}, {pity * 60, 1}, {pity*60 + 1, 2}, {pity * 75, 2}, {pity*75 + 1, 3}, {pity * 88, 3}, {pity*88 + 1, 4}} {
			s := gachaLuck{samples: 100, total: tc.total, pity: pity}
			if s.tier() != tc.tier {
				t.Fatalf("pity=%d total=%d got=%d want=%d", pity, tc.total, s.tier(), tc.tier)
			}
		}
	}
	rows := []account.Object{{"count": 18, "interval_complete": true}, {"count": 36, "interval_complete": true}, {"count": 1, "interval_complete": false}, {"count": 0, "interval_complete": true}, {"count": 91, "interval_complete": true}, {"interval_complete": true}}
	s := gachaLuckFromRecords(rows, "count", 90, true)
	if s.samples != 2 || s.skipped != 4 || s.average() != 27 || s.tier() != -1 {
		t.Fatal(s)
	}
	s.add(27, true)
	if s.tier() != 0 {
		t.Fatal(s)
	}
	s.pity = 0
	if s.tier() != -1 {
		t.Fatal("unsupported pool received rating")
	}
}

func TestGachaLuckViewsAndPoolIsolation(t *testing.T) {
	for _, code := range []string{"hk4e", "hkrpg", "nap"} {
		a := &App{}
		snap := unifiedGachaFixture(code)
		g := &accountGameUI{}
		tt := ui.NewTester(func(c *ui.Context) { unifiedGachaView(a, c, g, snap, code) }, 800, 1600)
		if !tt.HasText("欧非评定") || !tt.HasText("娱乐评定，非官方排名，不预测下次结果；不计当前垫抽。") && code != "hk4e" {
			t.Fatal(code, tt.Texts())
		}
		if code == "hkrpg" {
			if !tt.HasText("欧气满满") || !tt.HasText("45.3 抽") {
				t.Fatal(tt.Texts())
			}
		}
		// Switching to an empty weapon channel cannot retain the character rating.
		switch code {
		case "hk4e":
			g.pool = "302"
		case "hkrpg":
			g.pool = "GachaType_EquipmentUp"
		case "nap":
			g.pool = "3"
		}
		tt.Frame()
		if tt.HasText("欧气满满") {
			t.Fatal("rating leaked across pools", code)
		}
	}
	seen := map[ui.Color]bool{}
	for i := 0; i < 5; i++ {
		tone := gachaLuckTone(i, true)
		if seen[tone] {
			t.Fatal("duplicate tier color")
		}
		seen[tone] = true
	}
}

func TestGachaLuckPreview(t *testing.T) {
	out := os.Getenv("HOYO_GACHA_LUCK_PREVIEW")
	if out == "" {
		t.Skip("explicit demo preview")
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"dark", "light", "narrow"} {
		a := &App{}
		a.theme.Mode = mode
		width := 1040
		if mode == "narrow" {
			width = 440
			a.theme.Mode = "dark"
		}
		tt := ui.NewTester(func(c *ui.Context) {
			a.colors(c)
			ui.Column(c).Fill().Padding(24).Gap(14).Background(c.Theme().Background).Children(func() {
				ui.Text(c, "欧非评定 · 分档样式预览").FontSize(24).Bold()
				ui.Text(c, "演示数据 · 非真实账号统计 · 非官方排名").FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
				ui.Row(c).FillWidth().Wrap().Gap(14).Children(func() {
					for _, n := range []int{24, 46, 62, 74, 85, 0} {
						ui.Column(c).Width(float32((width - 62) / 2)).MinWidth(320).Children(func() {
							s := gachaLuck{samples: 8, total: n * 8, pity: 90}
							if n == 0 {
								s.samples = 0
							}
							renderGachaLuck(c, s, "五星")
						})
					}
				})
			})
		}, width, map[bool]int{true: 2100, false: 1120}[mode == "narrow"])
		f, err := os.Create(filepath.Join(out, fmt.Sprintf("tiers-%s.png", mode)))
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
