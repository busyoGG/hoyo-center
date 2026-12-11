package desktop

import (
	"context"
	"errors"
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func cultivationFixture(t *testing.T) (*App, *accountUIState, *cultivationUI, *account.CultivationPlan) {
	a, s, _ := profileTestApp(t, "hkrpg")
	a.selectCultivationRole("hkrpg")
	v := &s.game("hkrpg").cultivation
	owned := int64(12)
	art := previewArtwork(t)
	source := account.CultivationSource{CharacterID: "1001", Name: "三月七", Icon: art["三月七"], Level: account.CultivationNode{ID: "1001", Name: "三月七", Icon: art["三月七"], Current: 60, Max: 80}, Skills: []account.CultivationNode{{ID: "1001001", Name: "行迹 #1001001", Icon: art["行迹 #1001001"], Current: 4, Max: 6}, {ID: "1001002", Name: "行迹 #1001002", Icon: art["行迹 #1001002"], Current: 6, Max: 10}}, Queried: time.Now().Unix()}
	target := account.CultivationDefaults(source)
	target.Level = 80
	target.Skills["1001001"] = 6
	p := &account.CultivationPlan{Source: source, Target: target, Calculated: time.Now().Unix(), Materials: []account.CultivationMaterial{{ID: "2", Name: "信用点", Icon: art["信用点"], Required: 268000}, {ID: "211", Name: "漫游指南", Icon: art["漫游指南"], Required: 139, Owned: &owned}, {ID: "111", Name: "风雪之角", Icon: art["风雪之角"], Required: 20}}}
	return a, s, v, p
}
func TestCultivationRoleFailureSaveAndBackup(t *testing.T) {
	a, s, v, p := cultivationFixture(t)
	r := v.book.Role
	aid := v.book.AccountID
	_, gen := v.action.begin(context.Background())
	a.acceptCultivation("hkrpg", v.identity, aid, r, gen, &p.Source, nil, nil)
	v.target = cloneCultivationTarget(p.Target)
	_, gen = v.action.begin(context.Background())
	a.acceptCultivation("hkrpg", v.identity, aid, r, gen, nil, p, nil)
	if v.result != p {
		t.Fatal("missing compute")
	}
	a.saveCultivation("hkrpg")
	if len(v.book.Plans) != 1 {
		t.Fatal("save failed")
	}
	_, gen = v.action.begin(context.Background())
	a.acceptCultivation("hkrpg", v.identity, aid, r, gen, nil, nil, errors.New("offline"))
	if v.result != p || !strings.Contains(v.message, "保留") {
		t.Fatal("failure lost result")
	}
	old := v.identity
	_, gen = v.action.begin(context.Background())
	g := s.game("hkrpg")
	other := r
	other.GameUID = "200000000"
	g.roles = append(g.roles, other)
	g.selected = accountRoleLabel(other)
	a.selectCultivationRole("hkrpg")
	a.acceptCultivation("hkrpg", old, aid, r, gen, nil, p, nil)
	if v.result != nil || len(v.book.Plans) != 0 {
		t.Fatal("late reply leak")
	}
	g.selected = accountRoleLabel(r)
	a.selectCultivationRole("hkrpg")
	if len(v.book.Plans) != 1 {
		t.Fatal("not persisted")
	}
	a.openCultivation("hkrpg", "")
	a.openAccount("hkrpg")
	if s.cultivation {
		t.Fatal("route leak")
	}
	v.action.busy = true
	if a.backupBusyReason() == "" {
		t.Fatal("restore allowed during request")
	}
	v.action.busy = false
	s.session = nil
	s.web = nil
	a.selectCultivationRole("hkrpg")
	if v.identity != "" || v.book != nil {
		t.Fatal("logout leak")
	}
}
func TestCultivationLayoutPreview(t *testing.T) {
	for _, mode := range []string{"dark", "light"} {
		for _, width := range []int{620, 1120} {
			a, _, v, p := cultivationFixture(t)
			a.theme.Mode = mode
			v.source = &p.Source
			v.target = cloneCultivationTarget(p.Target)
			v.result = p
			v.book.Plans = []account.CultivationPlan{*p}
			tester := ui.NewTester(func() {
				a.colors()
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24), style.Gap(14), style.Background(style.Palette.Background)).Children(func() {
					ui.Text("演示数据 · 非真实账号养成目标").Style(style.FontSize(12))
					a.renderCultivation("hkrpg")
				})
			}, float32(width), 1450)
			if !tester.HasText("角色养成计划") || !tester.HasText("全部计划 · 材料需求汇总") {
				t.Fatal("page missing")
			}
			if dir := os.Getenv("HOYO_CULTIVATION_PREVIEW"); dir != "" {
				os.MkdirAll(dir, 0700)
				name := mode + "-wide.png"
				if width == 620 {
					name = mode + "-narrow.png"
				}
				f, e := os.Create(filepath.Join(dir, name))
				if e != nil {
					t.Fatal(e)
				}
				e = png.Encode(f, tester.Image())
				f.Close()
				if e != nil {
					t.Fatal(e)
				}
			}
		}
	}
}
