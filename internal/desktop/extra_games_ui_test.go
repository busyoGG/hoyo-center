package desktop

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/busyoGG/hoyo-center/internal/updater"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func extraGamesDemo(t *testing.T, code string) (*App, *accountUIState) {
	a, s, r := profileTestApp(t, code)
	a.Games = append(a.Games, updater.Game{Code: code, Name: account.Game(code).Name})
	a.SelectedCode = code
	v := &s.game(code).profile
	stats := []account.ProfileStat{{Label: "活跃天数", Value: "1080"}, {Label: "成就达成", Value: "620"}, {Label: "已拥有装甲", Value: "56"}, {Label: "武器收集", Value: "120"}, {Label: "圣痕收集", Value: "210"}}
	ch := account.CharacterItem{ID: "101", Name: "演示女武神", Level: "80", Rank: "5", Details: true, Weapon: &account.CharacterGear{Name: "演示武器", Level: "50"}, Gear: []account.CharacterGear{{Name: "演示圣痕", Level: "50", Slot: "上"}}}
	if code == "hyg" {
		stats = []account.ProfileStat{{Label: "累计登录天数", Value: "36"}, {Label: "等级", Value: "28"}, {Label: "星球树等级", Value: "12"}, {Label: "最近成就分数", Value: "360"}, {Label: "图鉴分数", Value: "280"}}
		ch = account.CharacterItem{ID: "101", Name: "演示居民", Rank: "5", Details: true, Properties: []account.ProfileStat{{Label: "好感等级", Value: "5"}}}
	}
	if path := os.Getenv("HOYO_EXTRA_ART"); path != "" {
		var art map[string]struct{ Name, Icon, Path string }
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		if e = json.Unmarshal(b, &art); e != nil {
			t.Fatal(e)
		}
		x := art[code]
		data, e := os.ReadFile(x.Path)
		if e != nil {
			t.Fatal(e)
		}
		img, e := ui.DecodeBitmap(data)
		if e != nil {
			t.Fatal(e)
		}
		ch.Name, ch.Icon = x.Name, x.Icon
		gachaArt.Lock()
		gachaArt.images[x.Icon] = img
		gachaArt.Unlock()
	}
	snap := func(section string) *account.Chronicle {
		return &account.Chronicle{Version: 1, AccountID: s.session.AccountID(), Role: r, Section: section, Updated: time.Now().Unix()}
	}
	overview := snap("overview")
	overview.Overview = stats
	v.cache["overview"] = overview
	chars := snap("characters")
	for i := 0; i < 4; i++ {
		clone := ch
		clone.ID = strconv.Itoa(101 + i)
		chars.Characters = append(chars.Characters, clone)
	}
	v.cache["characters"] = chars
	detail := snap("character-101")
	detail.Characters = []account.CharacterItem{ch}
	v.cache["character-101"] = detail
	if code == "bh3" {
		a.selectNoteRole(code)
		n := int64(128)
		m := int64(240)
		seconds := int64(3600)
		notes := snap("notes")
		notes.Notes = []account.NoteEntry{{Label: "体力", Value: "128 / 240", Current: &n, Max: &m, RecoverySeconds: &seconds}, {Label: "每日使命", Value: "300 / 600"}, {Label: "往世乐土", Value: "10000 / 20000", Deadline: time.Now().Add(2 * time.Hour).Unix()}}
		s.game(code).notes.snapshot = notes
	}
	return a, s
}
func TestNewGameUIAndIsolation(t *testing.T) {
	for _, code := range []string{"bh3", "hyg"} {
		t.Run(code, func(t *testing.T) {
			a, s := extraGamesDemo(t, code)
			tt := ui.NewTester(func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(12)).Children(func() { a.renderOverview(code); a.renderNotes(code); a.renderGameShortcuts(code) })
			}, 720, 1100)
			if !tt.HasText(characterListLabel(code) + " ›") {
				t.Fatal("new character entry missing")
			}
			if tt.HasText("跃迁统计") || tt.HasText("祈愿记录") || tt.HasText("调频统计") {
				t.Fatal("gacha leaked")
			}
			a.openCharacters(code)
			g := s.game(code)
			g.profile.selected = "101"
			tt = ui.NewTester(func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(12)).Children(func() { a.renderCharacters(code) })
			}, 720, 1100)
			if code == "hyg" && (tt.HasText("技能") || tt.HasText("武器") || strings.Contains(strings.Join(tt.Texts(), " "), "Lv.")) {
				t.Fatal("resident contains fabricated combat fields")
			}
			a.clearAccountGames(code)
			if len(g.profile.cache) != 0 || g.notes.snapshot != nil || len(g.roles) != 0 {
				t.Fatal("credential clear retained new game data")
			}
		})
	}
}
func TestExtraGamePreviews(t *testing.T) {
	out := os.Getenv("HOYO_EXTRA_PREVIEW")
	if out == "" {
		t.Skip("explicit demo preview")
	}
	if e := os.MkdirAll(out, 0755); e != nil {
		t.Fatal(e)
	}
	for _, code := range []string{"bh3", "hyg"} {
		a, s := extraGamesDemo(t, code)
		for _, width := range []int{1060, 620} {
			for _, page := range []string{"overview", "characters", "detail"} {
				g := s.game(code)
				g.profile.selected = ""
				if page == "detail" {
					g.profile.selected = "101"
				}
				view := func() {
					ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(22), style.Gap(18)).Children(func() {
						ui.Text("演示数据 · 非真实账号读数").Style(style.FontSize(13), style.TextColor(style.Hex("#e8be7c")))
						ui.Text(account.Game(code).Name).Style(style.FontSize(25), style.FontWeight(style.Bold))
						switch page {
						case "overview":
							a.renderOverview(code)
							a.renderNotes(code)
							a.renderGameShortcuts(code)
						case "characters", "detail":
							a.renderCharacters(code)
						}
					})
				}
				tt := ui.NewTester(view, float32(width), 1050)
				suffix := "wide"
				if width == 620 {
					suffix = "narrow"
				}
				f, e := os.Create(filepath.Join(out, code+"-"+page+"-"+suffix+".png"))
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
