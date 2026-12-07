package desktop

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestCharacterRankLayout(t *testing.T) {
	for _, code := range []string{"hk4e", "hkrpg", "nap"} {
		a, s, r := profileTestApp(t, code)
		demoProfileData(a, s, r, code)
		a.openCharacters(code)
		tt := ui.NewTester(func(c *ui.Context) { ui.Column(c).Fill().Gap(12).Children(func() { a.renderCharacters(c, code) }) }, 850, 1100)
		badge, ok := tt.Find(characterRankLabel(code) + " 1")
		if !ok {
			t.Fatal(tt.Texts())
		}
		level, _ := tt.Find("Lv. 80")
		name, ok := tt.Find(s.game(code).profile.cache["characters"].Characters[0].Name)
		if !ok {
			t.Fatal("missing character name")
		}
		if name.Y+name.H > level.Y || level.Y+level.H > badge.Y || badge.X != name.X || name.X != level.X {
			t.Fatal("name, level and rank must form a right-hand column in that order", badge, name, level)
		}
		icon, ok := tt.Find(firstRune(s.game(code).profile.cache["characters"].Characters[0].Name))
		if !ok || icon.X >= name.X {
			t.Fatal("portrait must be left of character text", icon, name)
		}
		s.game(code).profile.selected = "1001"
		tt.Frame()
		badge, ok = tt.Find(characterRankLabel(code) + " 1")
		if !ok {
			t.Fatal(tt.Texts())
		}
		level, _ = tt.Find("Lv. 80")
		if badge.Y >= level.Y || badge.X < 600 {
			t.Fatal("detail badge not upper right", badge, level)
		}
	}
}
