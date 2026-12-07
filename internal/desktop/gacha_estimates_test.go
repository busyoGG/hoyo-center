package desktop

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/ui"
)

func TestStarRailEstimatedGroups(t *testing.T) {
	rows := []account.Object{
		{"id": "estimate", "estimated_version": "4.7", "estimated_time_source": "statistics-id"},
		{"id": "real", "time": "2026-10-05 20:10:00", "estimated_version": "4.7", "estimated_time_source": "statistics-id"},
		{"id": "boundary", "estimated_time_source": "statistics-id"},
	}
	g := starVersionGroups(rows, nil, "prod_gf_cn")
	if len(g) != 3 || g[0].version != "4.7.0" || g[1].version != "4.6.0" || g[2].version != "" {
		t.Fatalf("wrong estimated groups: %+v", g)
	}
}
func TestStarRailEstimatePreview(t *testing.T) {
	out := os.Getenv("HOYO_STAR_ESTIMATE_PREVIEW")
	if out == "" {
		t.Skip("explicit demo preview")
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	snap := unifiedGachaFixture("hkrpg")
	snap.ImportedPools = nil
	for i, stamp := range []string{"2026-12-06 12:00:00", "2026-10-05 20:00:00", "2026-11-11 10:00:00"} {
		d, _ := time.ParseInLocation("2006-01-02 15:04:05", stamp, time.FixedZone("CN", 8*3600))
		snap.StarPools[0].FiveStar[i]["id"] = fmt.Sprintf("%d000000001", d.Unix()+600)
	}
	for _, mode := range []string{"dark", "light", "narrow"} {
		a := &App{}
		a.theme.Mode = mode
		w := 1040
		if mode == "narrow" {
			w = 480
			a.theme.Mode = "dark"
		}
		g := &accountGameUI{}
		tt := ui.NewTester(func(c *ui.Context) { unifiedGachaView(a, c, g, snap, "hkrpg") }, w, 1900)
		texts := strings.Join(tt.Texts(), "\n")
		for _, want := range []string{"ID 推算", "推定版本", "约 2026-12-06 12 时", "版本未确认"} {
			if !strings.Contains(texts, want) {
				t.Fatalf("%s missing %q", mode, want)
			}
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
