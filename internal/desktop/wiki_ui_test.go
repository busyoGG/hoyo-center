package desktop

import (
	"encoding/json"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/wiki"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWikiNavigationAndRetainedContent(t *testing.T) {
	a, _ := launchFixture(t)
	defer delete(accountUIs, a)
	a.openWiki("hk4e", "")
	v := a.wikiPages["hk4e"]
	v.directory = wiki.Listing{Categories: []wiki.Category{{ID: "25", Name: "角色"}, {ID: "5", Name: "武器"}}}
	v.category = "25"
	v.listing = wiki.Listing{Entries: []wiki.Entry{{ID: "5", Name: "测试角色"}}}
	v.attempted["category/25"] = true
	tt := ui.NewTester(func() { a.renderWiki("hk4e") }, 840, 900)
	if !tt.HasText("角色") || !tt.HasText("测试角色") {
		t.Fatal(tt.Texts())
	}
	if e := tt.Click("测试角色"); e != nil {
		t.Fatal(e)
	}
	if v.entry != "5" {
		t.Fatal("entry not selected")
	}
	if e := tt.Click("返回词条列表"); e != nil {
		t.Fatal(e)
	}
	if v.entry != "" || len(v.listing.Entries) != 1 {
		t.Fatal("list lost")
	}
	if e := tt.Click("‹ 返回游戏详情"); e != nil {
		t.Fatal(e)
	}
	if a.wikiGame != "" {
		t.Fatal("did not close")
	}
	a.openWiki("hkrpg", "三月七")
	if a.wikiPages["hkrpg"].queryUsed != "三月七" || a.wikiPages["hk4e"].category != "25" {
		t.Fatal("game state mixed")
	}
}
func TestWikiPublicPreview(t *testing.T) {
	dir := os.Getenv("HOYO_WIKI_PREVIEW")
	src := os.Getenv("HOYO_WIKI_REPLAY")
	if dir == "" || src == "" {
		t.Skip("explicit captured public Wiki preview")
	}
	os.MkdirAll(dir, 0700)
	previewArtwork(t)
	for _, mode := range []string{"light", "dark"} {
		for _, width := range []int{620, 1100} {
			for _, page := range []string{"list", "detail"} {
				a, _ := launchFixture(t)
				a.theme.Mode = mode
				a.openWiki("hk4e", "")
				v := a.wikiPages["hk4e"]
				v.category = "25"
				v.directory = wiki.Listing{Categories: []wiki.Category{{ID: "25", Name: "角色"}, {ID: "5", Name: "武器"}, {ID: "218", Name: "圣遗物"}, {ID: "13", Name: "背包材料"}}}
				b, e := os.ReadFile(filepath.Join(src, "ys_obc-items.json"))
				if e != nil {
					t.Fatal(e)
				}
				var env struct {
					Data struct {
						List []struct {
							List []struct {
								ID                   int64 `json:"content_id"`
								Title, Icon, Summary string
							}
						}
					}
				}
				if e = json.Unmarshal(b, &env); e != nil {
					t.Fatal(e)
				}
				for _, x := range env.Data.List[0].List[:8] {
					v.listing.Entries = append(v.listing.Entries, wiki.Entry{ID: fmt.Sprint(x.ID), Name: x.Title, Icon: x.Icon, Summary: x.Summary})
				}
				v.listing.Updated = time.Now().Unix()
				if page == "detail" {
					b, e = os.ReadFile(filepath.Join(src, "genshin-entry.json"))
					if e != nil {
						t.Fatal(e)
					}
					var x struct{ Data map[string]any }
					json.Unmarshal(b, &x)
					doc, e := wiki.ParseDocument(x.Data)
					if e != nil {
						t.Fatal(e)
					}
					doc.Updated = time.Now().Unix()
					v.document = &doc
					v.entry = doc.ID
					v.expanded = map[int]bool{0: true, 1: true}
				}
				tt := ui.NewTester(func() {
					a.colors()
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
						ui.Text("界面预览 · 公开 Wiki 响应 · 非账号数据").Style(s.FontSize(11), s.Padding(8, 24))
						a.renderWiki("hk4e")
					})
				}, float32(width), 1150)
				tt.Frame()
				tt.Frame()
				f, e := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%s-%d.png", mode, page, width)))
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
	}
}
