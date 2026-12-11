package desktop

import (
	"strings"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/account"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestGachaRecordBarAndUP(t *testing.T) {
	a := &App{}
	for _, game := range []string{"nap", "hkrpg"} {
		if picture("gacha/"+game+"-up.png") == nil {
			t.Fatalf("missing official UP asset: %s", game)
		}
	}
	for _, tc := range []struct {
		n  int
		up bool
	}{{12, true}, {52, false}, {72, true}, {84, false}} {
		tt := ui.NewTester(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				a.gachaRecord(account.Object{"item_id": "123", "count": tc.n, "is_up": tc.up}, account.Object{"name": "角色名称"}, "count", 90, "hk4e")
			})
		}, 640, 120)
		text := strings.Join(tt.Texts(), " ")
		if !strings.Contains(text, "角色名称") || tt.HasText("UP") != tc.up {
			t.Fatal(text)
		}
	}
	if gachaTone(12, false) == gachaTone(52, false) || gachaTone(52, false) == gachaTone(72, false) || gachaTone(72, false) == gachaTone(84, false) {
		t.Fatal("draw bands must have distinct colors")
	}
	item := account.Object{"item_id": "123", "icon": "https://act-upload.mihoyo.com/portrait.png", "name": "正确角色"}
	pool := account.Object{"cur_item_list": []any{item}}
	if zzzRecordItem(pool, account.Object{"item_id": "123"})["name"] != "正确角色" {
		t.Fatal("icon metadata not matched by item ID")
	}
	if !officialArtURL(gachaIconURL(item)) || officialArtURL("https://evil.test/img") || officialArtURL("https://act-upload.mihoyo.com/a?authkey=secret") {
		t.Fatal("art source must be allowed public CDN without credential URL")
	}
}
