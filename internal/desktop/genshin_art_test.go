package desktop

import (
	"crypto/sha256"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"github.com/egoist/mygo/ui"
)

func TestGenshinCharacterAndWeaponArtwork(t *testing.T) {
	for _, name := range []string{"兹白", "尼可", "桑多涅", "奥黛塔", "薇斯纳", "沃雅妮莎", "阿莫斯之弓", "帷间夜曲", "万世流涌大典", "尘光七谕", "祭星者之望", "超越之匙", "天空之卷"} {
		u := genshinArtNames()[name]
		if !officialArtURL(u) {
			t.Fatalf("missing official artwork: %s", name)
		}
	}
	if got := gachaIconURL(account.Object{"item_url": "https://act-webstatic.mihoyo.com/weapon.png"}); got == "" {
		t.Fatal("item_url missing")
	}
}

func TestGenshinArtworkPreview(t *testing.T) {
	out := os.Getenv("HOYO_GENSHIN_ART_PREVIEW")
	if out == "" {
		t.Skip("explicit preview")
	}
	names := []string{"兹白", "尼可", "桑多涅", "奥黛塔", "阿莫斯之弓", "帷间夜曲", "万世流涌大典", "天空之卷"}
	for _, name := range names {
		u := genshinArtNames()[name]
		p := filepath.Join(apppaths.Root(), "artwork", fmt.Sprintf("%x.img", sha256.Sum256([]byte(u))))
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(name, err)
		}
		img, err := ui.DecodeBitmap(b)
		if err != nil || img == nil {
			t.Fatal(name, "image decode failed", err)
		}
		gachaArt.Lock()
		gachaArt.images[u] = img
		gachaArt.Unlock()
	}
	a := &App{}
	a.theme.Mode = "dark"
	tt := ui.NewTester(func(c *ui.Context) {
		a.colors(c)
		ui.Column(c).Fill().Padding(26).Gap(12).Background(c.Theme().Background).Children(func() {
			ui.Text(c, "界面演示 · 官方角色／武器图片 · 抽数为演示数据，非真实记录").FontSize(12).TextColor(c.Theme().TextMuted)
			ui.Text(c, "原神 · 五星祈愿记录").FontSize(24).Bold()
			for i, name := range names {
				r := account.Object{"name": name, "count": 12 + i*9}
				a.gachaRecord(c, r, r, "count", 90, "hk4e")
			}
		})
	}, 850, 1050)
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
