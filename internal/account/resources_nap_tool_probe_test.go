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

// Opt-in schema-only research of documented read-only ZZZ guide endpoints.
func TestProbeZZZGuideHoldings(t *testing.T) {
	if os.Getenv("HOYO_NAP_GUIDE_PROBE") != "1" {
		t.Skip("explicit source research only")
	}
	web, _, err := NewVault().Load()
	if err != nil || web == nil {
		t.Skip("existing Web login unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	c := NewClient()
	roles, err := c.WebRoles(ctx, web)
	if err != nil {
		t.Fatal(err)
	}
	keys := func(d Object) []string {
		a := []string{}
		for k := range d {
			a = append(a, k)
		}
		sort.Strings(a)
		return a
	}
	for _, r := range roles {
		if r.GameBiz != "nap_cn" {
			continue
		}
		h := http.Header{"Cookie": {web.cookie}, "Referer": {"https://act.mihoyo.com/"}}
		body, _ := jsonBody(Object{"game_biz": "nap_cn", "lang": "zh-cn", "region": r.Region, "uid": r.GameUID})
		badge, headers, badgeErr := c.call(ctx, "ZZZ existing authorized badge login", "POST", "https://api-takumi.mihoyo.com/common/badge/v1/login/account", nil, body, h)
		if badgeErr != nil {
			t.Log("existing badge authorization unavailable", badgeErr)
			return
		}
		if err = validateIdentity(badge, r); err != nil {
			t.Fatal(err)
		}
		for _, cookie := range (&http.Response{Header: headers}).Cookies() {
			if cookie.Name == "e_nap_token" && safeCookie(cookie.Value) {
				h.Set("Cookie", web.cookie+"; "+cookie.Name+"="+cookie.Value)
			}
		}

		q := url.Values{"uid": {r.GameUID}, "region": {r.Region}}
		d, _, err := c.call(ctx, "ZZZ existing guide agents", "GET", "https://api-takumi.mihoyo.com/event/nap_cultivate_tool/user/avatar_basic_list", q, nil, h)
		if err != nil {
			t.Log("guide unavailable with existing Web login", err)
			return
		}
		t.Log("guide top-level schema", keys(d))
		var id any
		for _, raw := range array(d["list"]) {
			row := object(raw)
			av := object(row["avatar"])
			if av == nil {
				av = row
			}
			if row["unlocked"] == true {
				id = av["id"]
				if id == nil {
					id = av["avatar_id"]
				}
				if id != nil {
					break
				}
			}
		}
		if id == nil {
			t.Log("no unlocked agent identifier in response")
			return
		}
		body, _ = jsonBody(Object{"avatar_list": []Object{{"avatar_id": id, "is_teaser": false, "teaser_need_weapon": false, "teaser_sp_skill": false}}})
		d, _, err = c.call(ctx, "ZZZ existing guide detail", "POST", "https://api-takumi.mihoyo.com/event/nap_cultivate_tool/user/batch_avatar_detail_v2", q, body, h)
		if err != nil {
			t.Log("guide detail unavailable", err)
			return
		}
		t.Log("detail top-level schema", keys(d))
		for _, raw := range array(d["list"]) {
			row := object(raw)
			t.Log("detail entry schema", keys(row))
			for _, k := range []string{"user", "material", "materials", "user_owns_materials", "consume", "cost", "currency"} {
				if v := object(row[k]); v != nil {
					t.Log("nested schema", k, keys(v))
				}
			}
		}
		return
	}
	t.Skip("no existing ZZZ role")
}
