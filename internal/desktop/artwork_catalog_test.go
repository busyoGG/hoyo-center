package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArtworkCatalogNewItemsAndURLChanges(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	one := "https://act-webstatic.mihoyo.com/new-material-v1.png"
	two := "https://act-webstatic.mihoyo.com/new-material-v2.png"
	sample := account.CultivationPlan{Source: account.CultivationSource{Name: "新角色", Icon: one}, Materials: []account.CultivationMaterial{{ID: "999", Name: "新材料", Icon: one}}}
	rememberGameArtwork("hkrpg", sample)
	if gameArtworkURL("hkrpg", "新材料") != one || gameArtworkURL("hk4e", "新材料") != "" {
		t.Fatal("catalog missing new item or game isolation")
	}
	sample.Materials[0].Icon = two
	rememberGameArtwork("hkrpg", sample)
	if gameArtworkURL("hkrpg", "新材料") != two {
		t.Fatal("new official URL ignored")
	}
	gameArtworkCatalog.Lock()
	gameArtworkCatalog.entries = nil
	gameArtworkCatalog.Unlock()
	if gameArtworkURL("hkrpg", "新材料") != two {
		t.Fatal("runtime metadata not persisted")
	}
	sample.Materials[0].Icon = "https://example.com/bad.png"
	rememberGameArtwork("hkrpg", sample)
	if gameArtworkURL("hkrpg", "新材料") != two {
		t.Fatal("untrusted URL replaced official one")
	}
	b, e := os.ReadFile(filepath.Join(apppaths.Root(), "artwork", "catalog.json"))
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(b), "999") || strings.Contains(string(b), "CharacterID") {
		t.Fatal("catalog includes non-artwork data")
	}
}
