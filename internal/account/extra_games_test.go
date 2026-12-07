package account

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func honkaiDemoCharacters() Object {
	return Object{"characters": []any{Object{"character": Object{"avatar": Object{"id": "101", "name": "演示女武神", "level": 80, "star": 5, "icon_path": "https://upload-bbs.miyoushe.com/demo.png"}, "weapon": Object{"id": 1001, "name": "演示武器", "level": 50}, "stigmatas": []any{Object{"id": 2001, "name": "演示圣痕", "level": 50}}, "costumes": []any{Object{"name": "演示服装"}}}}}}
}
func TestExtraGamesParsersAndCapabilities(t *testing.T) {
	roles, e := parseRoles(Object{"list": []any{Object{"game_biz": "bh3_cn", "game_uid": "101", "region": "ios01"}, Object{"game_biz": "hyg_cn", "game_uid": "102", "region": "prod_cn"}}}, false)
	require(t, e == nil && len(roles) == 2, "new role types dropped")
	ch := honkaiCharacter(rows(honkaiDemoCharacters(), "characters")[0])
	require(t, ch.Name == "演示女武神" && ch.Weapon.Name == "演示武器" && len(ch.Gear) == 1 && ch.Gear[0].Slot == "上", "honkai gear mapping")
	notes, e := parseNotes("bh3_cn", Object{"current_stamina": 100, "max_stamina": 168, "stamina_recover_time": 1234, "current_train_score": 20, "max_train_score": 150})
	require(t, e == nil && len(notes) == 2 && *notes[0].RecoverySeconds == 1234, "honkai notes")
	npc, e := planetNPCs(Object{"nap_list": []any{Object{"id": 1, "name_mi18n": "演示居民", "favor_level": 3}}})
	require(t, e == nil && npc[0].Rank == "3" && npc[0].Level == "" && npc[0].Weapon == nil, "resident fabricated combat fields")
	stats, e := parsePlanetOverview(Object{"cumulative_login_days": 20, "level": 10, "planet_tree_level": 5}, Object{"achievement": Object{"most_recent_score": "200"}, "codex": Object{"codex_score": "150"}})
	require(t, e == nil && stats[0].Value == "20" && stats[3].Value == "200", "planet overview")
	require(t, Game("bh3").Notes && !Game("hyg").Notes && !Game("bh3").Gacha && !knownChronicle("hyg_cn", "calendar") && !knownChronicle("hyg_cn", "notes") && !knownChronicle("bh3_cn", "calendar"), "unsupported capability advertised")
}
func TestHonkaiBattleTeams(t *testing.T) {
	d := Object{"reports": []any{Object{"score": 100, "updated_time_second": "1800000000", "boss": Object{"name": "演示首领"}, "lineup": []any{Object{"id": "101", "name": "演示女武神", "level": 80}}}}}
	seasons, e := parseHonkaiBattle("newAbyssReport", d)
	require(t, e == nil && len(seasons) == 1 && seasons[0].Stages[0].Teams[0].Members[0].Name == "演示女武神", "battle lineup missing")
}
func TestNewGameRequestRouting(t *testing.T) {
	var seen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.URL.Path
		if seen == "/event/game_record_hyg/api/hyg/npc/basic" {
			require(t, r.URL.Query().Get("uid") == "101" && r.URL.Query().Get("region") == "prod_cn" && r.URL.Query().Get("role_id") == "", "hyg parameters")
		} else {
			require(t, r.URL.Query().Get("role_id") == "101" && r.URL.Query().Get("server") == "prod_cn", "honkai parameters")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("{\"retcode\":0,\"data\":{}}"))
	}))
	defer srv.Close()
	c := NewClient()
	c.recordHost = srv.URL
	for _, v := range []struct{ biz, ep, path string }{{"bh3_cn", "characters", "/game_record/appv2/honkai3rd/api/characters"}, {"hyg_cn", "npc/basic", "/event/game_record_hyg/api/hyg/npc/basic"}} {
		_, e := c.recordQuery(context.Background(), "ltoken=test", Role{GameBiz: v.biz, GameUID: "101", Region: "prod_cn"}, v.ep, "GET", nil, false)
		require(t, e == nil && seen == v.path, "wrong route")
	}
}

// Verify the production normalizer against separately captured official read-only
// responses. These private source files are never part of repository fixtures.
func TestExtraGameCapturedResponses(t *testing.T) {
	root := os.Getenv("HOYO_EXTRA_CAPTURED")
	if root == "" {
		t.Skip("opt-in official response check")
	}
	load := func(name string) Object {
		b, e := os.ReadFile(filepath.Join(root, name+".json"))
		if e != nil {
			t.Fatal(e)
		}
		var d Object
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		if e = dec.Decode(&d); e != nil {
			t.Fatal(e)
		}
		return d
	}
	overview, e := parseOverview("bh3_cn", load("bh3_cn-index"))
	require(t, e == nil && len(overview) >= 7, "honkai overview")
	chars := rows(load("bh3_cn-characters"), "characters")
	for _, m := range chars {
		ch := honkaiCharacter(m)
		require(t, digits.MatchString(ch.ID) && ch.Name != "", "honkai character")
	}
	_, e = parseNotes("bh3_cn", load("bh3_cn-note"))
	require(t, e == nil, "honkai notes")
	for _, mode := range []string{"newAbyssReport", "battleFieldReport", "godWar"} {
		_, e = parseHonkaiBattle(mode, load("bh3_cn-"+mode))
		require(t, e == nil, "honkai reports")
	}
	_, e = parsePlanetOverview(load("hyg_cn-role-basicInfo"), load("hyg_cn-index"))
	require(t, e == nil, "planet overview")
	_, e = planetNPCs(load("hyg_cn-npc-basic"))
	require(t, e == nil, "planet residents")
	t.Log("All five-game official captured response normalizers passed; no account values logged", time.Now().Format("2006-01-02"))
}
