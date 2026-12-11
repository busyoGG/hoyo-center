package desktop

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func unifiedGachaFixture(code string) *account.Snapshot {
	switch code {
	case "hk4e":
		rows := []account.Object{}
		for i := 1; i <= 106; i++ {
			name, rank := "演示三星物品", "3"
			if i == 18 {
				name, rank = "兹白", "5"
			}
			if i == 60 {
				name, rank = "尼可", "5"
			}
			if i == 94 {
				name, rank = "桑多涅", "5"
			}
			rows = append(rows, account.Object{"name": name, "rank_type": rank, "id": fmt.Sprint(i), "time": map[bool]string{true: "2026-10-20 12:00:00", false: "2026-12-06 12:00:00"}[i <= 60]})
		}
		return &account.Snapshot{Kind: account.GenshinRecords, Role: account.Role{Region: "cn_gf01"}, GenshinPools: []account.GenshinPool{{Type: "301", Records: rows, Complete: true}}}
	case "hkrpg":
		rows := []account.Object{}
		for i, name := range []string{"黄泉", "丹恒•饮月", "景元"} {
			rows = append(rows, account.Object{"id": fmt.Sprint(100 + i), "item": account.Object{"id": fmt.Sprint(1000 + i), "name": name}, "gacha_count": []int{18, 42, 76}[i], "is_up": i != 1})
		}
		return &account.Snapshot{Kind: account.StarRailStatistics, Role: account.Role{Region: "prod_gf_cn"}, ImportedPools: []account.GenshinPool{{Type: "11", Records: []account.Object{{"id": "100", "item_id": "1000", "time": "2026-11-13 22:10:00"}, {"id": "101", "item_id": "1001", "time": "2026-10-05 20:10:00"}}}}, Index: account.Object{"total_gacha_count": 386, "total_five_star_count": 7}, StarPools: []account.StarPool{{Type: account.StarRailPools()[0], Complete: true, Stat: account.Object{"cards": []any{account.Object{"pool_name": "限定角色跃迁（演示）", "version": "4.7.0", "total_count": 150, "up_count": 2}, account.Object{"pool_name": "限定角色跃迁（演示）", "version": "4.6.0", "total_count": 80, "up_count": 1}}}, Progress: []account.Object{{"gacha_count": 20}}, FiveStar: rows}}}
	default:
		rows := []any{}
		items := []any{}
		for i, name := range []string{"挽昼", "卡芙卡", "爱丽丝"} {
			id := fmt.Sprint(i + 1)
			rows = append(rows, account.Object{"item_id": id, "name": name, "count": []int{18, 42, 76}[i], "is_up": i != 2})
			items = append(items, account.Object{"item_id": id, "name": name})
		}
		return &account.Snapshot{Kind: account.ZZZStatistics, Index: account.Object{"total_gacha_count": 386, "total_s_count": 7, "type_stats": []any{account.Object{"gacha_type": 2, "total_count": 230, "s_count": 4, "up_count": 3, "avr_up_count": "76.7", "next_s_cur_times": 20}}}, Pools: []account.Object{{"gacha_type": 2, "version": "3.4", "gacha_state": 1, "next_s_cur_times": 20, "cur_records": rows, "cur_item_list": items}}}
	}
}
func unifiedGachaView(a *App, g *accountGameUI, snap *account.Snapshot, code string) {
	a.colors()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(26), s.Gap(14), s.Background(s.Palette.Background)).Children(func() {
		ui.Text("界面演示 · 官方角色图标 · 抽数和统计均为演示数据").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		names := map[string]string{"hk4e": "原神 · 祈愿记录", "hkrpg": "星穹铁道 · 跃迁统计", "nap": "绝区零 · 调频统计"}
		ui.Text(names[code]).Style(s.FontSize(25), s.FontWeight(s.Bold))
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
				switch code {
				case "hk4e":
					a.renderAccountGenshin(g, snap)
				case "hkrpg":
					a.renderAccountStar(g, snap)
				case "nap":
					a.renderAccountZZZ(g, snap)
				}
			})
		})
	})
}
func TestUnifiedGachaLayout(t *testing.T) {
	for _, code := range []string{"hk4e", "hkrpg", "nap"} {
		for _, width := range []int{1100, 440} {
			a := &App{}
			g := &accountGameUI{}
			snap := unifiedGachaFixture(code)
			tt := ui.NewTester(func() { unifiedGachaView(a, g, snap, code) }, float32(width), 1600)
			if !tt.HasText("当前进度") {
				t.Fatal(code, "missing shared progress")
			}
			if code == "nap" {
				for _, text := range tt.Texts() {
					if strings.Contains(text, "距上次 S 级") {
						t.Fatal("obsolete inline S progress")
					}
				}
			}
			if !tt.HasText("卡池统计") {
				t.Fatal(code, "shared panel missing")
			}
			if !tt.HasText("1–39") || !tt.HasText("80+") {
				t.Fatal(code, "shared legend missing")
			}
			target, key := "武器祈愿", "302"
			if code == "hkrpg" {
				target, key = accountStarNames[1], account.StarRailPools()[1]
			}
			if code == "nap" {
				target, key = accountZZZPools[1].name, fmt.Sprint(accountZZZPools[1].kind)
			}
			if err := tt.Click(target); err != nil {
				t.Fatal(code, err)
			}
			if g.pool != key {
				t.Fatal(code, "tab selection failed", g.pool)
			}
		}
	}
}

func TestUnifiedGachaPreview(t *testing.T) {
	out := os.Getenv("HOYO_UNIFIED_GACHA_PREVIEW")
	if out == "" {
		t.Skip("explicit preview")
	}
	os.MkdirAll(out, 0755)
	art := map[string]map[string]string{"hk4e": genshinArtNames(), "hkrpg": {}, "nap": {}}
	// Optional local public artwork metadata; previews still work without it.
	if b, err := os.ReadFile(filepath.Join(apppaths.Root(), "state/chronicle-research/calendar-art-items.json")); err == nil {
		var d map[string][]account.CalendarItem
		if json.Unmarshal(b, &d) == nil {
			for biz, items := range d {
				code := map[string]string{"hk4e_cn": "hk4e", "hkrpg_cn": "hkrpg", "nap_cn": "nap"}[biz]
				if art[code] == nil {
					continue
				}
				for _, item := range items {
					for _, e := range item.Entities {
						if e.Icon != "" {
							art[code][e.Name] = e.Icon
						}
					}
				}
			}
		}
	}
	for _, code := range []string{"hk4e", "hkrpg", "nap"} {
		snap := unifiedGachaFixture(code)
		// Use available official icons, without requests or real account snapshots.
		setIcon := func(o account.Object) {
			name := accountText(o["name"])
			u := art[code][name]
			if u == "" {
				return
			}
			o["icon"] = u
			if b, err := os.ReadFile(filepath.Join(apppaths.Root(), "artwork", fmt.Sprintf("%x.img", sha256.Sum256([]byte(u))))); err == nil {
				if im, err := ui.DecodeBitmap(b); err == nil {
					gachaArt.Lock()
					gachaArt.images[u] = im
					gachaArt.Unlock()
				}
			}
		}
		for _, p := range snap.GenshinPools {
			for _, r := range p.Records {
				if accountText(r["rank_type"]) == "5" {
					setIcon(r)
				}
			}
		}
		for _, p := range snap.StarPools {
			for _, r := range p.FiveStar {
				setIcon(accountObject(r["item"]))
			}
		}
		for _, p := range snap.Pools {
			for _, r := range accountObjects(p["cur_item_list"]) {
				setIcon(r)
			}
		}
		for _, mode := range []string{"dark", "light", "narrow"} {
			a := &App{}
			a.theme.Mode = mode
			width := 1100
			if mode == "narrow" {
				a.theme.Mode = "dark"
				width = 440
			}
			g := &accountGameUI{}
			tt := ui.NewTester(func() { unifiedGachaView(a, g, snap, code) }, float32(width), 1600)
			f, err := os.Create(filepath.Join(out, code+"-"+mode+".png"))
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

func TestGachaCardCountsAndRecordColors(t *testing.T) {
	if gachaCardTotal([]account.Object{{"total_count": 12}, {"total_count": 30}}, "total_count") != "42" {
		t.Fatal("official totals lost")
	}
	if gachaCardTotal([]account.Object{{"up_count": 2}, {}}, "up_count") != "—" {
		t.Fatal("missing counts must not become zero")
	}
	for _, dark := range []bool{true, false} {
		seen := map[s.Color]bool{}
		for _, n := range []int{18, 42, 76, 84} {
			color := gachaRecordBackground(n, true, dark)
			if seen[color] {
				t.Fatal("record color bands repeat")
			}
			seen[color] = true
		}
		if gachaRecordBackground(0, false, dark) == gachaRecordBackground(0, true, dark) {
			t.Fatal("unknown count must be neutral")
		}
	}
}
