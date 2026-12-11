package account

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

func TestProfileReadonlyProbe(t *testing.T) {
	if os.Getenv("HOYO_PROFILE_PROBE") != "1" {
		t.Skip("read-only opt-in")
	}
	web, s, err := NewVault().Load()
	if err != nil {
		t.Fatal(err)
	}
	c := NewClient()
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
	defer cancel()
	roles, err := c.AppRoles(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(os.TempDir(), "hoyo-profile-source")
	os.MkdirAll(root, 0700)
	seen := map[string]bool{}
	for _, r := range roles {
		if len(BattleModes(r.GameBiz)) == 0 || seen[r.GameBiz] {
			continue
		}
		seen[r.GameBiz] = true
		cookie, _, err := c.chronicleCookie(ctx, web, s, r)
		if err != nil {
			t.Log(r.GameBiz, "auth", err)
			continue
		}
		ep, method := "character/list", "POST"
		if r.GameBiz == "hkrpg_cn" {
			ep, method = "avatar/info", "GET"
		}
		if r.GameBiz == "nap_cn" {
			ep, method = "avatar/basic", "GET"
		}
		for _, test := range []struct {
			ep, method string
			p          Object
			uid        bool
		}{{"index", "GET", nil, false}, {ep, method, nil, false}} {
			d, e := c.recordQuery(ctx, cookie, r, test.ep, test.method, test.p, test.uid)
			if e != nil {
				t.Log(r.GameBiz, test.ep, e)
				continue
			}
			delete(d, "role")
			delete(d, "uid")
			delete(d, "game_uid")
			delete(d, "role_id")
			keys := []string{}
			for k := range d {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			t.Log(r.GameBiz, test.ep, "OK keys", keys)
			name := r.GameBiz + "-" + map[bool]string{true: "index", false: "characters"}[test.ep == "index"]
			b, _ := json.MarshalIndent(d, "", "  ")
			os.WriteFile(filepath.Join(root, name+".json"), b, 0600)
			if test.ep == "index" {
				continue
			}
			var items []Object
			for _, k := range []string{"list", "avatar_list", "avatars"} {
				if v := rows(d, k); len(v) > 0 {
					items = v
					break
				}
			}
			if len(items) == 0 {
				continue
			}
			item := items[0]
			id := first(item, "id", "avatar_id")
			t.Log(r.GameBiz, "count", len(items), "first item keys", len(item))
			if r.GameBiz == "hkrpg_cn" {
				continue
			}
			detailEP, detailMethod, p := "character/detail", "POST", Object{"character_ids": []string{id}}
			if r.GameBiz == "nap_cn" {
				detailEP, detailMethod, p = "avatar/info", "GET", Object{"id_list[]": id}
			}
			detail, e := c.recordQuery(ctx, cookie, r, detailEP, detailMethod, p, false)
			if e != nil {
				t.Log(r.GameBiz, detailEP, e)
				continue
			}
			delete(detail, "role")
			b, _ = json.MarshalIndent(detail, "", "  ")
			os.WriteFile(filepath.Join(root, r.GameBiz+"-detail.json"), b, 0600)
			t.Log(r.GameBiz, detailEP, "OK")
		}
	}
}
