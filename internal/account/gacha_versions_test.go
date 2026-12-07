package account

import "testing"

func TestGachaVersionNamesAndTime(t *testing.T) {
	for _, tc := range []struct{ game, version, name string }{{"hk4e", "7.2", "坏灭肇始之时"}, {"hkrpg", "4.7.0", "此刻，将群星付之一笑"}, {"nap", "3.4", "长日终尽"}, {"nap", "1.1", "卧底蓝调"}, {"hkrpg", "99.0", ""}} {
		if got := GachaVersionName(tc.game, tc.version); got != tc.name {
			t.Fatalf("%s %s: %q", tc.game, tc.version, got)
		}
	}
	for _, tc := range []struct{ stamp, version string }{{"2026-11-11 09:59:59", "4.6"}, {"2026-11-11 10:00:00", "4.7"}, {"2026-12-06 12:00:00", "4.7"}, {"2035-01-01 00:00:00", ""}, {"", ""}} {
		if got := StarRailWishVersion("prod_gf_cn", Object{"time": tc.stamp}); got != tc.version {
			t.Fatalf("%s: %q", tc.stamp, got)
		}
	}
	if StarRailWishVersion("prod_official_usa", Object{"time": "2026-12-06 12:00:00"}) != "" {
		t.Fatal("CN calendar applied to other region")
	}
	if StarRailWishVersion("prod_gf_cn", Object{"id": "1796590000000000000"}) != "" {
		t.Fatal("ID inferred as time")
	}
}

func TestStarRailJoinDrawTime(t *testing.T) {
	row := Object{"id": "123", "item": Object{"id": "1001"}}
	pool := StarPool{Type: StarRailPools()[0], FiveStar: []Object{row}}
	snap := &Snapshot{ImportedPools: []GenshinPool{{Type: "11", Records: []Object{{"id": "123", "item_id": "1001", "time": "2026-12-06 12:00:00"}}}}}
	got := StarRailRecordsWithTimes(snap, &pool)
	if text(got[0]["time"]) != "2026-12-06 12:00:00" || text(got[0]["time_source"]) != "imported-draw" {
		t.Fatal("matching full draw not used")
	}
	if row["time"] != nil {
		t.Fatal("statistical source was mutated")
	}
	snap.ImportedPools[0].Type = "12"
	if StarRailRecordsWithTimes(snap, &pool)[0]["time"] != nil {
		t.Fatal("cross-pool match")
	}
	snap.ImportedPools[0].Type = "11"
	snap.ImportedPools[0].Records[0]["item_id"] = "2001"
	if StarRailRecordsWithTimes(snap, &pool)[0]["time"] != nil {
		t.Fatal("mismatched item joined")
	}
}
