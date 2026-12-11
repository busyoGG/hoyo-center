package desktop

import (
	"image/png"
	"os"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestUIGFImportPreviewAndImportedSRecords(t *testing.T) {
	a, s := accountFixture(t)
	s.web, _ = accountFixtureCredentials(t)
	g := s.game("nap")
	r := account.Role{GameUID: "100000001", GameBiz: "nap_cn", Region: "prod_gf_cn"}
	g.roles = []account.Role{r}
	g.selected = accountRoleLabel(r)
	g.snapshot = &account.Snapshot{Role: r, Game: "zzz", Kind: account.ZZZStatistics, ImportedPools: []account.GenshinPool{{Type: "2", Records: []account.Object{
		{"id": "1", "rank_type": "3", "name": "不显示的A级", "item_id": "1"},
		{"id": "2", "rank_type": "4", "name": "导入S级角色", "item_id": "2"},
	}}}}
	g.uigf = &uigfPending{count: 2, role: r}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Gap(16), style.Padding(24)).Children(func() { a.renderUIGF("nap", g); a.renderImportedPulls(g, "nap") })
	}, 1100, 600)
	for _, label := range []string{"导入 UIGF…", "导出 UIGF…", "确认合并记录", "导入S级角色"} {
		if !tt.HasText(label) {
			t.Fatalf("missing %s", label)
		}
	}
	if tt.HasText("不显示的A级") {
		t.Fatal("imported A records shown as S")
	}
	if path := os.Getenv("HOYO_UIGF_PREVIEW"); path != "" {
		f, e := os.Create(path)
		if e != nil {
			t.Fatal(e)
		}
		e = png.Encode(f, tt.Image())
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
	}
	if e := tt.Click("取消导入"); e != nil {
		t.Fatal(e)
	}
	if g.uigf != nil {
		t.Fatal("cancel retained pending import")
	}
	if len(g.snapshot.IndividualPulls()) != 2 {
		t.Fatal("preview/cancel modified saved records")
	}
}
