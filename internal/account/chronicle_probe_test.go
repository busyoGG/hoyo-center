package account

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// Explicit opt-in, read-only requests with the existing login. Neither credentials
// nor amounts/identities are logged. Schema is recorded for implementation checks.
func TestProbeChronicle(t *testing.T) {
	if os.Getenv("HOYO_CHRONICLE_PROBE") != "1" {
		t.Skip("explicit read-only probe")
	}
	web, s, e := NewVault().Load()
	if e != nil {
		t.Fatal("existing keyring unavailable")
	}
	c := NewClient()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	roles := []Role{}
	if s != nil {
		r, e := c.AppRoles(ctx, s)
		if e != nil {
			t.Log("App roles", e)
		} else {
			roles = append(roles, r...)
		}
	} else if web != nil {
		r, e := c.WebRoles(ctx, web)
		if e == nil {
			roles = r
		}
	}
	schemas := map[string]any{}
	if dir := os.Getenv("HOYO_CHRONICLE_SCHEMA_DIR"); dir != "" {
		if b, e := os.ReadFile(filepath.Join(dir, "chronicle-schema.json")); e == nil {
			_ = json.Unmarshal(b, &schemas)
		}
	}
	for _, r := range roles {
		if len(BattleModes(r.GameBiz)) == 0 {
			continue
		}
		cookie, _, e := c.chronicleCookie(ctx, web, s, r)
		if e != nil {
			t.Log(r.GameBiz, "authorization unavailable", e)
			continue
		}
		endpoints := []string{"calendar"}
		for _, m := range BattleModes(r.GameBiz) {
			endpoints = append(endpoints, m.Key)
		}
		for _, section := range endpoints {
			if filter := os.Getenv("HOYO_CHRONICLE_SECTIONS"); filter != "" && !strings.Contains(","+filter+",", ","+section+",") {
				continue
			}
			if ctx.Err() != nil {
				break
			}
			end := section
			p := Object{"schedule_type": 1}
			method := "GET"
			uid := section == "hadal_mem_detail_v2"
			if section == "calendar" {
				end = map[string]string{"hk4e_cn": "act_calendar", "hkrpg_cn": "get_act_calender", "nap_cn": "activity_calendar"}[r.GameBiz]
				p = nil
				if r.GameBiz == "hk4e_cn" {
					method = "POST"
				}
				uid = r.GameBiz == "nap_cn"
			}
			if section == "role_combat" || section == "hard_challenge" {
				p = Object{"need_detail": "true"}
			}
			if r.GameBiz == "hkrpg_cn" {
				if section == "challenge_peak" {
					p = Object{"schedule_type": 3}
				} else if section != "calendar" {
					p["need_all"] = "true"
				}
			}
			d, e := c.recordQuery(ctx, cookie, r, end, method, p, uid)
			if e != nil {
				t.Log(r.GameBiz, section, e)
				continue
			}
			// One element per array gives shape only, never account or data values.
			var shape func(any, int) any
			shape = func(v any, n int) any {
				if n > 9 {
					return "depth"
				}
				switch v := v.(type) {
				case map[string]any:
					keys := []string{}
					for k := range v {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					out := map[string]any{}
					for _, k := range keys {
						out[k] = shape(v[k], n+1)
					}
					return out
				case Object:
					return shape(map[string]any(v), n)
				case []any:
					if len(v) == 0 {
						return []any{}
					}
					return []any{shape(v[0], n+1)}
				case string:
					return "string"
				case bool:
					return "bool"
				default:
					return "number"
				}
			}
			schemas[r.GameBiz+"/"+section] = shape(d, 0)
			if section == "calendar" {
				if r.GameBiz == "nap_cn" {
					b, e := c.recordQuery(ctx, cookie, r, "gacha_calendar", "GET", nil, true)
					if e == nil {
						schemas[r.GameBiz+"/gacha_calendar"] = shape(b, 0)
						for k, v := range b {
							d[k] = v
						}
					}
				}
				v, e := parseCalendar(r.GameBiz, d)
				t.Log(r.GameBiz, section, "parsed items", len(v), "error", e)
			} else {
				v, e := parseBattle(section, d)
				stages := 0
				teams := 0
				for _, s := range v {
					stages += len(s.Stages)
					for _, st := range s.Stages {
						teams += len(st.Teams)
					}
				}
				t.Log(r.GameBiz, section, "seasons", len(v), "stages", stages, "teams", teams, "error", e)
			}
			time.Sleep(250 * time.Millisecond)
		}
	}
	dir := os.Getenv("HOYO_CHRONICLE_SCHEMA_DIR")
	if dir != "" {
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		b, _ := json.MarshalIndent(schemas, "", "  ")
		if e = os.WriteFile(filepath.Join(dir, "chronicle-schema.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
