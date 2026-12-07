package account

import (
	"fmt"
	"testing"
	"time"
)

func estimateID(stamp string) string {
	t, _ := time.ParseInLocation("2006-01-02 15:04:05", stamp, time.FixedZone("CN", 8*3600))
	return fmt.Sprintf("%d000000001", t.Unix()+600)
}
func TestStarRailIDEstimate(t *testing.T) {
	for _, tc := range []struct{ stamp, version string }{
		{"2026-12-06 12:00:00", "4.7"},
		{"2026-11-11 09:00:00", ""},
		{"2026-11-11 10:00:00", ""},
		{"2026-11-11 11:00:00", "4.7"},
	} {
		label, v := StarRailIDEstimate("prod_gf_cn", estimateID(tc.stamp))
		if label == "" || v != tc.version {
			t.Fatalf("%s: %q %q", tc.stamp, label, v)
		}
	}
	for _, id := range []string{"", "123", "1796590000000000000", "179659000000000000x", estimateID("2035-01-01 12:00:00")} {
		if label, _ := StarRailIDEstimate("prod_gf_cn", id); label != "" {
			t.Fatalf("unexpected estimate for %q", id)
		}
	}
	if label, _ := StarRailIDEstimate("prod_official_usa", estimateID("2026-12-06 12:00:00")); label != "" {
		t.Fatal("wrong region")
	}
}
func TestStarRailEstimatePresentationOnly(t *testing.T) {
	id := estimateID("2026-12-06 12:00:00")
	original := Object{"id": id, "item": Object{"item_id": "1001"}}
	pool := StarPool{Type: StarRailPools()[0], FiveStar: []Object{original}}
	snap := &Snapshot{Role: Role{Region: "prod_gf_cn"}}
	row := StarRailRecordsWithTimes(snap, &pool)[0]
	if row["time"] != nil || row["estimated_time"] == nil || row["estimated_version"] != "4.7" {
		t.Fatalf("wrong presentation: %+v", row)
	}
	if original["estimated_time"] != nil {
		t.Fatal("mutated official snapshot")
	}
	original["time"] = "2026-10-05 20:10:00"
	row = StarRailRecordsWithTimes(snap, &pool)[0]
	if row["estimated_time"] != nil || StarRailWishVersion(snap.Role.Region, row) != "4.6" {
		t.Fatal("explicit time lost precedence")
	}
}
