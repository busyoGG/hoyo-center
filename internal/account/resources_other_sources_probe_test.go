package account

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Opt-in research of read-only endpoints found in official public frontend code.
// Schema only: never print values, UIDs, tokens or response bodies.
func TestProbeOtherOfficialResourceSources(t *testing.T) {
	if os.Getenv("HOYO_OTHER_RESOURCE_PROBE") != "1" {
		t.Skip("explicit read-only source research only")
	}
	web, _, e := NewVault().Load()
	if e != nil || web == nil {
		t.Skip("existing web login unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	c := NewClient()
	sources := []struct{ name, url, referer string }{
		{"Genshin customer-service user info", "https://public-operation-hk4e.mihoyo.com/common/hk4e_self_help_query/User/GetUserInfo", "https://webstatic.mihoyo.com/event/user-game-search/hk4e/index.html"},
		{"Genshin calculator config", "https://api-takumi.mihoyo.com/event/e20200928calculate/config", "https://webstatic.mihoyo.com/ys/event/e20200923adopt_calculator/index.html"},
	}
	for _, v := range sources {
		d, _, e := c.call(ctx, v.name, "GET", v.url, nil, nil, http.Header{"Cookie": {web.cookie}, "Referer": {v.referer}})
		if e != nil {
			t.Log(v.name, "unavailable", e)
			continue
		}
		keys := []string{}
		for k := range d {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t.Log(v.name, "top-level keys", keys)
	}
}

// Calculation is read-only; do not invoke any sync/enable or history/save endpoint.
func TestProbeCalculatorMaterialHoldings(t *testing.T) {
	if os.Getenv("HOYO_CALCULATOR_PROBE") != "1" {
		t.Skip("explicit read-only calculation probe")
	}
	web, app, e := NewVault().Load()
	if e != nil || web == nil {
		t.Skip("existing web login unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	c := NewClient()
	if app == nil {
		t.Skip("existing App role authorization unavailable")
	}
	t.Log("existing Web login includes LToken", strings.Contains(web.cookie, "ltoken=") || strings.Contains(web.cookie, "ltoken_v2="))
	roles, e := c.AppRoles(ctx, app)
	if e != nil {
		t.Fatal(e)
	}
	for _, role := range roles {
		if role.GameBiz != "hk4e_cn" {
			continue
		}
		header := http.Header{"Cookie": {web.cookie}, "Referer": {"https://act.mihoyo.com/ys/event/calculator/index.html"}, "x-rpc-cal_type": {"0"}, "x-rpc-stat_platform": {"4"}}
		synced, _, syncErr := c.call(ctx, "calculator existing synced character", "GET", "https://api-takumi.mihoyo.com/event/e20200928calculate/v1/sync/avatar/detail", url.Values{"uid": {role.GameUID}, "region": {role.Region}, "avatar_id": {"10000002"}, "lang": {"zh-cn"}}, nil, header)
		if syncErr != nil {
			t.Log("synced character unavailable", syncErr)
		} else {
			keys := []string{}
			for k := range synced {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			t.Log("synced character response schema", keys)
			if avatar, ok := synced["avatar"].(map[string]any); ok {
				keys = []string{}
				for k := range avatar {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				t.Log("synced avatar schema", keys)
			}
		}
		skills := []Object{}
		av := object(synced["avatar"])
		for _, raw := range array(av["skill_list"]) {
			v := object(raw)
			if len(skills) >= 3 {
				break
			}
			id := v["group_id"]
			if text(id) == "" {
				continue
			}
			skills = append(skills, Object{"id": id, "level_current": 1, "level_target": 10})
		}
		t.Log("public skill groups to calculate", len(skills))
		body, _ := jsonBody(Object{"uid": role.GameUID, "region": role.Region, "lang": "zh-cn", "items": []Object{{"avatar_id": 10000002, "avatar_level_current": 1, "avatar_level_target": 90, "element_attr_id": 7, "skill_list": skills, "avatar_promote_level": 0}}})
		d, _, e := c.call(ctx, "calculator holdings", "POST", "https://api-takumi.mihoyo.com/event/e20200928calculate/v3/batch_compute", nil, body, header)
		if e != nil {
			t.Log("calculator unavailable", e)
			return
		}
		keys := []string{}
		for k := range d {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t.Log("calculation response keys", keys)
		var schema func(any, int)
		schema = func(raw any, depth int) {
			if depth > 5 {
				return
			}
			switch v := raw.(type) {
			case map[string]any:
				keys := []string{}
				for k := range v {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				t.Log("response schema depth", depth, "keys", keys)
				for _, k := range keys {
					if k == "jump_url" {
						continue
					}
					if k == "id" {
						t.Log("public material/avatar id", v[k])
					}
					schema(v[k], depth+1)
				}
			case []any:
				t.Log("response list depth", depth, "length", len(v))
				if len(v) > 0 {
					schema(v[0], depth+1)
				}
			}
		}
		schema(d["overall_material_consume"], 0)
		schema(d["overall_consume"], 0)
		schema(d["items"], 0)
		for _, raw := range array(d["overall_consume"]) {
			v := object(raw)
			if text(v["id"]) != "202" {
				continue
			}
			n, ne := strconv.ParseInt(text(v["num"]), 10, 64)
			lack, le := strconv.ParseInt(text(v["lack_num"]), 10, 64)
			t.Log("Mora row exact schema", func() []string {
				keys := []string{}
				for k := range v {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				return keys
			}())
			t.Log("Mora demand and shortage numeric", ne == nil, le == nil, "owned contribution positive", ne == nil && le == nil && n > lack, "shortage zero", le == nil && lack == 0)
		}
		detail, _, detailErr := c.call(ctx, "calculator cultivation detail", "GET", "https://api-takumi.mihoyo.com/event/e20200928calculate/v1/avatar_cultivation/detail", url.Values{"uid": {role.GameUID}, "region": {role.Region}, "avatar_id": {"10000002"}, "current_level": {"1"}, "target_level": {"2"}, "element_attr_id": {"7"}, "special_mode": {"0"}, "lang": {"zh-cn"}}, nil, header)
		if detailErr != nil {
			t.Log("cultivation detail unavailable", detailErr)
		} else {
			schema(map[string]any(detail), 0)
		}

		deriveMora := func(data Object) (int64, bool) {
			total := int64(0)
			found := false
			for _, key := range []string{"overall_consume", "available_material"} {
				for _, raw := range array(data[key]) {
					v := object(raw)
					if text(v["id"]) != "202" {
						continue
					}
					n, ne := strconv.ParseInt(text(v["num"]), 10, 64)
					if ne != nil {
						return 0, false
					}
					if key == "overall_consume" {
						lack, le := strconv.ParseInt(text(v["lack_num"]), 10, 64)
						if le != nil {
							return 0, false
						}
						n -= lack
					}
					total += n
					found = true
				}
			}
			return total, found
		}
		primary, pok := deriveMora(d)
		smallBody, _ := jsonBody(Object{"uid": role.GameUID, "region": role.Region, "lang": "zh-cn", "items": []Object{{"avatar_id": 10000002, "avatar_level_current": 1, "avatar_level_target": 2, "element_attr_id": 7}}})
		small, _, smallErr := c.call(ctx, "calculator contrasting requirement", "POST", "https://api-takumi.mihoyo.com/event/e20200928calculate/v3/batch_compute", nil, smallBody, header)
		if smallErr != nil {
			t.Log("contrasting calculation unavailable", smallErr)
		} else {
			secondary, sok := deriveMora(small)
			var a, b any
			for _, raw := range array(d["overall_consume"]) {
				v := object(raw)
				if text(v["id"]) == "202" {
					a = v["cnt"]
				}
			}
			for _, raw := range array(small["overall_consume"]) {
				v := object(raw)
				if text(v["id"]) == "202" {
					b = v["cnt"]
				}
			}
			t.Log("Mora cnt present and stable", text(a) != "" && text(a) == text(b))
			t.Log("Mora reconstruction present for both requests", pok && sok, "unchanged across different requirements", pok && sok && primary == secondary, "nonnegative", primary >= 0)
			for _, raw := range array(small["available_material"]) {
				v := object(raw)
				t.Log("small-request public material id", text(v["id"]))
			}
		}
		if v, ok := d["has_user_info"].(bool); ok {
			t.Log("has_user_info", v)
		}
		if list, ok := d["available_material"].([]any); ok {
			t.Log("available material entries", len(list))
			for _, raw := range list {
				v, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				keys := []string{}
				for k := range v {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				t.Log("material schema", keys)
				if id, ok := v["id"]; ok {
					t.Log("public material id", id)
				}
				if name, ok := v["name"].(string); ok && (name == "摩拉" || name == "原石") {
					t.Log("known currency", name)
				}
			}
		}
		return
	}
	t.Skip("no owned Genshin role")
}
