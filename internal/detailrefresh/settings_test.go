package detailrefresh

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetailRefreshPreferences(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	s, e := Load(p)
	if e != nil || len(s.Games) != 5 {
		t.Fatal(s, e)
	}
	for _, g := range s.Games {
		if g.Enabled || g.Minutes != 30 {
			t.Fatal(g)
		}
	}
	s.Games["hkrpg"] = Game{Enabled: true, Minutes: 17}
	if e = Save(p, s); e != nil {
		t.Fatal(e)
	}
	got, e := Load(p)
	if e != nil || got.Games["hkrpg"].Minutes != 17 || !got.Games["hkrpg"].Enabled || got.Games["nap"].Enabled {
		t.Fatal(got, e)
	}
	for _, n := range []int{-1, 0, 4, 1441} {
		if Validate(Game{Minutes: n}) == nil {
			t.Fatal(n)
		}
	}
	os.WriteFile(p, []byte("bad json"), 0600)
	got, e = Load(p)
	if e == nil || got.Games["hkrpg"].Enabled {
		t.Fatal(got, e)
	}
}
