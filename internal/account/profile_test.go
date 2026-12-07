package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestProfileOverviewPresence(t *testing.T) {
	for _, tc := range []struct{ biz, active, achievement, count string }{{"hk4e_cn", "active_day_number", "achievement_number", "avatar_number"}, {"hkrpg_cn", "active_days", "achievement_num", "avatar_num"}, {"nap_cn", "active_days", "achievement_count", "avatar_num"}} {
		out, err := parseOverview(tc.biz, Object{"stats": Object{tc.active: 123, tc.achievement: 0, tc.count: 18}, "world_explorations": []any{Object{"name": "蒙德", "exploration_percentage": 987}}})
		noError(t, err)
		require(t, len(out) >= 3 && out[0].Value == "123" && out[1].Value == "0" && out[2].Value == "18", "explicit stats lost")
		require(t, out[3].Value == "暂不支持", "missing became zero")
		if tc.biz == "hk4e_cn" {
			require(t, out[len(out)-1].Value == "98.7%", "exploration scale")
		}
	}
	_, err := parseOverview("hk4e_cn", Object{})
	require(t, errors.Is(err, ErrInvalidResponse), "missing stats accepted")
}
func profileFixture(biz string, detail bool) Object {
	base := Object{"id": 1001, "name": "测试角色", "level": 80, "rarity": 5, "rank": 0, "icon": "https://act-webstatic.mihoyo.com/icon.png"}
	item := base
	key := "list"
	if biz != "hk4e_cn" {
		key = "avatar_list"
	}
	gear := Object{"id": 9, "name": "测试装备", "level": 15, "rank": 2, "icon": "https://act-webstatic.mihoyo.com/equip.png", "main_property": Object{"name": "攻击力", "value": "45%"}, "properties": []any{Object{"info": Object{"name": "暴击率"}, "value": "3.2%"}}}
	if detail {
		switch biz {
		case "hk4e_cn":
			key = "list"
			item = Object{"base": base, "weapon": gear, "relics": []any{gear}, "active_skills": []any{Object{"name": "元素战技", "level": 9}}}
		case "hkrpg_cn":
			item = Object{"id": 1001, "name": "测试角色", "level": 80, "rank": 0, "equip": gear, "relics": []any{gear}, "ornaments": []any{gear}, "skills": []any{Object{"point_id": "100101", "remake": "战技", "level": 10}}}
		case "nap_cn":
			item = Object{"id": 1001, "name_mi18n": "测试代理人", "level": 60, "rank": 0, "weapon": gear, "equip": []any{gear}, "skills": []any{Object{"skill_type": 0, "level": 12}}}
		}
	}
	return Object{key: []any{item}}
}
func TestProfileCharactersFields(t *testing.T) {
	for _, biz := range []string{"hk4e_cn", "hkrpg_cn", "nap_cn"} {
		chars, err := parseCharacters(biz, profileFixture(biz, true), true)
		noError(t, err)
		require(t, len(chars) == 1 && chars[0].ID == "1001" && chars[0].Rank == "0", "character base lost")
		ch := chars[0]
		require(t, ch.Weapon != nil && ch.Weapon.Name == "测试装备" && len(ch.Weapon.Properties) == 2 && len(ch.Gear) > 0 && len(ch.Skills) == 1, "equipment or skills lost")
		require(t, ch.Skills[0].Value == "Lv. 9" || ch.Skills[0].Value == "Lv. 10" || ch.Skills[0].Value == "Lv. 12", "skill level incorrect")
	}
	chars, err := parseCharacters("hk4e_cn", Object{"list": []any{}}, false)
	noError(t, err)
	require(t, len(chars) == 0, "empty list fabricated")
	_, err = parseCharacters("hk4e_cn", Object{}, false)
	require(t, errors.Is(err, ErrInvalidResponse), "missing list accepted")
	c, err := parseCharacters("hk4e_cn", Object{"list": []any{Object{"id": 1, "name": "无装备"}}}, true)
	noError(t, err)
	require(t, c[0].Rank == "" && c[0].Weapon == nil && len(c[0].Skills) == 0, "unknown fields invented")
}
func TestProfileEndpointsGateAndCacheIsolation(t *testing.T) {
	for _, biz := range []string{"hk4e_cn", "hkrpg_cn", "nap_cn"} {
		t.Run(biz, func(t *testing.T) {
			endpoint, method, requests := "", "", 0
			gate := false
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/binding/api/getUserGameRolesByStoken":
					respond(w, roleData(biz))
					return
				case "/account/ma-cn-session/app/exchange":
					respond(w, Object{"token": Object{"token_type": 4, "token": "web-secret"}, "user_info": Object{"aid": "123", "mid": "mid123"}})
					return
				}
				requests++
				if !strings.HasSuffix(r.URL.Path, "/"+endpoint) || r.Method != method {
					t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
				}
				if gate {
					json.NewEncoder(w).Encode(Object{"retcode": 1034})
					return
				}
				detail := endpoint == "character/detail" || endpoint == "avatar/info"
				if detail && biz == "hk4e_cn" {
					var body Object
					json.NewDecoder(r.Body).Decode(&body)
					if len(array(body["character_ids"])) != 1 {
						t.Fatal("missing character IDs")
					}
				}
				if detail && biz == "nap_cn" && r.URL.Query().Get("id_list[]") != "1001" {
					t.Fatal("missing ZZZ id")
				}
				if endpoint == "index" {
					respond(w, Object{"stats": Object{"active_days": 100, "active_day_number": 100}})
				} else {
					respond(w, profileFixture(biz, detail))
				}
			})
			c.recordHost = c.passport
			role := testRole(biz)
			store := ChronicleStore{Root: t.TempDir()}
			for _, section := range []string{"overview", "characters", "character-1001"} {
				endpoint, method = "index", "GET"
				if section != "overview" {
					endpoint, method = "avatar/basic", "GET"
					if biz == "hk4e_cn" {
						endpoint, method = "character/list", "POST"
					}
					if section == "character-1001" {
						endpoint = "avatar/info"
						if biz == "hk4e_cn" {
							endpoint = "character/detail"
						}
					}
				}
				snap, err := c.FetchChronicle(context.Background(), nil, testSession(), role, section, false)
				noError(t, err)
				noError(t, store.Save(snap))
				loaded, err := store.Load("123", role, section, false)
				noError(t, err)
				require(t, loaded.Section == section, "wrong cache section")
				_, err = store.Load("456", role, section, false)
				require(t, errors.Is(err, ErrNotFound), "cross-account cache leaked")
				other := role
				other.GameUID = "100000002"
				_, err = store.Load("123", other, section, false)
				require(t, errors.Is(err, ErrNotFound), "cross-role cache leaked")
			}
			gate = true
			before := requests
			endpoint, method = "index", "GET"
			_, err := c.FetchChronicle(context.Background(), nil, testSession(), role, "overview", false)
			var v *VerificationRequired
			require(t, errors.As(err, &v) && requests == before+1, "validation hidden/retried")
			for _, invalid := range []string{"character-../x", "character-x", "character-"} {
				require(t, !knownChronicle(biz, invalid), "invalid path accepted")
			}
		})
	}
}
