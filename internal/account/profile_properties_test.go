package account

import (
	"testing"
)

func TestProfilePropertyMapAndSubstats(t *testing.T) {
	d := Object{"property_map": Object{"20": Object{"name": "暴击率"}, "22": Object{"name": "暴击伤害"}}, "list": []any{Object{"base": Object{"id": 1001, "name": "属性测试", "actived_constellation_num": 0}, "weapon": Object{"id": 2, "name": "武器", "main_property": Object{"property_type": 20, "final": "33.1%"}}, "relics": []any{Object{"id": 3, "main_property": Object{"property_type": 20, "value": "31.1%"}, "sub_property_list": []any{Object{"property_type": 22, "value": "14.0%"}}}}, "skills": []any{Object{"skill_id": 123, "name": "元素爆发", "level": 10}}}}}
	chars, err := parseCharacters("hk4e_cn", d, true)
	noError(t, err)
	ch := chars[0]
	require(t, ch.Rank == "0" && ch.Weapon.Properties[0].Label == "暴击率" && ch.Weapon.Properties[0].Value == "33.1%", "weapon property map failed")
	require(t, len(ch.Gear) == 1 && len(ch.Gear[0].Properties) == 2 && ch.Gear[0].Properties[1].Label == "暴击伤害", "artifact substats missing")
	require(t, len(ch.Skills) == 1 && ch.Skills[0].Label == "元素爆发", "skills not parsed")
}
