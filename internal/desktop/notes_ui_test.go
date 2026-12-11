package desktop

import (
	"context"
	"errors"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNotesRoleIsolationAndFailure(t *testing.T) {
	a := &App{}
	defer delete(accountUIs, a)
	s := newAccountUI()
	_, s.session = accountFixtureCredentials(t)
	s.store = account.NewSnapshotStore(t.TempDir())
	accountUIs[a] = s
	r := account.Role{GameBiz: "hkrpg_cn", GameUID: "100", Region: "prod_gf_cn"}
	g := s.game("hkrpg")
	g.roles = []account.Role{r}
	g.selected = accountRoleLabel(r)
	a.selectNoteRole("hkrpg")
	snap := &account.Chronicle{Version: 1, AccountID: "123", Role: r, Section: "notes", Updated: time.Now().Unix(), Notes: []account.NoteEntry{{Label: "开拓力", Value: "100 / 300"}}}
	_, gen := g.notes.action.begin(context.Background())
	a.acceptNotes("hkrpg", g.notes.identity, "123", r, gen, snap, nil)
	if g.notes.snapshot != snap {
		t.Fatal("snapshot not accepted")
	}
	_, gen = g.notes.action.begin(context.Background())
	a.acceptNotes("hkrpg", g.notes.identity, "123", r, gen, nil, errors.New("offline"))
	if g.notes.snapshot != snap || g.notes.message == "" {
		t.Fatal("failure discarded cache")
	}
	identity := g.notes.identity
	_, gen = g.notes.action.begin(context.Background())
	other := r
	other.GameUID = "200"
	g.roles = append(g.roles, other)
	g.selected = accountRoleLabel(other)
	a.selectNoteRole("hkrpg")
	a.acceptNotes("hkrpg", identity, "123", r, gen, snap, nil)
	if g.notes.snapshot != nil {
		t.Fatal("late result leaked across roles")
	}
	s.session = nil
	a.selectNoteRole("hkrpg")
	if g.notes.identity != "" || g.notes.snapshot != nil {
		t.Fatal("logout retained notes")
	}
}
func TestNotesDetailPreview(t *testing.T) {
	out := os.Getenv("HOYO_NOTES_PREVIEW")
	if out == "" {
		t.Skip("explicit preview")
	}
	for _, code := range []string{"hk4e", "hkrpg", "nap"} {
		a := &App{}
		s := newAccountUI()
		s.initialized = true
		_, s.session = accountFixtureCredentials(t)
		s.web, s.session = accountFixtureCredentials(t)
		s.store = account.NewSnapshotStore(t.TempDir())
		accountUIs[a] = s
		biz := map[string]string{"hk4e": "hk4e_cn", "hkrpg": "hkrpg_cn", "nap": "nap_cn"}[code]
		r := account.Role{GameBiz: biz, GameUID: "100000000", Region: "prod_gf_cn", Nickname: "演示角色", RegionName: "演示服务器"}
		g := s.game(code)
		g.roles = []account.Role{r}
		g.selected = accountRoleLabel(r)
		a.selectNoteRole(code)
		entries := map[string][]account.NoteEntry{
			"hk4e":  {{Label: "原粹树脂", Value: "120 / 200"}, {Label: "每日委托", Value: "4 / 4"}, {Label: "洞天宝钱", Value: "1680 / 2400"}, {Label: "探索派遣", Value: "5 项完成 · 0 项进行中"}},
			"hkrpg": {{Label: "开拓力", Value: "180 / 300"}, {Label: "后备开拓力", Value: "600"}, {Label: "每日实训", Value: "500 / 500"}, {Label: "模拟宇宙积分", Value: "14000 / 14000"}, {Label: "历战余响剩余", Value: "3 / 3"}},
			"nap":   {{Label: "电量", Value: "160 / 240"}, {Label: "每日活跃", Value: "300 / 400"}, {Label: "刮刮卡", Value: "已完成"}, {Label: "录像店", Value: "营业中"}},
		}[code]
		for i := range entries {
			var current, maximum int64
			if n, _ := fmt.Sscanf(entries[i].Value, "%d / %d", &current, &maximum); n == 2 {
				entries[i].Current = &current
				entries[i].Max = &maximum
			}
		}
		g.notes.snapshot = &account.Chronicle{Version: 1, AccountID: "123", Role: r, Section: "notes", Updated: time.Now().Unix(), Notes: entries}
		view := func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(25), style.Gap(18), style.Background(style.Palette.Background)).Children(func() {
				ui.Text("游戏详情 · "+noteTitle(code)).Style(style.FontSize(23), style.FontWeight(style.Bold))
				ui.Text("演示数据 · 仅预览布局，非真实账号便笺").Style(style.FontSize(13), style.TextColor(style.Hex("#eaaa55")))
				a.renderNotes(code)
			})
		}
		width, height := 1050, 520
		if os.Getenv("HOYO_NOTES_NARROW") == "1" {
			width, height = 620, 900
		}
		tt := ui.NewTester(view, float32(width), float32(height))
		if err := os.MkdirAll(out, 0755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(out, code+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		delete(accountUIs, a)
	}
}
