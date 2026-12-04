package account

import (
	"testing"
	"time"
)

func TestGenshinUPHistory(t *testing.T) {
	for _, tc := range []struct {
		kind, region, date, name string
		up, known                bool
	}{
		{"301", "cn_gf01", "2023-08-16 07:00:00", "林尼", true, true},
		{"400", "cn_qd01", "2023-08-16 07:00:00", "夜兰", true, true},
		{"301", "cn_gf01", "2023-08-16 07:00:00", "迪卢克", false, true},
		{"302", "cn_gf01", "2023-08-16 07:00:00", "最初的大魔术", true, true},
		{"302", "cn_gf01", "2023-08-16 07:00:00", "天空之翼", false, true},
		{"301", "cn_gf01", "2023-09-05 17:59:00", "林尼", true, true},
		{"301", "cn_gf01", "2023-09-05 18:00:00", "林尼", false, true},
		{"301", "cn_gf01", "2019-01-01 00:00:00", "林尼", false, false},
		{"301", "cn_gf01", "2030-01-01 00:00:00", "林尼", false, false},
		{"301", "os_asia", "2023-08-16 07:00:00", "林尼", false, false},
		{"500", "cn_gf01", "2023-08-16 07:00:00", "林尼", false, false},
		{"200", "cn_gf01", "2023-08-16 07:00:00", "迪卢克", false, false},
	} {
		up, known := GenshinUP(tc.kind, tc.region, Object{"rank_type": "5", "name": tc.name, "time": tc.date})
		if up != tc.up || known != tc.known {
			t.Errorf("%+v got up=%v known=%v", tc, up, known)
		}
	}
	// Validate the embedded data actually used by the matcher, including gaps
	// and overlaps that could otherwise silently mislabel history.
	var previous time.Time
	for _, p := range genshinBanners {
		from, e := time.Parse("2006-01-02 15:04:05", p.From)
		if e != nil {
			t.Fatal(e)
		}
		to, e := time.Parse("2006-01-02 15:04:05", p.To)
		if e != nil {
			t.Fatal(e)
		}
		if from.After(to) || !from.After(previous) || len(p.Characters) == 0 || len(p.Weapons) == 0 {
			t.Fatalf("invalid banner period %+v", p)
		}
		previous = to
	}
}
