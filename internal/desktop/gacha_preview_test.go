package desktop

import (
	"encoding/json"
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/busyoGG/hoyo-center/internal/updater"
	"github.com/egoist/mygo/ui"
)

func TestGachaDesignPreview(t *testing.T) {
	out := os.Getenv("HOYO_GACHA_PREVIEW")
	if out == "" {
		t.Skip("manual preview")
	}
	a := fixtureApp(t)
	a.Games = append(a.Games, updater.Game{Code: "nap", Name: "绝区零", Version: "3.4.0"})
	a.SelectedCode = "nap"
	WireFeatures(a)
	web, _ := accountFixtureCredentials(t)
	s := &accountUIState{show: true, initialized: true, tab: "nap", web: web, games: map[string]*accountGameUI{}, message: "界面演示 · 非真实账号数据"}
	accountUIs[a] = s
	defer delete(accountUIs, a)
	role := account.Role{GameUID: "100000001", Nickname: "演示绳匠", Region: "prod_gf_cn", GameBiz: "nap_cn"}
	icons := map[string]struct{ URL, Path string }{}
	if path := os.Getenv("HOYO_GACHA_PREVIEW_ICONS"); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(b, &icons); err != nil {
			t.Fatal(err)
		}
	}
	for _, icon := range icons {
		b, err := os.ReadFile(icon.Path)
		if err != nil {
			t.Fatal(err)
		}
		bitmap, err := ui.DecodeBitmap(b)
		if err != nil {
			t.Fatal(err)
		}
		gachaArt.Lock()
		gachaArt.images[icon.URL] = bitmap
		gachaArt.Unlock()
	}
	rec := func(id, name string, n int, up bool) account.Object {
		return account.Object{"item_id": id, "name": name, "count": n, "is_up": up, "icon": icons[id].URL}
	}
	s.games["nap"] = &accountGameUI{roles: []account.Role{role}, selected: "100000001", snapshot: &account.Snapshot{Kind: account.ZZZStatistics, Role: role, Updated: time.Date(2026, 12, 4, 13, 30, 0, 0, time.Local).Unix(), Index: account.Object{"total_gacha_count": 386, "total_s_count": 7, "type_stats": []any{account.Object{"gacha_type": 2, "total_count": 230, "s_count": 4, "up_count": 3, "avr_up_count": "76.7"}}}, Pools: []account.Object{{"gacha_type": 2, "version": "3.4", "gacha_state": 1, "next_s_cur_times": 20, "cur_records": []any{rec("1", "星见雅（演示）", 76, true), rec("2", "冯·莱卡恩（演示）", 42, false), rec("3", "艾莲（演示）", 18, true), rec("4", "朱鸢（演示）", 84, true)}}}}}
	for _, mode := range []string{"light", "dark"} {
		a.theme.Mode = mode
		tt := ui.NewTester(a.View, 1300, 1100)
		f, e := os.Create(out + "-" + mode + ".png")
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
