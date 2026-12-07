package backup

import (
	"encoding/json"
	"github.com/busyoGG/hoyo-center/internal/account"
	"os"
	"path/filepath"
	"testing"
)

func TestCultivationBackupRoundtrip(t *testing.T) {
	source, target := t.TempDir(), t.TempDir()
	r := account.Role{GameBiz: "hkrpg_cn", Region: "prod_gf_cn", GameUID: "100000000"}
	s := account.CultivationSource{CharacterID: "1001", Name: "三月七", Level: account.CultivationNode{ID: "1001", Name: "三月七", Current: 20, Max: 80}}
	book := account.CultivationBook{Version: 1, AccountID: "123", Role: r, Plans: []account.CultivationPlan{{Source: s, Target: account.CultivationDefaults(s), Calculated: 1, Materials: []account.CultivationMaterial{{ID: "2", Name: "信用点", Required: 1000}}}}}
	b, _ := json.Marshal(book)
	p := "state/cultivation/123/hkrpg_cn/prod_gf_cn-100000000.json"
	put(t, source, p, string(b))
	archive := filepath.Join(t.TempDir(), "backup.zip")
	if e := Collect(source, archive); e != nil {
		t.Fatal(e)
	}
	preview, e := Inspect(target, archive)
	if e != nil {
		t.Fatal(e)
	}
	defer preview.Close()
	if len(preview.Manifest.Entries) != 1 || preview.Manifest.Entries[0].Category != "cultivation" {
		t.Fatal("missing plan category")
	}
	if e = Apply(target, preview, map[string]bool{"cultivation": true}); e != nil {
		t.Fatal(e)
	}
	got, e := os.ReadFile(filepath.Join(target, p))
	if e != nil || string(got) != string(b) {
		t.Fatal("restore mismatch")
	}
	book.AccountID = "124"
	b, _ = json.Marshal(book)
	if Validate(p, b) == nil {
		t.Fatal("wrong account accepted")
	}
}
