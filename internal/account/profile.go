package account

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// Profile values retain presence: a missing stat is never a zero achievement.
type ProfileStat struct{ Label, Value string }
type CharacterItem struct {
	ID, Name, Icon, Element, Rarity, Level, Rank string
	Weapon                                       *CharacterGear
	Gear                                         []CharacterGear
	Skills, Properties                           []ProfileStat
	Details                                      bool
}
type CharacterGear struct {
	ID, Name, Icon, Level, Rarity, Rank, Slot string
	Properties                                []ProfileStat
}

func profileSection(section string) bool {
	return section == "overview" || section == "characters" || strings.HasPrefix(section, "character-") && digits.MatchString(strings.TrimPrefix(section, "character-"))
}
func (c *Client) fetchProfile(ctx context.Context, cookie string, r Role, out *Chronicle) error {
	section := out.Section
	if r.GameBiz == "hyg_cn" {
		return c.fetchPlanetProfile(ctx, cookie, r, out)
	}
	if section == "overview" {
		d, err := c.recordQuery(ctx, cookie, r, "index", "GET", nil, false)
		if err != nil {
			return err
		}
		out.Overview, err = parseOverview(r.GameBiz, d)
		return err
	}
	detail := strings.HasPrefix(section, "character-")
	id := strings.TrimPrefix(section, "character-")
	endpoint, method, p := "character/list", "POST", Object{}
	switch r.GameBiz {
	case "hk4e_cn":
		if detail {
			endpoint = "character/detail"
			n, _ := strconv.ParseInt(id, 10, 64)
			p["character_ids"] = []int64{n}
		}
	case "hkrpg_cn":
		endpoint, method = "avatar/basic", "GET"
		if detail {
			endpoint = "avatar/info"
			p["need_wiki"] = true
		}
	case "nap_cn":
		endpoint, method = "avatar/basic", "GET"
		if detail {
			endpoint = "avatar/info"
			p["id_list[]"] = id
			p["need_wiki"] = true
		}
	}
	d, err := c.recordQuery(ctx, cookie, r, endpoint, method, p, false)
	if err != nil {
		return err
	}
	out.Characters, err = parseCharacters(r.GameBiz, d, detail)
	if err != nil {
		return err
	}
	if detail {
		for _, ch := range out.Characters {
			if ch.ID == id {
				out.Characters = []CharacterItem{ch}
				return nil
			}
		}
		return ErrInvalidResponse
	}
	return nil
}
func parseOverview(biz string, d Object) ([]ProfileStat, error) {
	stats := object(d["stats"])
	if stats == nil {
		return nil, ErrInvalidResponse
	}
	type stat struct{ key, label string }
	fields := []stat{}
	switch biz {
	case "hk4e_cn":
		fields = []stat{{"active_day_number", "活跃天数"}, {"achievement_number", "成就达成"}, {"avatar_number", "已拥有角色"}, {"way_point_number", "传送锚点"}, {"domain_number", "已解锁秘境"}, {"full_fetter_avatar_num", "满好感角色"}, {"anemoculus_number", "风神瞳"}, {"geoculus_number", "岩神瞳"}, {"electroculus_number", "雷神瞳"}, {"dendroculus_number", "草神瞳"}, {"hydroculus_number", "水神瞳"}, {"pyroculus_number", "火神瞳"}, {"luxurious_chest_number", "华丽宝箱"}, {"precious_chest_number", "珍贵宝箱"}, {"exquisite_chest_number", "精致宝箱"}, {"common_chest_number", "普通宝箱"}}
	case "hkrpg_cn":
		fields = []stat{{"active_days", "活跃天数"}, {"achievement_num", "成就达成"}, {"avatar_num", "已拥有角色"}, {"chest_num", "战利品开启"}, {"pet_num", "随宠款式"}}
	case "bh3_cn":
		fields = []stat{{"active_day_number", "活跃天数"}, {"achievement_number", "成就达成"}, {"armor_number", "已拥有装甲"}, {"sss_armor_number", "SSS装甲"}, {"weapon_number", "武器收集"}, {"stigmata_number", "圣痕收集"}, {"suit_number", "服装收集"}}
	case "nap_cn":
		fields = []stat{{"active_days", "活跃天数"}, {"achievement_count", "成就达成"}, {"avatar_num", "已拥有角色"}, {"buddy_num", "已拥有邦布"}, {"world_level_name", "绳匠称号"}}
	default:
		return nil, ErrInvalidResponse
	}
	out := []ProfileStat{}
	for _, f := range fields {
		value := "暂不支持"
		if v, ok := stats[f.key]; ok && v != nil && text(v) != "" {
			value = text(v)
		}
		out = append(out, ProfileStat{f.label, value})
	}
	if biz == "hk4e_cn" {
		for _, w := range rows(d, "world_explorations") {
			name := first(w, "name")
			if p, ok := w["exploration_percentage"]; ok && p != nil && name != "" {
				out = append(out, ProfileStat{name + "探索", fmt.Sprintf("%g%%", float64(number(p))/10)})
			}
		}
	}
	return out, nil
}
func characterIcon(m Object) string {
	return safeOfficialLink(first(m, "icon", "role_square_url", "avatar_icon", "hollow_icon_path", "image"))
}
func parseCharacters(biz string, d Object, detail bool) ([]CharacterItem, error) {
	attachProfilePropertyInfo(d, object(d["property_map"]))
	var items []Object
	found := false
	for _, key := range []string{"list", "avatar_list", "avatars"} {
		if _, ok := d[key]; ok {
			found = true
			items = rows(d, key)
			break
		}
	}
	if !found {
		return nil, ErrInvalidResponse
	}
	out := []CharacterItem{}
	for _, m := range items {
		base := object(m["base"])
		if base == nil {
			base = m
		}
		id := first(base, "id", "avatar_id")
		if !digits.MatchString(id) {
			return nil, ErrInvalidResponse
		}
		ch := CharacterItem{ID: id, Name: first(base, "name", "name_mi18n", "full_name_mi18n"), Icon: characterIcon(base), Level: first(base, "level"), Rarity: first(base, "rarity"), Element: first(base, "element", "element_name"), Rank: first(base, "actived_constellation_num", "rank"), Details: detail}
		if ch.Name == "" {
			ch.Name = "角色 " + id
		}
		if ch.Level == "" {
			ch.Level = first(m, "level")
		}
		if ch.Rank == "" {
			ch.Rank = first(m, "actived_constellation_num", "rank")
		}
		if ch.Rank == "" {
			if v, ok := m["constellations"]; ok && v != nil {
				n := 0
				for _, v := range array(v) {
					if object(v)["is_actived"] == true {
						n++
					}
				}
				ch.Rank = strconv.Itoa(n)
			}
		}
		weaponKey := "weapon"
		if biz == "hkrpg_cn" {
			weaponKey = "equip"
		}
		if w := object(m[weaponKey]); w != nil && first(w, "id") != "0" && len(w) > 0 {
			g := parseCharacterGear(w)
			ch.Weapon = &g
		}
		gearKeys := []string{"relics", "reliquaries"}
		if biz == "hkrpg_cn" {
			gearKeys = []string{"relics", "ornaments"}
		}
		if biz == "nap_cn" {
			gearKeys = []string{"equip"}
		}
		for _, key := range gearKeys {
			for _, g := range rows(m, key) {
				ch.Gear = append(ch.Gear, parseCharacterGear(g))
			}
		}
		for _, key := range []string{"skills", "active_skills", "proud_skills"} {
			for _, sk := range rows(m, key) {
				name := first(sk, "name", "name_mi18n", "point_name")
				if name == "" {
					for _, it := range rows(sk, "items") {
						name = first(it, "title")
						if name != "" {
							break
						}
					}
				}
				if name == "" && biz == "nap_cn" {
					name = map[string]string{"0": "普通攻击", "1": "特殊技", "2": "闪避", "3": "连携技", "5": "核心技", "6": "支援技"}[text(sk["skill_type"])]
				}
				if name == "" {
					name = first(sk, "remake", "point_id", "skill_id", "id")
				}
				if name == "" {
					name = "技能"
				}
				level := first(sk, "level")
				if level == "" {
					level = "暂不支持"
				} else {
					level = "Lv. " + level
				}
				if active, ok := sk["is_activated"].(bool); ok && !active {
					level += " · 未激活"
				}
				ch.Skills = append(ch.Skills, ProfileStat{name, level})
			}
		}
		for _, key := range []string{"properties", "base_properties", "extra_properties", "element_properties"} {
			ch.Properties = append(ch.Properties, profileProperties(m[key])...)
		}
		out = append(out, ch)
	}
	return out, nil
}
func parseCharacterGear(m Object) CharacterGear {
	g := CharacterGear{ID: first(m, "id"), Name: first(m, "name", "name_mi18n"), Icon: characterIcon(m), Level: first(m, "level"), Rarity: first(m, "rarity"), Rank: first(m, "affix_level", "rank", "star"), Slot: first(m, "pos_name", "position_name", "equipment_type", "pos")}
	if g.Name == "" {
		g.Name = "装备 " + g.ID
	}
	for _, key := range []string{"main_property", "sub_property"} {
		if p := object(m[key]); p != nil {
			g.Properties = append(g.Properties, profileProperties([]any{p})...)
		}
	}
	for _, key := range []string{"properties", "main_properties", "sub_properties", "sub_property_list"} {
		g.Properties = append(g.Properties, profileProperties(m[key])...)
	}
	return g
}
func profileProperties(v any) []ProfileStat {
	out := []ProfileStat{}
	for _, m := range array(v) {
		p := object(m)
		name := first(p, "name", "property_name")
		if name == "" {
			name = first(object(p["info"]), "name", "property_name_relic")
		}
		value := first(p, "final", "value", "base")
		if name != "" && value != "" {
			out = append(out, ProfileStat{name, value})
		}
	}
	return out
}

// Genshin returns property names in a top-level map and references them by
// property_type inside weapon/artifact attributes. Keep IDs without names out
// of the rendered attribute list rather than silently dropping named stats.
func attachProfilePropertyInfo(v any, properties Object) {
	if properties == nil {
		return
	}
	switch m := v.(type) {
	case Object:
		if id := first(m, "property_type"); id != "" {
			if info := object(properties[id]); info != nil {
				m["info"] = info
			}
		}
		for k, child := range m {
			if k != "property_map" && k != "info" {
				attachProfilePropertyInfo(child, properties)
			}
		}
	case map[string]any:
		attachProfilePropertyInfo(Object(m), properties)
	case []any:
		for _, child := range m {
			attachProfilePropertyInfo(child, properties)
		}
	}
}
