package account

import (
	"context"
	"os"
	"testing"
	"time"
)

// An explicit acceptance run caches normalized display snapshots only. Skips
// endpoints already requiring official verification; it does not bypass them.
func TestChronicleLiveReadAcceptance(t *testing.T) {
	root := os.Getenv("HOYO_CHRONICLE_LIVE_ROOT")
	if root == "" {
		t.Skip("explicit read-only acceptance")
	}
	web, s, e := NewVault().Load()
	if e != nil || s == nil {
		t.Fatal("existing authorized session unavailable")
	}
	c := NewClient()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	roles, e := c.AppRoles(ctx, s)
	if e != nil {
		t.Fatal(e)
	}
	store := ChronicleStore{Root: root}
	seen := map[string]bool{}
	for _, r := range roles {
		if seen[r.GameBiz] {
			continue
		}
		seen[r.GameBiz] = true
		sections := map[string][]string{"hk4e_cn": {"calendar", "role_combat", "hard_challenge"}, "hkrpg_cn": {"calendar", "challenge_peak"}, "nap_cn": {"calendar", "hadal_info_v2", "hadal_mem_detail_v2"}}[r.GameBiz]
		for _, section := range sections {
			snap, e := c.FetchChronicle(ctx, web, s, r, section, false)
			if e != nil {
				t.Log(r.GameBiz, section, "not verified", e)
				continue
			}
			if e = store.Save(snap); e != nil {
				t.Fatal(e)
			}
			loaded, e := store.Load(snap.AccountID, r, section, false)
			if e != nil {
				t.Fatal(e)
			}
			stages, members, unknown := 0, 0, 0
			for _, s := range loaded.Seasons {
				stages += len(s.Stages)
				for _, stage := range s.Stages {
					for _, team := range stage.Teams {
						members += len(team.Members)
						for _, member := range team.Members {
							if len(member.Name) >= len("角色 #") && member.Name[:len("角色 #")] == "角色 #" {
								unknown++
							}
						}
					}
				}
			}
			t.Log(r.GameBiz, section, "cached items", len(loaded.Items), "seasons", len(loaded.Seasons), "stages", stages, "members", members, "unnamed", unknown)
			time.Sleep(300 * time.Millisecond)
		}
	}
}
