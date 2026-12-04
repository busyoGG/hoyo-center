package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestGenshinIntervalsAndCollapsedDataNotes(t *testing.T) {
	rows := []account.Object{{"id": "1", "name": "首个五星", "rank_type": "5"}, {"id": "2", "name": "三星测试物品", "rank_type": "3"}, {"id": "3", "name": "四星测试物品", "rank_type": "4"}, {"id": "4", "name": "第二个五星", "rank_type": "5"}, {"id": "5", "rank_type": "3"}}
	s := summarizeGenshin(rows)
	if s.total != 5 || s.five != 2 || s.current != 1 || s.average != "3.0" || s.fiveRows[0]["interval_complete"] != false {
		t.Fatalf("wrong summary %+v", s)
	}
	if genshinArtNames()["神里绫华"] == "" {
		t.Fatal("missing character portrait mapping")
	}
	a, state := accountFixture(t)
	_, state.session = accountFixtureCredentials(t)
	g := state.game("hk4e")
	g.snapshot = &account.Snapshot{Kind: account.GenshinRecords, Role: account.Role{GameUID: "100"}, GenshinPools: []account.GenshinPool{{Type: "301", Records: rows, Complete: true}}}
	tt := ui.NewTester(func(c *ui.Context) { a.renderAccountPage(c, "hk4e") }, 1100, 1600)
	if !tt.HasText("祈愿记录") && !tt.HasText("原神 · 祈愿记录") {
		t.Fatal("missing record page")
	}
	if !tt.HasText("首个五星") || !tt.HasText("第二个五星") || !tt.HasText("同步祈愿记录") {
		t.Fatal("missing pulls")
	}
	if tt.HasText("三星测试物品") || tt.HasText("四星测试物品") || tt.HasText("四星数量") {
		t.Fatal("lower rarity records leaked into five-star-only page")
	}
	if len(g.snapshot.GenshinPools[0].Records) != 5 {
		t.Fatal("hidden records removed from stored data")
	}
	if state.showDataNotes {
		t.Fatal("notes must start collapsed")
	}
	if err := tt.Click("数据说明"); err != nil {
		t.Fatal(err)
	}
	if !state.showDataNotes {
		t.Fatal("notes not expandable")
	}
}
