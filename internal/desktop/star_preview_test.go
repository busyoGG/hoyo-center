package desktop

import (
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"testing"
	"time"
)

// Explicit manual previews use synthetic credentials and records, never a live account.
func TestStarAndGenshinDesignPreview(t *testing.T) {
	out := os.Getenv("HOYO_GACHA_PREVIEW")
	if out == "" {
		t.Skip("manual preview")
	}
	a := fixtureApp(t)
	WireFeatures(a)
	web, session := accountFixtureCredentials(t)
	s := &accountUIState{show: true, initialized: true, web: web, session: session, games: map[string]*accountGameUI{}, message: "界面演示 · 非真实账号数据"}
	accountUIs[a] = s
	defer delete(accountUIs, a)
	role := account.Role{GameUID: "100000001", Nickname: "演示开拓者", Region: "prod_gf_cn", GameBiz: "hkrpg_cn"}
	rows := []account.Object{}
	for i, v := range []struct {
		name, path string
		count      int
		up         bool
	}{{"黄泉（演示）", "/tmp/hoyo-star-acheron.png", 76, true}, {"彦卿（演示）", "/tmp/hoyo-star-1209.png", 42, false}, {"知更鸟（演示）", "/tmp/hoyo-star-1309.png", 18, true}} {
		icon := fmt.Sprintf("https://act.mihoyo.com/preview-only/%d.png", i)
		b, err := os.ReadFile(v.path)
		if err != nil {
			t.Fatal(err)
		}
		bitmap, err := ui.DecodeBitmap(b)
		if err != nil {
			t.Fatal(err)
		}
		gachaArt.Lock()
		gachaArt.images[icon] = bitmap
		gachaArt.Unlock()
		rows = append(rows, account.Object{"item": account.Object{"name": v.name, "icon": icon}, "gacha_count": v.count, "is_up": v.up})
	}
	s.games["hkrpg"] = &accountGameUI{roles: []account.Role{role}, selected: accountRoleLabel(role), snapshot: &account.Snapshot{Kind: account.StarRailStatistics, Role: role, Updated: time.Date(2026, 12, 4, 14, 0, 0, 0, time.Local).Unix(), Index: account.Object{"total_gacha_count": 386, "total_five_star_count": 7}, StarPools: []account.StarPool{{Type: account.StarRailPools()[0], Complete: true, Stat: account.Object{"cards": []any{account.Object{"pool_name": "限定角色跃迁", "version": "3.4", "total_count": 230, "up_count": 3}}}, FiveStar: rows, Progress: []account.Object{{"gacha_count": 20}}}}}}
	genshinRole := account.Role{GameUID: "100000002", Nickname: "演示旅行者", Region: "cn_gf01", GameBiz: "hk4e_cn"}
	pulls := []account.Object{}
	for _, v := range []struct{ name, path string }{{"神里绫华", "/tmp/hoyo-genshin-ayaka.png"}, {"迪卢克", "/tmp/hoyo-genshin-Diluc.png"}, {"胡桃", "/tmp/hoyo-genshin-Hutao.png"}} {
		b, err := os.ReadFile(v.path)
		if err != nil {
			t.Fatal(err)
		}
		bitmap, err := ui.DecodeBitmap(b)
		if err != nil {
			t.Fatal(err)
		}
		gachaArt.Lock()
		gachaArt.images[genshinArtNames()[v.name]] = bitmap
		gachaArt.Unlock()
	}
	for i := 1; i <= 158; i++ {
		name, rank := "以理服人", "3"
		if i%10 == 0 {
			name, rank = "菲谢尔", "4"
		}
		switch i {
		case 22:
			name, rank = "神里绫华", "5"
		case 98:
			name, rank = "迪卢克", "5"
		case 140:
			name, rank = "胡桃", "5"
		}
		date := "2021-11-06 14:00:00"
		switch {
		case i <= 22:
			date = "2021-08-01 14:00:00"
		case i <= 98:
			date = "2021-09-01 14:00:00"
		case i <= 140:
			date = "2021-11-05 14:00:00"
		}
		pulls = append(pulls, account.Object{"id": fmt.Sprint(100000 + i), "name": name, "rank_type": rank, "gacha_type": "301", "time": date})
	}
	s.games["hk4e"] = &accountGameUI{roles: []account.Role{genshinRole}, selected: accountRoleLabel(genshinRole), snapshot: &account.Snapshot{Kind: account.GenshinRecords, Role: genshinRole, Updated: time.Date(2026, 12, 4, 14, 0, 0, 0, time.Local).Unix(), GenshinPools: []account.GenshinPool{{Type: "301", Complete: true, Records: pulls}}}}
	for _, code := range []string{"hkrpg", "hk4e"} {
		a.SelectedCode = code
		for _, mode := range []string{"light", "dark"} {
			a.theme.Mode = mode
			tt := ui.NewTester(a.View, 1300, 1100)
			f, err := os.Create(out + "-" + code + "-" + mode + ".png")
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
}
