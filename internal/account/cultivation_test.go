package account

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCultivationOfficialSchema(t *testing.T) {
	if os.Getenv("HOYO_CULTIVATION_SCHEMA") != "1" {
		t.Skip("readonly local response")
	}
	for _, tc := range []struct{ biz, id string }{{"hk4e_cn", "10000002"}, {"hkrpg_cn", "1001"}} {
		b, e := os.ReadFile("/tmp/hoyo-cultivation-" + tc.biz + "-detail.json")
		noError(t, e)
		d := Object{}
		noError(t, decode(b, &d))
		s, e := parseCultivationSource(tc.biz, tc.id, d)
		noError(t, e)
		target := CultivationDefaults(*s)
		noError(t, validateCultivationTarget(*s, target))
		_, e = cultivationBody(Role{GameBiz: tc.biz}, *s, target)
		noError(t, e)
		b, e = os.ReadFile("/tmp/hoyo-cultivation-" + tc.biz + "-compute.json")
		noError(t, e)
		noError(t, decode(b, &d))
		m, e := parseCultivationMaterials(tc.biz, d)
		noError(t, e)
		require(t, len(m) > 0, "no materials")
		book := &CultivationBook{Version: 1, AccountID: "123", Role: Role{GameBiz: tc.biz, GameUID: "100000001", Region: "cn_gf01"}, Plans: []CultivationPlan{{Source: *s, Target: target, Materials: m, Calculated: time.Now().Unix()}}}
		store := CultivationStore{Root: t.TempDir()}
		noError(t, store.Save(book))
		loaded, e := store.Load("123", book.Role)
		noError(t, e)
		require(t, len(loaded.Plans) == 1, "round trip")
		path, _ := store.path("123", book.Role)
		b, _ = os.ReadFile(path)
		noError(t, ValidateCultivationBackup("state/cultivation/123/"+tc.biz+"/cn_gf01-100000001.json", b))
		info, _ := os.Stat(filepath.Clean(path))
		require(t, info.Mode().Perm() == 0600, "unsafe permission")
	}
}
func TestCultivationMergeInventoryAndValidation(t *testing.T) {
	owned := int64(10)
	plans := []CultivationPlan{{Materials: []CultivationMaterial{{ID: "2", Name: "信用点", Required: 15, Owned: &owned}}}, {Materials: []CultivationMaterial{{ID: "2", Name: "信用点", Required: 25, Owned: &owned}}}}
	out, e := AggregateCultivation(plans)
	noError(t, e)
	require(t, len(out) == 1 && out[0].Required == 40 && out[0].Owned == nil, "inventory must not sum")
	d := Object{"avatar_consume": []any{Object{"item_id": 2, "item_name": "信用点", "num": 15}, Object{"item_id": 3, "item_name": "材料", "num": 2}}, "user_owns_materials": Object{"2": 0}}
	m, e := parseCultivationMaterials("hkrpg_cn", d)
	noError(t, e)
	require(t, m[0].Owned != nil && *m[0].Owned == 0 && m[1].Owned == nil, "missing != zero")
	s := CultivationSource{CharacterID: "1001", Name: "角色", Level: CultivationNode{Current: 20, Max: 80}, Skills: []CultivationNode{{ID: "10", Name: "技能", Current: 1, Max: 10}}}
	target := CultivationDefaults(s)
	target.Level = 19
	require(t, validateCultivationTarget(s, target) != nil, "downgrade")
	target.Level = 80
	target.Skills["11"] = 10
	require(t, validateCultivationTarget(s, target) != nil, "unknown skill")
}
