package desktop

import (
	"encoding/json"
	"image/png"
	"os"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestZZZOfficialDefaultAndSecondaryPulls(t *testing.T) {
	a, s := accountFixture(t)
	a.theme.Mode = "light"
	s.web, s.session = accountFixtureCredentials(t)
	g := s.game("nap")
	r := account.Role{GameUID: "100000001", Nickname: "演示绳匠", GameBiz: "nap_cn", Region: "prod_gf_cn"}
	g.roles = []account.Role{r}
	g.selected = accountRoleLabel(r)
	g.snapshot = &account.Snapshot{Role: r, Game: "zzz", Kind: account.ZZZStatistics, Updated: 1234, Index: account.Object{}, ImportedPools: []account.GenshinPool{{Type: "2", Records: []account.Object{
		{"id": "1", "rank_type": "2", "name": "演示B级物品", "item_id": "1", "gacha_type": "2", "time": "2026-12-01 12:00:00"},
		{"id": "2", "rank_type": "3", "name": "演示A级物品", "item_id": "2", "gacha_type": "2", "time": "2026-12-01 12:01:00"},
		{"id": "3", "rank_type": "4", "name": "演示S级角色", "item_id": "3", "gacha_type": "2", "time": "2026-12-01 12:02:00"},
	}}}}
	a.openAccount("nap")
	tt := ui.NewTester(func() {
		a.colors()
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background)).Children(func() { a.renderAccountPage("nap") })
	}, 1100, 1000)
	if !tt.HasText("同步抽卡记录") || !tt.HasText("逐抽记录 ›") {
		t.Fatal("default is not official statistics")
	}
	if tt.HasText("导出 UIGF…") || tt.HasText("演示S级角色") {
		t.Fatal("raw data leaked into official view")
	}
	if e := tt.Click("逐抽记录 ›"); e != nil {
		t.Fatal(e)
	}
	if tt.HasText("‹ 返回游戏详情") || !tt.HasText("‹ 返回官方统计") {
		t.Fatal("nested view must have one parent return in the top bar")
	}
	if !g.pullsView || tt.HasText("同步逐抽记录") || tt.HasText("同步抽卡记录") || !tt.HasText("导出 UIGF…") || !tt.HasText("演示B级物品") || !tt.HasText("演示A级物品") || !tt.HasText("演示S级角色") {
		t.Fatal("missing full individual view")
	}
	if !tt.HasText("更早的记录可从旧 UIGF 文件导入；同步仅获取官方可查询的历史。") {
		t.Fatal("missing history reminder")
	}
	if path := os.Getenv("HOYO_ZZZ_PULLS_PREVIEW"); path != "" {
		if iconsPath := os.Getenv("HOYO_GACHA_PREVIEW_ICONS"); iconsPath != "" {
			b, e := os.ReadFile(iconsPath)
			if e != nil {
				t.Fatal(e)
			}
			var icons map[string]struct{ URL, Path string }
			if e = json.Unmarshal(b, &icons); e != nil {
				t.Fatal(e)
			}
			icon := icons["3"]
			b, e = os.ReadFile(icon.Path)
			if e != nil {
				t.Fatal(e)
			}
			bitmap, e := ui.DecodeBitmap(b)
			if e != nil {
				t.Fatal(e)
			}
			gachaArt.Lock()
			gachaArt.images[icon.URL] = bitmap
			gachaArt.Unlock()
			g.snapshot.Pools = []account.Object{{"cur_item_list": []any{account.Object{"item_id": "3", "icon": icon.URL}}}}
		}
		for _, mode := range []string{"light", "dark"} {
			a.theme.Mode = mode
			preview := ui.NewTester(func() {
				a.colors()
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background)).Children(func() { a.renderAccountPage("nap") })
			}, 1100, 1000)
			f, e := os.Create(path + "-" + mode + ".png")
			if e != nil {
				t.Fatal(e)
			}
			e = png.Encode(f, preview.Image())
			f.Close()
			if e != nil {
				t.Fatal(e)
			}
		}
		a.theme.Mode = "light"
	}
	if e := tt.Click("‹ 返回官方统计"); e != nil {
		t.Fatal(e)
	}
	if g.pullsView || !tt.HasText("同步抽卡记录") {
		t.Fatal("cannot return to official stats")
	}
	g.pullsView = true
	a.openAccount("nap")
	if g.pullsView {
		t.Fatal("reopen must default to official stats")
	}
}
