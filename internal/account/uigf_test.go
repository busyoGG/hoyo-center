package account

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func uigfFixture(t *testing.T, code, uid, kind, rank string) []byte {
	t.Helper()
	row := Object{"id": "9007199254740993123", "gacha_type": kind, "item_id": "10000046", "name": "测试角色", "rank_type": rank, "item_type": "角色", "time": "2020-10-01 12:00:00", "count": "1", "cookie": "must-not-export", "gacha_id": "1001"}
	if code == "hk4e" {
		row["uigf_gacha_type"] = "301"
	}
	doc := Object{"info": Object{"version": "v4.2", "export_timestamp": "1700000000", "export_app": "fixture", "export_app_version": "1"}, code: []any{Object{"uid": uid, "timezone": 8, "lang": "zh-cn", "list": []any{row, row}}, Object{"uid": "199999999", "timezone": 8, "list": []any{Object{"id": "2"}}}}}
	b, e := json.Marshal(doc)
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func TestUIGFRoundTripAndMerge(t *testing.T) {
	for _, tc := range []struct{ code, kind, rank string }{{"hk4e", "400", "5"}, {"hkrpg", "21", "5"}, {"nap", "2", "4"}} {
		t.Run(tc.code, func(t *testing.T) {
			r := Role{GameBiz: tc.code + "_cn", GameUID: "100000001", Region: "cn_gf01"}
			if tc.code != "hk4e" {
				r.Region = "prod_gf_cn"
			}
			store := NewSnapshotStore(t.TempDir())
			b := uigfFixture(t, tc.code, r.GameUID, tc.kind, tc.rank)
			for i := 0; i < 2; i++ {
				snap, n, e := store.ImportUIGF(b, "123", r)
				if e != nil || n != 1 || len(snap.IndividualPulls()) != 1 {
					t.Fatalf("import %d: %v %d %+v", i, e, n, snap)
				}
			}
			saved, e := store.Load("123", pullGame(r), r)
			if e != nil {
				t.Fatal(e)
			}
			exported, e := saved.ExportUIGF()
			if e != nil {
				t.Fatal(e)
			}
			if strings.Contains(string(exported), "cookie") || strings.Contains(string(exported), "account_id") {
				t.Fatal("private fields exported")
			}
			again, e := ParseUIGF(exported, "123", r)
			if e != nil {
				t.Fatal(e)
			}
			rows := again.IndividualPulls()
			if len(rows) != 1 || text(rows[0]["id"]) != "9007199254740993123" || text(rows[0]["gacha_type"]) != tc.kind || text(rows[0]["time"]) != "2020-10-01 12:00:00" {
				t.Fatalf("roundtrip: %+v", rows)
			}
			fresh := &Snapshot{Version: 1, AccountID: "123", Game: pullGame(r), Kind: saved.Kind, Role: r, Index: Object{"total_count": 9}}
			merged, e := store.MergeSave(fresh)
			if e != nil || len(merged.IndividualPulls()) != 1 {
				t.Fatalf("sync dropped imports: %v", e)
			}
			if dir := os.Getenv("HOYO_UIGF_SCHEMA_OUTPUT"); dir != "" {
				if e = os.WriteFile(filepath.Join(dir, tc.code+".json"), exported, 0600); e != nil {
					t.Fatal(e)
				}
			}
		})
	}
}

func TestUIGFLegacyTimezoneAndRejectBeforeSave(t *testing.T) {
	r := Role{GameBiz: "hk4e_cn", GameUID: "100000001", Region: "cn_gf01"}
	store := NewSnapshotStore(t.TempDir())
	b := []byte(`{"info":{"uid":"100000001","uigf_version":"v2.4","region_time_zone":1},"list":[{"id":"1","item_id":"10000046","name":"胡桃","rank_type":"5","gacha_type":"301","uigf_gacha_type":"301","time":"2020-10-01 01:00:00"}]}`)
	s, _, e := store.ImportUIGF(b, "123", r)
	if e != nil {
		t.Fatal(e)
	}
	if text(s.IndividualPulls()[0]["time"]) != "2020-10-01 08:00:00" {
		t.Fatal("server timezone not normalized")
	}
	path, e := store.path("123", "genshin", r)
	if e != nil {
		t.Fatal(e)
	}
	before, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{strings.Replace(string(b), "100000001", "100000002", 1), strings.Replace(string(b), "2020-10-01 01:00:00", "not-a-time", 1), strings.Replace(string(b), "10000046", "10000047", 1)} {
		if _, _, e = store.ImportUIGF([]byte(bad), "123", r); e == nil {
			t.Fatal("bad file accepted")
		}
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("failed import changed saved records")
	}
}

func TestUIGFStatisticsAreNotPulls(t *testing.T) {
	r := Role{GameBiz: "hkrpg_cn", GameUID: "100000001", Region: "prod_gf_cn"}
	store := NewSnapshotStore(t.TempDir())
	s := &Snapshot{Version: 1, AccountID: "123", Game: "star-rail", Kind: StarRailStatistics, Role: r, Index: Object{"total_count": 100}, Brief: Object{"total_count": 100}, StarPools: []StarPool{{Type: "GachaType_AvatarUp", FiveStar: []Object{{"uuid": "node", "item": Object{"name": "角色"}, "gacha_count": 70}}, Complete: true}}}
	saved, e := store.MergeSave(s)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = saved.ExportUIGF(); !errors.Is(e, ErrNoPulls) {
		t.Fatalf("fabricated full records: %v", e)
	}
	saved, _, e = store.ImportUIGF(uigfFixture(t, "hkrpg", r.GameUID, "11", "5"), "123", r)
	if e != nil {
		t.Fatal(e)
	}
	if len(saved.StarPools) != 1 || text(saved.Index["total_count"]) != "100" || text(saved.Brief["total_count"]) != "100" {
		t.Fatal("import clobbered official statistics")
	}
}
