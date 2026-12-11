package account

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Explicit read-only probe. No credential or account identities in the log.
func TestAllGamesReadonlyProbe(t *testing.T) {
	if os.Getenv("HOYO_ALL_GAMES_PROBE") != "1" {
		t.Skip("explicit read-only probe")
	}
	_, s, e := NewVault().Load()
	if e != nil || s == nil {
		t.Fatal("existing App session unavailable")
	}
	c := NewClient()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	h, e := c.authorized(s)
	if e != nil {
		t.Fatal(e)
	}
	d, _, e := c.call(ctx, "App roles", "GET", c.binding+"/binding/api/getUserGameRolesByStoken", nil, nil, h)
	if e != nil {
		t.Fatal(e)
	}
	all := []Role{}
	counts := map[string]int{}
	for _, v := range array(d["list"]) {
		m := object(v)
		biz := text(m["game_biz"])
		counts[biz]++
		if biz == "bh3_cn" || biz == "hyg_cn" {
			all = append(all, Role{GameBiz: biz, GameUID: text(m["game_uid"]), Region: text(m["region"])})
		}
	}
	t.Log("authorized role identifiers/counts only:", counts)
	cookie, e := c.recordCookie(ctx, s)
	if e != nil {
		t.Fatal(e)
	}
	seen := map[string]bool{}
	for _, r := range all {
		if os.Getenv("HOYO_ALL_GAMES_SECTION") == "tools" && r.GameBiz != "bh3_cn" {
			continue
		}
		if seen[r.GameBiz] {
			continue
		}
		seen[r.GameBiz] = true
		sections := []string{"index", "characters", "note", "newAbyssReport", "battleFieldReport", "godWar", "latestOldAbyssReport", "tools"}
		base := "https://act-api-takumi.mihoyo.com/game_record/appv2/honkai3rd/api/"
		if r.GameBiz == "hyg_cn" {
			sections = []string{"index", "npc/basic", "role/basicInfo"}
			base = "https://api-takumi.mihoyo.com/event/game_record_hyg/api/hyg/"
		}
		if filter := os.Getenv("HOYO_ALL_GAMES_SECTION"); filter != "" {
			sections = []string{filter}
		}
		for _, section := range sections {
			q := url.Values{"role_id": {r.GameUID}, "server": {r.Region}}
			if r.GameBiz == "hyg_cn" {
				q = url.Values{"uid": {r.GameUID}, "region": {r.Region}}
			}
			if section == "tools" {
				q = url.Values{}
			}
			h, e := recordHeaders(cookie, q, nil)
			if e != nil {
				t.Fatal(e)
			}
			d, _, e := c.call(ctx, r.GameBiz+" "+section, "GET", base+section, q, nil, h)
			if e != nil {
				t.Log(r.GameBiz, section, e)
				if api, ok := e.(*APIError); ok && (api.Code == 1034 || api.Code == 10035) {
					break
				}
				continue
			}
			t.Log(r.GameBiz, section, "fields", objectKeys(d))
			root := os.Getenv("HOYO_ALL_GAMES_RAW_DIR")
			if root != "" {
				os.MkdirAll(root, 0700)
				b, _ := json.Marshal(d)
				os.WriteFile(filepath.Join(root, r.GameBiz+"-"+strings.ReplaceAll(section, "/", "-")+".json"), b, 0600)
			}
		}
	}
}
func objectKeys(m Object) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestAllGamesProductionReadonly(t *testing.T) {
	if os.Getenv("HOYO_ALL_GAMES_PRODUCTION") != "1" {
		t.Skip("explicit production read-only check")
	}
	w, s, e := NewVault().Load()
	if e != nil || s == nil {
		t.Fatal("existing App session unavailable")
	}
	c := NewClient()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	roles, e := c.AppRoles(ctx, s)
	if e != nil {
		t.Fatal(e)
	}
	store := ChronicleStore{Root: t.TempDir()}
	seen := map[string]bool{}
	for _, r := range roles {
		if (r.GameBiz != "bh3_cn" && r.GameBiz != "hyg_cn") || seen[r.GameBiz] {
			continue
		}
		seen[r.GameBiz] = true
		sections := []string{"overview", "characters"}
		if r.GameBiz == "bh3_cn" {
			sections = append(sections, "notes", "newAbyssReport", "latestOldAbyssReport", "battleFieldReport", "godWar")
		}
		for _, section := range sections {
			v, e := c.FetchChronicle(ctx, w, s, r, section, false)
			if e != nil {
				t.Fatalf("%s %s: %v", r.GameBiz, section, e)
			}
			if e = store.Save(v); e != nil {
				t.Fatal(e)
			}
			if _, e = store.Load(v.AccountID, r, section, false); e != nil {
				t.Fatal(e)
			}
			t.Log(r.GameBiz, section, "official read, normalize, isolated save and load passed")
			if section == "characters" && len(v.Characters) > 0 {
				detail, err := c.FetchChronicle(ctx, w, s, r, "character-"+v.Characters[0].ID, false)
				if err != nil || len(detail.Characters) != 1 {
					t.Fatal("production detail request failed", err)
				}
				if err = store.Save(detail); err != nil {
					t.Fatal(err)
				}
				t.Log(r.GameBiz, "single character detail official read and isolated save passed")
			}

		}
	}
	if len(seen) != 2 {
		t.Fatal("missing new game roles")
	}
}
