package account

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"
)

func TestCultivationReadOnlyProbe(t *testing.T) {
	if os.Getenv("HOYO_CULTIVATION_PROBE") != "1" {
		t.Skip("explicit read only")
	}
	v := NewVault()
	web, s, e := v.Load()
	if e != nil || s == nil {
		t.Fatal("login unavailable")
	}
	c := NewClientWithVault(v)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	roles, e := c.AppRoles(ctx, s)
	if e != nil {
		t.Fatal(e)
	}
	seen := map[string]bool{}
	for _, r := range roles {
		if seen[r.GameBiz] || (r.GameBiz != "hk4e_cn" && r.GameBiz != "hkrpg_cn") {
			continue
		}
		seen[r.GameBiz] = true
		save := func(label string, d Object) {
			for _, k := range []string{"uid", "region", "nickname", "account_id"} {
				delete(d, k)
			}
			b, _ := json.MarshalIndent(d, "", "  ")
			os.WriteFile("/tmp/hoyo-cultivation-"+r.GameBiz+"-"+label+".json", b, 0600)
			t.Log(r.GameBiz, label, "success")
		}
		if r.GameBiz == "hk4e_cn" {
			cookie, _, e := c.chronicleCookie(ctx, web, s, r)
			if e != nil {
				t.Log("cookie unavailable", e)
				continue
			}
			h := http.Header{"Cookie": {cookie}, "Referer": {"https://act.mihoyo.com/ys/event/calculator/index.html"}, "x-rpc-cal_type": {"0"}, "x-rpc-stat_platform": {"4"}}
			q := url.Values{"uid": {r.GameUID}, "region": {r.Region}, "avatar_id": {"10000002"}, "lang": {"zh-cn"}}
			d, _, e := c.call(ctx, "cultivation source", "GET", "https://api-takumi.mihoyo.com/event/e20200928calculate/v1/sync/avatar/detail", q, nil, h)
			if e != nil {
				t.Log("detail blocked", e)
				continue
			}
			save("detail", d)
			body, _ := jsonBody(Object{"uid": r.GameUID, "region": r.Region, "lang": "zh-cn", "items": []Object{{"avatar_id": 10000002, "avatar_level_current": 1, "avatar_level_target": 90, "element_attr_id": 7, "avatar_promote_level": 0}}})
			out, _, e := c.call(ctx, "cultivation compute", "POST", "https://api-takumi.mihoyo.com/event/e20200928calculate/v3/batch_compute", nil, body, h)
			if e != nil {
				t.Log("compute blocked", e)
				continue
			}
			save("compute", out)
		} else {
			cookie, e := c.starCookie(ctx, s, r)
			if e != nil {
				t.Log("cookie unavailable", e)
				continue
			}
			h := starHeaders(cookie)
			h.Set("Referer", "https://act.mihoyo.com/sr/event/cultivation-tool/index.html")
			q := url.Values{"game_biz": {r.GameBiz}, "game": {"hkrpg"}, "badge_uid": {r.GameUID}, "badge_region": {r.Region}, "item_id": {"1001"}, "change_target_level": {"80"}}
			d, _, e := c.call(ctx, "cultivation detail", "GET", c.starCultivation+"/calc/avatar/detail", q, nil, h)
			if e != nil {
				t.Log("detail blocked", e)
				continue
			}
			save("detail", d)
			q.Del("item_id")
			q.Del("change_target_level")
			body, _ := jsonBody(Object{"avatar": Object{"item_id": 1001, "cur_level": 1, "target_level": 80}, "uid": r.GameUID, "region": r.Region, "game": "hkrpg"})
			out, _, e := c.call(ctx, "cultivation compute", "POST", c.starCultivation+"/calc/compute", q, body, h)
			if e != nil {
				t.Log("compute blocked", e)
				continue
			}
			save("compute", out)
		}
	}
}
