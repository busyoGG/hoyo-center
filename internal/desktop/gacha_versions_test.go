package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/account"
	"testing"
)

func TestGachaVersionGrouping(t *testing.T) {
	rows := []account.Object{{"id": "new", "time": "2026-12-06 12:00:00"}, {"id": "old", "time": "2026-10-20 12:00:00"}, {"id": "unknown", "time": "2035-01-01 00:00:00"}}
	groups := genshinVersionGroups(rows, "cn_gf01")
	if len(groups) != 3 || groups[0].version != "7.2" || groups[1].version != "7.1" || groups[2].version != "" {
		t.Fatalf("incorrect groups: %+v", groups)
	}
	if len(genshinVersionGroups(rows, "os_asia")) != 1 {
		t.Fatal("CN schedule used for unsupported region")
	}
	if !gachaVersionNewer("4.10.0", "4.9.0") {
		t.Fatal("incorrect version sort")
	}
	cards := []account.Object{{"gacha_id": "one", "version": "4.9.0"}, {"gacha_id": "two", "version": "4.10.0"}}
	history := []account.Object{{"id": "explicit", "version": "4.9.0"}, {"id": "linked", "gacha_id": "two"}, {"id": "unmapped", "version_id": "two"}}
	groups = starVersionGroups(history, cards)
	if len(groups) != 3 || groups[0].version != "4.10.0" || groups[0].rows[0]["id"] != "linked" || groups[2].rows[0]["id"] != "unmapped" {
		t.Fatalf("incorrect star mapping: %+v", groups)
	}
	if len(groups[0].cards) != 1 || len(groups[1].cards) != 1 {
		t.Fatal("version summary lost")
	}
	cards = append(cards, account.Object{"gacha_id": "three", "version": "4.10.0"})
	if g := starVersionGroups(history, cards); len(g) != 3 || len(g[0].cards) != 2 {
		t.Fatal("duplicate version sections")
	}
}
