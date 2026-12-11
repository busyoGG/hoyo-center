package account

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestCultivationProductionAcceptance(t *testing.T) {
	if os.Getenv("HOYO_CULTIVATION_ACCEPT") != "1" {
		t.Skip("explicit read-only acceptance")
	}
	v := NewVault()
	w, s, e := v.Load()
	noError(t, e)
	c := NewClientWithVault(v)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	roles, e := c.AppRoles(ctx, s)
	noError(t, e)
	seen := map[string]bool{}
	for _, r := range roles {
		if seen[r.GameBiz] || !CultivationSupported(r.GameBiz) {
			continue
		}
		seen[r.GameBiz] = true
		id := "10000002"
		if r.GameBiz == "hkrpg_cn" {
			id = "1001"
		}
		source, e := c.FetchCultivationSource(ctx, w, s, r, id)
		if e != nil {
			t.Fatal(r.GameBiz, "source", e)
		}
		target := CultivationDefaults(*source)
		target.Level = source.Level.Max
		changed := false
		for _, n := range source.Skills {
			if n.Current < n.Max {
				target.Skills[n.ID] = n.Current + 1
				changed = true
				break
			}
		}
		require(t, changed, "no valid upgrade target")
		plan, e := c.ComputeCultivation(ctx, w, s, r, id, target)
		if e != nil {
			t.Fatal(r.GameBiz, "compute", e)
		}
		require(t, len(plan.Materials) > 0, "missing material cost")
		store := CultivationStore{Root: t.TempDir()}
		noError(t, store.Save(&CultivationBook{Version: 1, AccountID: s.aid, Role: r, Plans: []CultivationPlan{*plan}}))
		loaded, e := store.Load(s.aid, r)
		noError(t, e)
		t.Log(r.GameBiz, "source/compute/persist verified", "skills", len(source.Skills), "materials", len(loaded.Plans[0].Materials))
	}
}
