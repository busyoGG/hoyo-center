package account

import (
	"context"
	"fmt"
	"strings"
)

func honkaiCharacter(m Object) CharacterItem {
	m = objectFirst(m["character"])
	if m == nil {
		return CharacterItem{}
	}
	a := object(m["avatar"])
	ch := CharacterItem{ID: first(a, "id"), Name: first(a, "name"), Level: first(a, "level"), Rank: first(a, "star"), Icon: safeOfficialLink(first(a, "icon_path", "image_path")), Details: true}
	if w := object(m["weapon"]); w != nil && first(w, "id") != "0" {
		g := parseCharacterGear(w)
		ch.Weapon = &g
	}
	for i, g := range rows(m, "stigmatas") {
		gear := parseCharacterGear(g)
		if i < 3 {
			gear.Slot = []string{"上", "中", "下"}[i]
		}
		ch.Gear = append(ch.Gear, gear)
	}
	for _, costume := range rows(m, "costumes") {
		if name := first(costume, "name"); name != "" {
			ch.Properties = append(ch.Properties, ProfileStat{"服装", name})
		}
	}
	return ch
}
func honkaiMembers(v any) []BattleMember {
	out := []BattleMember{}
	for _, value := range array(v) {
		m := object(value)
		if a := object(m["avatar"]); a != nil {
			m = a
		}
		id := first(m, "id")
		if !digits.MatchString(id) {
			continue
		}
		out = append(out, BattleMember{ID: id, Name: first(m, "name"), Icon: safeOfficialLink(first(m, "icon_path", "image_path")), Level: int(number(m["level"])), Rank: first(m, "star")})
	}
	return out
}
func (c *Client) fetchHonkaiChronicle(ctx context.Context, cookie string, r Role, out *Chronicle) (*Chronicle, error) {
	if out.Previous {
		return nil, ErrInvalidResponse
	}
	section := out.Section
	ep := section
	switch {
	case section == "overview":
		ep = "index"
	case section == "characters" || strings.HasPrefix(section, "character-"):
		ep = "characters"
	case section == "notes":
		ep = "note"
	}
	if !profileSection(section) && section != "notes" {
		known := false
		for _, mode := range BattleModes(r.GameBiz) {
			if mode.Key == section {
				known = true
			}
		}
		if !known {
			return nil, ErrInvalidResponse
		}
	}
	if section == "calendar" {
		return nil, ErrInvalidResponse
	}
	d, e := c.recordQuery(ctx, cookie, r, ep, "GET", nil, false)
	if e != nil {
		return nil, e
	}
	switch {
	case section == "overview":
		out.Overview, e = parseOverview(r.GameBiz, d)
	case section == "notes":
		out.Notes, e = parseNotes(r.GameBiz, d)
	case section == "characters" || strings.HasPrefix(section, "character-"):
		if _, ok := d["characters"].([]any); !ok {
			return nil, ErrInvalidResponse
		}
		for _, m := range rows(d, "characters") {
			ch := honkaiCharacter(m)
			if !digits.MatchString(ch.ID) {
				return nil, ErrInvalidResponse
			}
			if section == "characters" || ch.ID == strings.TrimPrefix(section, "character-") {
				out.Characters = append(out.Characters, ch)
			}
		}
		if strings.HasPrefix(section, "character-") && len(out.Characters) != 1 {
			return nil, ErrInvalidResponse
		}
	default:
		out.Seasons, e = parseHonkaiBattle(section, d)
	}
	if e != nil {
		return nil, e
	}
	return out, nil
}
func parseHonkaiBattle(section string, d Object) ([]BattleSeason, error) {
	key := "reports"
	if section == "godWar" {
		key = "records"
	}
	if _, ok := d[key].([]any); !ok {
		return nil, ErrInvalidResponse
	}
	out := []BattleSeason{}
	for i, m := range rows(d, key) {
		title := map[string]string{"newAbyssReport": "超弦空间", "latestOldAbyssReport": "量子奇点／迪拉克之海", "battleFieldReport": "记忆战场", "godWar": "往世乐土"}[section]
		stamp := first(m, "updated_time_second", "time_second", "settle_time_second")
		season := BattleSeason{ID: fmt.Sprintf("%s-%d", stamp, i), Title: title, Period: calendarDate(stamp), Summary: joinParts(metric(m, "score", "得分 "), metric(m, "rank", "排名 "), metric(m, "ranking_percentage", "排名百分比 "))}
		battles := []Object{m}
		if section == "battleFieldReport" {
			battles = rows(m, "battle_infos")
		}
		for _, b := range battles {
			stage := BattleStage{Title: first(object(b["boss"]), "name"), Result: joinParts(metric(b, "score", "得分 "), metric(b, "level", "层数 "), metric(b, "punish_level", "难度 ")), Time: calendarDate(first(b, "settle_time_second", "time_second"))}
			if stage.Title == "" {
				stage.Title = title
			}
			if section == "godWar" {
				if main := object(b["main_avatar"]); main != nil {
					stage.Teams = append(stage.Teams, BattleTeam{Label: "主战女武神", Members: honkaiMembers([]any{main})})
				}
				if supports := honkaiMembers(b["support_avatars"]); len(supports) > 0 {
					stage.Teams = append(stage.Teams, BattleTeam{Label: "支援女武神", Members: supports})
				}
			} else {
				stage.Teams = append(stage.Teams, BattleTeam{Label: "出战配队", Members: honkaiMembers(b["lineup"])})
			}
			if elf := object(b["elf"]); elf != nil {
				if digits.MatchString(first(elf, "id")) {
					stage.Teams = append(stage.Teams, BattleTeam{Label: "人偶／协同者", Members: []BattleMember{{ID: first(elf, "id"), Name: first(elf, "name"), Icon: safeOfficialLink(first(elf, "avatar")), Rank: first(elf, "star")}}})
				}
			}
			season.Stages = append(season.Stages, stage)
		}
		out = append(out, season)
	}
	return out, nil
}
func planetNPCs(d Object) ([]CharacterItem, error) {
	if _, ok := d["nap_list"].([]any); !ok {
		return nil, ErrInvalidResponse
	}
	out := []CharacterItem{}
	for _, m := range rows(d, "nap_list") {
		id := first(m, "id")
		if !digits.MatchString(id) {
			return nil, ErrInvalidResponse
		}
		favor := first(m, "favor_level")
		out = append(out, CharacterItem{ID: id, Name: first(m, "name_mi18n", "name"), Icon: safeOfficialLink(first(m, "icon")), Rank: favor, Details: true, Properties: []ProfileStat{{"好感等级", favor}}})
	}
	return out, nil
}
func (c *Client) fetchPlanetProfile(ctx context.Context, cookie string, r Role, out *Chronicle) error {
	if out.Section == "overview" {
		basic, e := c.recordQuery(ctx, cookie, r, "role/basicInfo", "GET", nil, true)
		if e != nil {
			return e
		}
		index, e := c.recordQuery(ctx, cookie, r, "index", "GET", nil, true)
		if e != nil {
			return e
		}
		out.Overview, e = parsePlanetOverview(basic, index)
		return e
	}
	d, e := c.recordQuery(ctx, cookie, r, "npc/basic", "GET", nil, true)
	if e != nil {
		return e
	}
	list, e := planetNPCs(d)
	if e != nil {
		return e
	}
	if out.Section == "characters" {
		out.Characters = list
		return nil
	}
	id := strings.TrimPrefix(out.Section, "character-")
	for _, ch := range list {
		if ch.ID == id {
			out.Characters = []CharacterItem{ch}
			return nil
		}
	}
	return ErrInvalidResponse
}
func parsePlanetOverview(basic, index Object) ([]ProfileStat, error) {
	if _, ok := basic["cumulative_login_days"]; !ok {
		return nil, ErrInvalidResponse
	}
	value := func(m Object, key string) string {
		if v, ok := m[key]; ok && v != nil && text(v) != "" {
			return text(v)
		}
		return "暂不支持"
	}
	out := []ProfileStat{{"累计登录天数", value(basic, "cumulative_login_days")}, {"等级", value(basic, "level")}, {"星球树等级", value(basic, "planet_tree_level")}, {"成就分数", value(object(index["achievement"]), "most_recent_score")}, {"图鉴分数", value(object(index["codex"]), "codex_score")}, {"星系", value(basic, "galaxy_name")}, {"星球", value(basic, "main_land_name")}}
	for _, m := range rows(object(index["codex"]), "list") {
		if name := first(m, "name"); name != "" {
			out = append(out, ProfileStat{name, value(m, "cur") + " / " + value(m, "total")})
		}
	}
	return out, nil
}
