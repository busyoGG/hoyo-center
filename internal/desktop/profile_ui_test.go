package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/busyoGG/hoyo-center/internal/updater"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func profileTestApp(t *testing.T, code string) (*App, *accountUIState, account.Role) {
	t.Helper()
	a := fixtureApp(t)
	a.theme.Mode = "dark"
	s := newAccountUI()
	s.initialized = true
	s.web, s.session = accountFixtureCredentials(t)
	s.store = account.NewSnapshotStore(t.TempDir())
	accountUIs[a] = s
	t.Cleanup(func() { delete(accountUIs, a); delete(launchUIs, a) })
	r := account.Role{GameBiz: account.Game(code).Biz, GameUID: "100000000", Region: "prod_gf_cn", Nickname: "演示账号", RegionName: "演示服务器"}
	g := s.game(code)
	g.roles = []account.Role{r}
	g.selected = accountRoleLabel(r)
	a.selectProfileRole(code)
	return a, s, r
}
func TestProfileRoleIsolationAndFailure(t *testing.T) {
	for _, code := range []string{"hk4e", "hkrpg", "nap", "bh3", "hyg"} {
		t.Run(code, func(t *testing.T) {
			a, s, r := profileTestApp(t, code)
			g := s.game(code)
			v := &g.profile
			aid := chronicleAccountID(s, code)
			snap := &account.Chronicle{Version: 1, AccountID: aid, Role: r, Section: "overview", Updated: time.Now().Unix(), Overview: []account.ProfileStat{{Label: "活跃天数", Value: "100"}}}
			_, gen := v.action.begin(context.Background())
			a.acceptProfile(code, "overview", v.identity, aid, r, gen, snap, nil)
			if v.cache["overview"] != snap {
				t.Fatal("cache not accepted")
			}
			_, gen = v.action.begin(context.Background())
			a.acceptProfile(code, "overview", v.identity, aid, r, gen, nil, errors.New("offline"))
			if v.cache["overview"] != snap || !strings.Contains(v.messages["overview"], "缓存保留") {
				t.Fatal("failure lost cache")
			}
			gate := &account.VerificationRequired{APIError: &account.APIError{Operation: "index", Code: 1034}}
			_, gen = v.action.begin(context.Background())
			a.acceptProfile(code, "overview", v.identity, aid, r, gen, nil, gate)
			if v.verification != gate || v.cache["overview"] != snap {
				t.Fatal("gate lost")
			}
			oldIdentity := v.identity
			_, gen = v.action.begin(context.Background())
			other := r
			other.GameUID = "200000000"
			g.roles = append(g.roles, other)
			g.selected = accountRoleLabel(other)
			a.selectProfileRole(code)
			a.acceptProfile(code, "overview", oldIdentity, aid, r, gen, snap, nil)
			if v.cache["overview"] != nil || v.verification != nil {
				t.Fatal("late reply leaked")
			}
			g.selected = accountRoleLabel(r)
			a.loadProfileSection(code, "overview")
			if v.cache["overview"] == nil || v.cache["overview"].Overview[0].Value != "100" {
				t.Fatal("persisted cache lost")
			}
			_, gen = v.action.begin(context.Background())
			bad := *snap
			bad.Role = other
			a.acceptProfile(code, "overview", v.identity, aid, r, gen, &bad, nil)
			if v.cache["overview"].Role.GameUID != r.GameUID {
				t.Fatal("wrong identity accepted")
			}
			s.web = nil
			s.session = nil
			a.selectProfileRole(code)
			if v.identity != "" || len(v.cache) != 0 {
				t.Fatal("logout retained profile")
			}
		})
	}
}
func demoProfileData(a *App, s *accountUIState, r account.Role, code string) {
	v := &s.game(code).profile
	aid := chronicleAccountID(s, code)
	now := time.Now().Unix()
	v.cache["overview"] = &account.Chronicle{Version: 1, AccountID: aid, Role: r, Section: "overview", Updated: now, Overview: []account.ProfileStat{{Label: "活跃天数", Value: "386"}, {Label: "成就达成", Value: "728"}, {Label: "已拥有角色", Value: "42"}, {Label: "战利品开启", Value: "1,532"}, {Label: "随宠款式", Value: "8"}}}
	names := map[string][]string{"hk4e": {"神里绫华", "雷电将军", "纳西妲", "钟离", "珊瑚宫心海", "夜兰"}, "hkrpg": {"三月七", "丹恒", "姬子", "瓦尔特", "布洛妮娅", "希儿"}, "nap": {"安比", "妮可", "比利", "猫又", "莱卡恩", "艾莲"}}[code]
	chars := []account.CharacterItem{}
	for i, name := range names {
		chars = append(chars, account.CharacterItem{ID: []string{"1001", "1002", "1003", "1004", "1005", "1006"}[i], Name: name, Level: "80", Rank: "1", Rarity: "5"})
	}
	v.cache["characters"] = &account.Chronicle{Version: 1, AccountID: aid, Role: r, Section: "characters", Updated: now, Characters: chars}
	ch := chars[0]
	ch.Details = true
	ch.Weapon = &account.CharacterGear{Name: map[string]string{"hk4e": "雾切之回光", "hkrpg": "记忆中的模样", "nap": "德玛拉电池Ⅱ型"}[code], Level: "80", Rank: "2", Properties: []account.ProfileStat{{Label: "基础攻击力", Value: "476"}, {Label: "效果命中", Value: "24%"}}}
	ch.Gear = []account.CharacterGear{{Name: map[string]string{"hk4e": "冰风迷途的勇士 · 花", "hkrpg": "晨昏交界的翔鹰 · 头部", "nap": "震星迪斯科 · Ⅰ"}[code], Level: "15", Slot: "1", Properties: []account.ProfileStat{{Label: "生命值", Value: "705"}, {Label: "暴击率", Value: "6.4%"}}}, {Name: map[string]string{"hk4e": "冰风迷途的勇士 · 羽", "hkrpg": "晨昏交界的翔鹰 · 手部", "nap": "震星迪斯科 · Ⅱ"}[code], Level: "15", Slot: "2", Properties: []account.ProfileStat{{Label: "攻击力", Value: "352"}, {Label: "速度", Value: "6"}}}}
	ch.Skills = []account.ProfileStat{{Label: "普通攻击", Value: "Lv. 6"}, {Label: "战技 / 特殊技", Value: "Lv. 10"}, {Label: "终结技 / 连携技", Value: "Lv. 10"}}
	ch.Properties = []account.ProfileStat{{Label: "生命值", Value: "3,586"}, {Label: "攻击力", Value: "2,142"}, {Label: "暴击率", Value: "68.5%"}, {Label: "暴击伤害", Value: "152.0%"}}
	v.cache["character-1001"] = &account.Chronicle{Version: 1, AccountID: aid, Role: r, Section: "character-1001", Updated: now, Characters: []account.CharacterItem{ch}}
}
func TestProfileUIRoutingMissingAndGate(t *testing.T) {
	a, s, r := profileTestApp(t, "hkrpg")
	WireFeatures(a)
	demoProfileData(a, s, r, "hkrpg")
	v := &s.game("hkrpg").profile
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(10)).Children(func() { a.renderOverview("hkrpg") })
	}, 800, 800)
	if !tt.HasText("活跃天数") || tt.HasText("战利品开启") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("展开探索与收集统计"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("战利品开启") {
		t.Fatal("did not expand")
	}
	if err := tt.Click("角色信息 ›"); err != nil {
		t.Fatal(err)
	}
	if !s.profile || !s.show || s.chronicle {
		t.Fatal("entry route")
	}
	tt = ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(10)).Children(func() { a.renderCharacters("hkrpg") })
	}, 850, 950)
	if !tt.HasText("三月七") || !tt.HasText("希儿") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("查看角色 ›"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("光锥") || !tt.HasText("遗器") || !tt.HasText("记忆中的模样") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("‹ 返回角色列表"); err != nil {
		t.Fatal(err)
	}
	if v.selected != "" {
		t.Fatal("back")
	}
	v.cache["characters"] = &account.Chronicle{}
	if v.revision != nil {
		v.revision.Set(v.revision.Peek() + 1)
	}
	tt.Frame()
	if !tt.HasText("官方返回的角色列表为空。") {
		t.Fatal("empty state")
	}
	v.cache["characters"] = nil
	if v.revision != nil {
		v.revision.Set(v.revision.Peek() + 1)
	}
	v.verificationKey = "characters"
	v.verification = &account.VerificationRequired{APIError: &account.APIError{Code: 1034}}
	if v.revision != nil {
		v.revision.Set(v.revision.Peek() + 1)
	}
	tt.Frame()
	if !tt.HasText("完成官方验证") {
		t.Fatal("missing gate")
	}
	a.openAccount("hkrpg")
	if s.profile {
		t.Fatal("gacha inherited profile route")
	}
	a.openCharacters("hkrpg")
	a.SelectGame("hk4e")
	if s.show {
		t.Fatal("game switch did not return details")
	}
	a.clearAccountGames("hkrpg")
	if len(v.cache) != 0 || v.verification != nil {
		t.Fatal("auth clear retained profile")
	}
}
func TestProfilePreviews(t *testing.T) {
	out := os.Getenv("HOYO_PROFILE_PREVIEW")
	if out == "" {
		t.Skip("explicit preview")
	}
	os.MkdirAll(out, 0755)
	for _, code := range []string{"hk4e", "hkrpg", "nap"} {
		a, s, r := profileTestApp(t, code)
		WireFeatures(a)
		demoProfileData(a, s, r, code)
		a.SelectedCode = code
		if code == "nap" {
			a.Games = append(a.Games, updater.Game{Code: code, Name: "绝区零", Version: "3.4.0"})
		}
		ls := newLaunchUIState()
		launchUIs[a] = ls
		ls.ready = true
		ls.known[code] = true
		p := launch.ScriptProfile(code)
		p.Name = "默认启动方案"
		ls.profiles[code] = []launch.Profile{p}
		ls.defaults[code] = p.ID

		if path := os.Getenv("HOYO_PROFILE_PREVIEW_ART"); path != "" {
			var art []struct{ Biz, Name, Kind, Icon, Path string }
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(b, &art); err != nil {
				t.Fatal(err)
			}
			var characters, equipment []struct{ Biz, Name, Kind, Icon, Path string }
			for _, e := range art {
				if e.Biz != r.GameBiz {
					continue
				}
				data, err := os.ReadFile(e.Path)
				if err != nil {
					t.Fatal(err)
				}
				bitmap, err := ui.DecodeBitmap(data)
				if err != nil {
					t.Fatal(err)
				}
				gachaArt.Lock()
				gachaArt.images[e.Icon] = bitmap
				gachaArt.Unlock()
				if e.Kind == "角色" {
					characters = append(characters, e)
				} else if e.Kind == "装备" {
					equipment = append(equipment, e)
				}
			}
			profile := &s.game(code).profile
			for i := range profile.cache["characters"].Characters {
				if len(characters) > 0 {
					ch := &profile.cache["characters"].Characters[i]
					e := characters[i%len(characters)]
					ch.Name, ch.Icon = e.Name, e.Icon
				}
			}
			if len(characters) > 0 {
				ch := &profile.cache["character-1001"].Characters[0]
				ch.Name, ch.Icon = characters[0].Name, characters[0].Icon
			}
			if len(equipment) > 0 {
				ch := &profile.cache["character-1001"].Characters[0]
				ch.Weapon.Name, ch.Weapon.Icon = equipment[0].Name, equipment[0].Icon
			}
		}
		s.message = "演示数据 · 非真实账号信息"
		a.OnReady = nil
		save := func(name string, tt *ui.Tester) {
			f, e := os.Create(filepath.Join(out, name+".png"))
			if e != nil {
				t.Fatal(e)
			}
			e = png.Encode(f, tt.Image())
			f.Close()
			if e != nil {
				t.Fatal(e)
			}
		}
		for _, width := range []int{1200, 720} {
			s.show = false
			// Badge is inside the rendered preview so synthetic stats cannot be mistaken for live data.
			view := func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					ui.Text("演示数据 · 非真实账号概览/装备").Style(style.FontSize(12), style.Padding(6), style.TextColor(style.Hex("#e8be7c")))
					a.View()
				})
			}
			save(code+"-overview-"+map[int]string{1200: "wide", 720: "narrow"}[width], ui.NewTester(view, float32(width), 1400))
			a.openCharacters(code)
			s.game(code).profile.selected = ""
			save(code+"-list-"+map[int]string{1200: "wide", 720: "narrow"}[width], ui.NewTester(view, float32(width), 1100))
			s.game(code).profile.selected = "1001"
			save(code+"-detail-"+map[int]string{1200: "wide", 720: "narrow"}[width], ui.NewTester(view, float32(width), 1400))
		}
	}
}
