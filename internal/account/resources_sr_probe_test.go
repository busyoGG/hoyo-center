package account

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"sort"
	"testing"
	"time"
)

// Only documented-in-frontend read requests; never sync, authorize or mutate settings.
func TestProbeStarRailCultivationHoldings(t *testing.T) {
	if os.Getenv("HOYO_SR_HOLDINGS_PROBE") != "1" {
		t.Skip("explicit read-only source research")
	}
	_, app, e := NewVault().Load()
	if e != nil || app == nil {
		t.Skip("existing login missing")
	}
	c := NewClient()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	roles, e := c.AppRoles(ctx, app)
	if e != nil {
		t.Fatal(e)
	}
	for _, role := range roles {
		if role.GameBiz != "hkrpg_cn" {
			continue
		}
		q := url.Values{"game_biz": {"hkrpg_cn"}, "badge_uid": {role.GameUID}, "badge_region": {role.Region}, "game": {"hkrpg"}}
		cookie, authErr := c.starCookie(ctx, app, role)
		if authErr != nil {
			t.Log("existing approved event session unavailable", authErr)
			return
		}
		h := http.Header{"Cookie": {cookie}, "Referer": {"https://act.mihoyo.com/sr/event/cultivation-tool/index.html"}, "x-rpc-lang": {"zh-cn"}}
		schema := func(label string, d Object) {
			keys := []string{}
			for k := range d {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			t.Log(label, "keys", keys)
		}
		info, _, e := c.call(ctx, "StarRail cultivation user info", "GET", "https://act-api-takumi.mihoyo.com/event/rpgcultivate/user/info", q, nil, h)
		if e != nil {
			t.Log("user info unavailable", e)
		} else {
			schema("user info", info)
		}
		b, _ := jsonBody(Object{"avatar": Object{"item_id": 1001, "cur_level": 1, "target_level": 2}, "uid": role.GameUID, "region": role.Region, "game": "hkrpg"})
		d, _, e := c.call(ctx, "StarRail calculation holdings", "POST", "https://act-api-takumi.mihoyo.com/event/rpgcultivate/calc/compute", q, b, h)
		if e != nil {
			t.Log("calculation unavailable", e)
			return
		}
		schema("calculation", d)
		if m := object(d["user_owns_materials"]); m != nil {
			t.Log("inventory entries", len(m), "credit id present", m[text(d["coin_id"])] != nil)
			if _, ok := m["1"]; ok {
				t.Log("public item id 1 present", true)
			}
			if _, ok := m["101"]; ok {
				t.Log("public item id 101 present", true)
			}
			if _, ok := m["102"]; ok {
				t.Log("public item id 102 present", true)
			}
			if _, ok := m["103"]; ok {
				t.Log("public item id 103 present", true)
			}
		}
		t.Log("public coin item id", text(d["coin_id"]))
		parsed, parseErr := parseStarRailResources(d)
		if parseErr != nil || len(parsed) != 1 {
			t.Fatal("verified inventory did not parse")
		}
		t.Log("production credit parser verified", true)
		b2, _ := jsonBody(Object{"avatar": Object{"item_id": 1001, "cur_level": 1, "target_level": 80}, "uid": role.GameUID, "region": role.Region, "game": "hkrpg"})
		d2, _, e2 := c.call(ctx, "StarRail contrasting calculation", "POST", "https://act-api-takumi.mihoyo.com/event/rpgcultivate/calc/compute", q, b2, h)
		if e2 != nil {
			t.Log("contrasting calculation unavailable", e2)
			return
		}
		m1, m2 := object(d["user_owns_materials"]), object(d2["user_owns_materials"])
		id := text(d["coin_id"])
		t.Log("credit unchanged across differing requirements", text(m1[id]) != "" && text(m1[id]) == text(m2[id]), "larger-inventory entries", len(m2))
		for _, id := range []string{"1", "101", "102", "103"} {
			t.Log("public item id", id, "present", m2[id] != nil)
		}

		return
	}
	t.Skip("no bound StarRail role")
}
