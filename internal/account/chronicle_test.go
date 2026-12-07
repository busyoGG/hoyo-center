package account

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestChronicleCalendarSchemas(t *testing.T) {
	cases := []struct {
		biz   string
		data  Object
		count int
	}{
		{"hk4e_cn", Object{"avatar_card_pool_list": []any{Object{"pool_name": "演示卡池", "start_timestamp": "1800000000", "end_timestamp": "1801000000", "avatars": []any{Object{"name": "演示角色"}}, "jump_url": "https://www.miyoushe.com/ys/article/1"}}, "act_list": []any{}}, 1},
		{"hkrpg_cn", Object{"avatar_card_pool_list": []any{Object{"name": "演示跃迁", "time_info": Object{"start_ts": 1800000000, "end_ts": 1801000000}, "avatar_list": []any{Object{"item_name": "演示角色"}}}}, "act_list": []any{}}, 1},
		{"nap_cn", Object{"activity_list": []any{Object{"name": "演示活动", "start_ts": 1800000000, "end_ts": 1801000000}}, "weapon_gacha_schedule_list": []any{Object{"start_ts": 1800000000, "end_ts": 1801000000, "weapon_list": []any{Object{"weapon_id": 123}}}}}, 2},
	}
	for _, tt := range cases {
		t.Run(tt.biz, func(t *testing.T) {
			items, e := parseCalendar(tt.biz, tt.data)
			noError(t, e)
			require(t, len(items) == tt.count, "items")
			require(t, items[0].Start == 1800000000 && items[0].End == 1801000000, "time")
			if tt.biz != "nap_cn" {
				require(t, len(items[0].Featured) == 1 && items[0].Featured[0] == "演示角色", "featured")
			}
		})
	}
	_, e := parseCalendar("hk4e_cn", Object{"new_schema": []any{}})
	require(t, errors.Is(e, ErrInvalidResponse), "schema drift disguised as empty")
	for _, u := range []string{"javascript:alert(1)", "https://evil.invalid/", "https://mihoyo.com.evil.invalid/", "https://user@www.miyoushe.com/"} {
		require(t, safeOfficialLink(u) == "", "unsafe detail link")
	}
}
func TestChronicleBattleTeams(t *testing.T) {
	avatar := Object{"id": 1001, "name": "演示角色", "level": 80, "rank": 2}
	cases := []struct {
		mode  string
		data  Object
		teams int
	}{
		{"spiralAbyss", Object{"total_star": 36, "floors": []any{Object{"index": 12, "levels": []any{Object{"index": 3, "star": 3, "battles": []any{Object{"index": 1, "avatars": []any{avatar}}, Object{"index": 2, "avatars": []any{avatar}}}}}}}}, 2},
		{"challenge_story", Object{"star_num": 12, "all_floor_detail": []any{Object{"maze_id": 4, "node_1": Object{"score": 40000, "avatars": []any{avatar}}, "node_2": Object{"score": 40000, "avatars": []any{avatar}}}}}, 2},
		{"role_combat", Object{"data": []any{Object{"schedule": Object{"schedule_id": 1}, "detail": Object{"rounds_data": []any{Object{"round_id": 10, "is_get_medal": true, "avatars": []any{avatar}}}}}}}, 1},
		{"hard_challenge", Object{"data": []any{Object{"schedule": Object{"schedule_id": 1}, "single": Object{"challenge": []any{Object{"name": "演示首领", "second": 30, "teams": []any{avatar}}}}}}}, 1},
		{"hadal_info_v2", Object{"hadal_ver": "v2", "hadal_info_v2": Object{"zone_id": 1, "brief": Object{"score": 30000}, "fitfh_layer_detail": Object{"layer_challenge_info_list": []any{Object{"layer_id": 1, "rating": "S", "avatar_list": []any{avatar}}}}}}, 1},
		{"hadal_mem_detail_v2", Object{"list": []any{Object{"boss": []any{Object{"name": "演示首领"}}, "star": 3, "avatar_list": []any{avatar}}}}, 1},
		{"challenge_peak", Object{"challenge_peak_records": []any{Object{"group": Object{"group_id": 1}, "boss_record": Object{"avatars": []any{avatar}}, "boss_info": Object{"name_mi18n": "演示王棋"}, "mob_records": []any{Object{"avatars": []any{avatar}}}}}}, 2},
	}
	for _, tt := range cases {
		t.Run(tt.mode, func(t *testing.T) {
			seasons, e := parseBattle(tt.mode, tt.data)
			noError(t, e)
			teams := 0
			for _, s := range seasons {
				for _, st := range s.Stages {
					for _, team := range st.Teams {
						teams++
						require(t, len(team.Members) == 1 && team.Members[0].Name == "演示角色", "team missing")
						require(t, team.Members[0].Level == 80, "level")
					}
				}
			}
			require(t, teams == tt.teams, "wrong teams")
		})
	}
	require(t, calendarDate(nil) == "", "missing time is not a date")
}
func TestChronicleFetchOfficialReadAndGate(t *testing.T) {
	for _, biz := range []string{"hk4e_cn", "hkrpg_cn", "nap_cn"} {
		t.Run(biz, func(t *testing.T) {
			gated := false
			requests := 0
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
				require(t, strings.Contains(r.Header.Get("Cookie"), "cookie_token_v2=web-secret"), "no auth")
				body, _ := io.ReadAll(r.Body)
				ds := strings.Split(r.Header.Get("DS"), ",")
				require(t, len(ds) == 3, "DS missing")
				sum := md5.Sum([]byte("salt=xV8v4Qu54lUKrEYFZkJhB8cuOh9Asafs&t=" + ds[0] + "&r=" + ds[1] + "&b=" + string(body) + "&q=" + r.URL.RawQuery))
				require(t, ds[2] == hex.EncodeToString(sum[:]), "DS body/query mismatch")
				if gated {
					_ = json.NewEncoder(w).Encode(Object{"retcode": 1034, "data": nil})
					return
				}
				if strings.HasSuffix(r.URL.Path, "act_calendar") {
					require(t, r.Method == "POST", "genshin method")
					var v Object
					_ = json.Unmarshal(body, &v)
					require(t, text(v["role_id"]) == "100", "genshin body role")
					respond(w, Object{"act_list": []any{}})
					return
				}
				if strings.HasSuffix(r.URL.Path, "get_act_calender") {
					require(t, r.URL.Query().Get("server") == "prod_gf_cn" && r.URL.Query().Get("role_id") == "100", "star role")
					respond(w, Object{"act_list": []any{}})
					return
				}
				if strings.HasSuffix(r.URL.Path, "activity_calendar") || strings.HasSuffix(r.URL.Path, "gacha_calendar") {
					require(t, r.URL.Query().Get("uid") == "100" && r.URL.Query().Get("region") == "prod_gf_cn", "zzz role")
					respond(w, Object{"activity_list": []any{}})
					return
				}
				t.Fatal("unexpected endpoint", r.URL.Path)
			})
			c.recordHost = c.passport
			snap, e := c.FetchChronicle(context.Background(), nil, testSession(), testRole(biz), "calendar", false)
			noError(t, e)
			require(t, snap.AccountID == "123" && snap.Role.GameBiz == biz, "snapshot scope")
			require(t, snap.CalendarArtVersion == 1, "calendar artwork schema missing")
			gated = true
			before := requests
			_, e = c.FetchChronicle(context.Background(), nil, testSession(), testRole(biz), "calendar", false)
			var api *APIError
			require(t, errors.As(e, &api) && api.Code == 1034, "gate hidden")
			require(t, requests == before+1, "automatic retry/fallback after gate")
		})
	}
}
func TestChronicleStoreIsolatesAccountRoleMode(t *testing.T) {
	store := ChronicleStore{Root: t.TempDir()}
	r := testRole("hk4e_cn")
	v := &Chronicle{Version: 1, AccountID: "123", Role: r, Section: "spiralAbyss", Updated: 1800000000, Seasons: []BattleSeason{{ID: "1"}}}
	noError(t, store.Save(v))
	got, e := store.Load("123", r, "spiralAbyss", false)
	noError(t, e)
	require(t, len(got.Seasons) == 1, "lost")
	for _, change := range []func(){func() { v.Previous = true }, func() { v.AccountID = "456" }, func() { v.Role.GameUID = "200" }} {
		copy := *v
		change()
		_, e := store.Load(v.AccountID, v.Role, v.Section, v.Previous)
		require(t, errors.Is(e, ErrNotFound), "cross scope read")
		*v = copy
	}
	path, e := store.path("123", r, "spiralAbyss", false)
	noError(t, e)
	info, e := os.Stat(path)
	noError(t, e)
	require(t, info.Mode().Perm() == 0600, "snapshot permissions")
}

func TestCalendarEntityArtwork(t *testing.T) {
	for _, tc := range []struct{ biz, key, field, iconField string }{
		{"hk4e_cn", "avatar_card_pool_list", "avatars", "icon"},
		{"hkrpg_cn", "avatar_card_pool_list", "avatar_list", "icon_url"},
		{"hkrpg_cn", "equip_card_pool_list", "equip_list", "item_url"},
		{"nap_cn", "weapon_gacha_schedule_list", "weapon_list", "icon"},
		{"hkrpg_cn", "act_list", "reward_list", "icon"},
	} {
		icon := "https://act-webstatic.mihoyo.com/test.png"
		d := Object{tc.key: []any{Object{"name": "演示", tc.field: []any{Object{"name": "项目", tc.iconField: icon}}}}}
		items, err := parseCalendar(tc.biz, d)
		noError(t, err)
		require(t, len(items) == 1 && len(items[0].Entities) == 1, "entity missing")
		require(t, items[0].Entities[0].Icon == icon, "official icon lost")
		d[tc.key] = []any{Object{"name": "演示", tc.field: []any{Object{"name": "项目", tc.iconField: "https://evil.invalid/a.png"}}}}
		items, err = parseCalendar(tc.biz, d)
		noError(t, err)
		require(t, items[0].Entities[0].Icon == "", "unsafe art URL")
	}
}
