package account

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"sort"
	"testing"
	"time"
)

func TestIncomeReadOnlyProbe(t *testing.T) {
	if os.Getenv("HOYO_INCOME_PROBE") != "1" {
		t.Skip("explicit readonly")
	}
	vault := NewVault()
	w, s, e := vault.Load()
	if e != nil {
		t.Fatal(e)
	}
	c := NewClientWithVault(vault)
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	roles, e := c.AppRoles(ctx, s)
	if e != nil {
		t.Fatal(e)
	}
	seen := map[string]bool{}
	for _, r := range roles {
		if seen[r.GameBiz] || IncomeTitle(map[string]string{"hk4e_cn": "hk4e", "hkrpg_cn": "hkrpg", "nap_cn": "nap"}[r.GameBiz]) == "" {
			continue
		}
		seen[r.GameBiz] = true
		cookie, _, e := c.chronicleCookie(ctx, w, s, r)
		if e != nil {
			t.Log(r.GameBiz, e)
			continue
		}
		q := url.Values{"uid": {r.GameUID}, "region": {r.Region}, "month": {time.Now().In(time.FixedZone("CN", 8*3600)).Format("200601")}, "lang": {"zh-cn"}}
		endpoint := "https://api-takumi.mihoyo.com/event/srledger/month_info"
		if r.GameBiz == "hk4e_cn" {
			endpoint = "https://hk4e-api.mihoyo.com/event/ys_ledger/monthInfo"
			q.Del("uid")
			q.Del("region")
			q.Set("bind_uid", r.GameUID)
			q.Set("bind_region", r.Region)
			q.Set("month", time.Now().In(time.FixedZone("CN", 8*3600)).Format("1"))
		}
		if r.GameBiz == "nap_cn" {
			endpoint = "https://api-takumi.mihoyo.com/event/nap_ledger/month_info"
		}
		h, _ := recordHeaders(cookie, q, nil)
		h.Set("Referer", "https://act.mihoyo.com/")
		d, _, code, e := c.request(ctx, "income probe", "GET", endpoint, q, nil, h)
		if e != nil || code != 0 {
			t.Log(r.GameBiz, "code", code, "error", e)
			continue
		}
		keys := []string{}
		for k := range d {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t.Log(r.GameBiz, "success keys", keys)
		for _, k := range []string{"uid", "region", "nickname", "role"} {
			delete(d, k)
		}
		b, _ := json.MarshalIndent(d, "", "  ")
		os.WriteFile("/tmp/hoyo-income-"+r.GameBiz+"-redacted.json", b, 0600)
		if m := object(d["month_data"]); m != nil {
			keys = nil
			for k := range m {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			t.Log(r.GameBiz, "month keys", keys)
		}
	}
}
