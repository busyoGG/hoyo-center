package desktop

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func starSummaryDemo() *account.Snapshot {
	return &account.Snapshot{
		Index: account.Object{"head_icon_url": ""},
		Brief: account.Object{"items": []any{account.Object{"count": 3}, account.Object{"count": 4}}},
		StarPools: []account.StarPool{
			{Stat: account.Object{"cards": []any{account.Object{"total_count": 230}}}},
			{Stat: account.Object{"cards": []any{account.Object{"total_count": 156}}}},
		},
	}
}
func TestStarSummaryFields(t *testing.T) {
	s := starSummaryDemo()
	total, hint, five, _ := starSummary(s)
	if total != "386" || five != "7" || hint != "已返回卡池合计 · 非终身累计" {
		t.Fatalf("%s %s %s", total, five, hint)
	}
	s.Index = account.Object{"total_gacha_count": 900, "total_five_star_count": 20}
	total, _, five, _ = starSummary(s)
	if total != "900" || five != "20" {
		t.Fatal("explicit totals not preferred")
	}
	s = &account.Snapshot{}
	total, _, five, _ = starSummary(s)
	if total != "—" || five != "—" {
		t.Fatal("missing data invented")
	}
	s.Brief = account.Object{"items": []any{}}
	_, _, five, _ = starSummary(s)
	if five != "0" {
		t.Fatal("explicit empty summary")
	}
	s.Brief = account.Object{"items": []any{account.Object{"item": account.Object{}}}}
	_, _, five, _ = starSummary(s)
	if five != "—" {
		t.Fatal("missing counts treated as zero")
	}
}
func TestStarSummaryPreview(t *testing.T) {
	out := os.Getenv("HOYO_STAR_SUMMARY_PREVIEW")
	if out == "" {
		t.Skip("explicit demo preview")
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"dark", "narrow"} {
		a := &App{}
		a.theme.Mode = "dark"
		width := 1000
		if mode == "narrow" {
			width = 480
		}
		tt := ui.NewTester(func() {
			a.colors()
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(26), style.Gap(16), style.Background(style.Palette.Background)).Children(func() {
				ui.Text("星穹铁道 · 跃迁统计").Style(style.FontSize(25), style.FontWeight(style.Bold))
				ui.Text("演示数据 · 非真实账号读数").Style(style.FontSize(12))
				renderStarSummary(starSummaryDemo())
			})
		}, float32(width), 320)
		if !tt.HasText("386") || !tt.HasText("7") {
			t.Fatal("summary not visible")
		}
		f, e := os.Create(filepath.Join(out, mode+".png"))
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
