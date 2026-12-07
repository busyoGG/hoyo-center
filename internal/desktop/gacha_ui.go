package desktop

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/ui"
)

var gachaArt = struct {
	sync.Mutex
	images     map[string]*ui.Bitmap
	pending    map[string]bool
	retryAfter map[string]time.Time
}{images: map[string]*ui.Bitmap{}, pending: map[string]bool{}, retryAfter: map[string]time.Time{}}

func officialArtURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "enka.network" && strings.HasPrefix(u.Path, "/ui/") && u.Port() == "" {
		return true
	}
	for _, domain := range []string{"mihoyo.com", "miyoushe.com", "hoyoverse.com", "hoyolab.com"} {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}
func (a *App) gachaIcon(raw string) *ui.Bitmap {
	if !officialArtURL(raw) {
		return nil
	}
	gachaArt.Lock()
	img, ok := gachaArt.images[raw]
	pending := gachaArt.pending[raw]
	if ok && img == nil && a.running && !time.Now().Before(gachaArt.retryAfter[raw]) {
		ok = false
	}
	if !ok && !pending && a.running {
		gachaArt.pending[raw] = true
	}
	gachaArt.Unlock()
	if ok || pending || !a.running {
		return img
	}
	go func() {
		var bitmap *ui.Bitmap
		sum := sha256.Sum256([]byte(raw))
		path := filepath.Join(apppaths.Root(), "artwork", fmt.Sprintf("%x.img", sum[:]))
		b, err := os.ReadFile(path)
		if err == nil {
			bitmap, _ = ui.DecodeBitmap(b)
		}
		if bitmap == nil {
			client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
				if len(via) > 5 || !officialArtURL(r.URL.String()) {
					return fmt.Errorf("unsupported artwork redirect")
				}
				return nil
			}}
			req, _ := http.NewRequestWithContext(a.accountContext(), http.MethodGet, raw, nil)
			response, err := client.Do(req)
			if err == nil {
				defer response.Body.Close()
				if response.StatusCode == http.StatusOK {
					b, err = io.ReadAll(io.LimitReader(response.Body, 4<<20))
					if err == nil {
						bitmap, _ = ui.DecodeBitmap(b)
						if bitmap != nil {
							_ = os.MkdirAll(filepath.Dir(path), 0700)
							_ = os.WriteFile(path, b, 0600)
						}
					}
				}
			}
		}
		gachaArt.Lock()
		gachaArt.images[raw] = bitmap
		if bitmap == nil {
			gachaArt.retryAfter[raw] = time.Now().Add(30 * time.Second)
		} else {
			delete(gachaArt.retryAfter, raw)
		}
		delete(gachaArt.pending, raw)
		gachaArt.Unlock()
		a.Update(func() {})
	}()
	return nil
}
func gachaIconURL(item account.Object) string {
	for _, key := range []string{"icon", "icon_url", "item_url", "item_icon", "head_icon_url", "avatar", "image", "big_icon"} {
		if v, ok := item[key].(string); ok && officialArtURL(v) {
			return v
		}
	}
	return ""
}
func gachaCount(o account.Object, key string) (int, bool) {
	n, err := strconv.Atoi(accountText(o[key]))
	return n, err == nil && n >= 0
}
func gachaIsUP(o account.Object) bool {
	switch v := o["is_up"].(type) {
	case bool:
		return v
	default:
		if n, ok := gachaCount(o, "is_up"); ok {
			return n == 1
		}
	}
	// up_tag is an explicit official flag; never infer UP from a character name.
	switch strings.ToUpper(accountText(o["up_tag"])) {
	case "UP", "TRUE", "1":
		return true
	}
	return false
}
func gachaTone(n int, dark bool) ui.Color {
	hex := "#269A82"
	switch {
	case n >= 80:
		hex = "#DA6573"
	case n >= 65:
		hex = "#DE9552"
	case n >= 40:
		hex = "#B1AA45"
	}
	if dark {
		switch {
		case n >= 80:
			hex = "#ED8794"
		case n >= 65:
			hex = "#EBAD70"
		case n >= 40:
			hex = "#D2C967"
		default:
			hex = "#62C5AD"
		}
	}
	return ui.Hex(hex)
}
func gachaRecordBackground(count int, known, dark bool) ui.Color {
	if !known {
		if dark {
			return ui.Hex("#223044")
		}
		return ui.Hex("#E8EDF2")
	}
	alpha := float32(.14)
	if !dark {
		alpha = .11
	}
	return gachaTone(count, dark).Alpha(alpha)
}
func gachaBadge(c *ui.Context, text string, color ui.Color) {
	ui.Text(c, text).FontSize(11).Bold().TextColor(color).Padding(3, 8).Radius(8).Background(color.Alpha(.12))
}

// Genshin reuses the Star Rail badge; it is not claimed to be Genshin artwork.
func gachaUPBadge(c *ui.Context, game string) {
	if game == "hk4e" {
		game = "hkrpg"
	}
	if img := picture("gacha/" + game + "-up.png"); img != nil {
		w, h := float32(30), float32(21)
		if game == "hkrpg" {
			w, h = 24, 24
		}
		ui.Image(c, img).Size(w, h).Shrink(0).Fit(ui.Contain).Label("UP")
		return
	}
	gachaBadge(c, "UP", c.Theme().Accent)
}

func gachaAccent(c *ui.Context) ui.Color {
	if c.Theme().Dark {
		return ui.Hex("#79E2CF")
	}
	return ui.Hex("#208E7C")
}

func gachaChannelMetric(c *ui.Context, label, value string, tone ui.Color) {
	ui.Column(c).Grow(1).MinWidth(110).Gap(8).Padding(16).Radius(18).Background(tone.Alpha(.055)).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(c.Theme().TextMuted)
		ui.Text(c, value).FontSize(28).Bold().TextColor(tone)
	})
}

func gachaMetric(c *ui.Context, label, value string, accent bool) {
	color := c.Theme().Text
	if accent {
		color = c.Theme().Accent
	}
	gachaChannelMetric(c, label, value, color)
}

var genshinArtNames = sync.OnceValue(func() map[string]string {
	names := map[string]string{}
	_ = json.Unmarshal(assetBytes("gacha/genshin-portraits.json"), &names)
	return names
})

func (a *App) gachaRecord(c *ui.Context, rec, item account.Object, key string, max int, game string) {
	name := accountText(rec["name"])
	if name == "—" {
		name = accountText(item["name"])
	}
	if name == "—" {
		name = "信号 #" + accountText(rec["item_id"])
	}
	count, known := gachaCount(rec, key)
	tone := gachaTone(count, c.Theme().Dark)
	if !known {
		tone = c.Theme().TextMuted
	}
	icon := gachaIconURL(item)
	if icon == "" {
		icon = gachaIconURL(rec)
	}
	if icon == "" && game == "hk4e" {
		icon = genshinArtNames()[accountText(rec["item_id"])]
		if icon == "" {
			icon = genshinArtNames()[name]
		}
	}
	background := gachaRecordBackground(count, known, c.Theme().Dark)
	ui.Row(c).FillWidth().Gap(14).Padding(12, 14).Radius(18).Background(background).Children(func() {
		ui.Box(c).Size(58, 58).Shrink(0).Radius(16).Clip().Background(tone.Alpha(.12)).Children(func() {
			if img := a.gachaIcon(icon); img != nil {
				ui.Image(c, img).Fill().Fit(ui.Cover)
			} else {
				if icon != "" {
					c.After(30 * time.Second)
				}
				r, _ := utf8.DecodeRuneInString(name)
				ui.Box(c).Fill().Center().Children(func() { ui.Text(c, string(r)).FontSize(24).Bold().TextColor(tone) })
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(10).Children(func() {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, name).FontSize(14).Bold()
				if gachaIsUP(rec) {
					gachaUPBadge(c, game)
				}
				ui.Spacer(c)
				label := "— 抽"
				if known {
					label = fmt.Sprintf("%d 抽", count)
				}
				ui.Text(c, label).FontSize(17).Bold().TextColor(tone)
			})
			if stamp := accountText(rec["time"]); stamp != "—" {
				label := stamp
				if accountText(rec["time_source"]) == "imported-draw" {
					label += " · 逐抽记录核对"
				}
				ui.Text(c, label).FontSize(11).TextColor(c.Theme().TextMuted)
			} else if estimate := accountText(rec["estimated_time"]); game == "hkrpg" && estimate != "—" {
				ui.Text(c, estimate+" · ID 推算").FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
			}
			ui.Box(c).FillWidth().Height(7).Radius(4).Background(tone.Alpha(.10)).Clip().Children(func() {
				if known && count > 0 {
					fraction := float32(count) / float32(max)
					if fraction > 1 {
						fraction = 1
					}
					ui.Box(c).WidthPercent(fraction * 100).Height(7).Radius(4).Background(tone)
				}
			})
		})
	})
}
func zzzRecordItem(pool, rec account.Object) account.Object {
	for _, item := range accountObjects(pool["cur_item_list"]) {
		if accountText(item["item_id"]) == accountText(rec["item_id"]) {
			return item
		}
	}
	return rec
}
func zzzScale(kind int) int {
	switch kind {
	case 3, 103:
		return 80
	case 5:
		return 80
	}
	return 90
}

func (a *App) renderAccountZZZ(c *ui.Context, g *accountGameUI, snap *account.Snapshot) {
	gachaOverview(c, "累计调频", accountText(snap.Index["total_gacha_count"]), "累计 S 级", accountText(snap.Index["total_s_count"]), "官方统计")
	gachaPanel(c, func() {
		gachaPanelTitle(c, "卡池统计", "选择卡池，查看高稀有度记录", "S 级历史")
		if g.pool == "" {
			g.pool = "2"
		}
		keys, labels := []string{}, []string{}
		for _, p := range accountZZZPools {
			keys = append(keys, strconv.Itoa(p.kind))
			labels = append(labels, p.name)
		}
		gachaPoolTabs(c, &g.pool, keys, labels)
		selected, _ := strconv.Atoi(g.pool)
		progress := []string{}
		for _, stat := range accountObjects(snap.Index["type_stats"]) {
			if kind, _ := account.ZZZPoolType(stat["gacha_type"]); kind == selected {
				if n, ok := gachaCount(stat, "next_s_cur_times"); ok {
					progress = append(progress, strconv.Itoa(n))
				}
				ui.Row(c).FillWidth().Gap(10).Wrap().Children(func() {
					gachaChannelMetric(c, "频道调频", accountText(stat["total_count"]), gachaAccent(c))
					gachaChannelMetric(c, "S 级数量", accountText(stat["s_count"]), zzzRarityTone("4", c.Theme().Dark))
					gachaChannelMetric(c, "UP 数量", accountText(stat["up_count"]), zzzRarityTone("3", c.Theme().Dark))
					gachaChannelMetric(c, "平均 UP 抽数", accountText(stat["avr_up_count"]), zzzRarityTone("2", c.Theme().Dark))
				})
			}
		}
		luckRows := []account.Object{}
		for _, pool := range snap.Pools {
			kind, _ := account.ZZZPoolType(pool["gacha_type"])
			if kind != selected {
				continue
			}
			for _, rec := range accountObjects(pool["cur_records"]) {
				id := accountText(rec["item_id"])
				if id != "0" && id != "—" {
					luckRows = append(luckRows, rec)
				}
			}
		}
		renderGachaLuck(c, gachaLuckFromRecords(luckRows, "count", zzzScale(selected), false), "S 级")
		gachaCurrentProgress(c, progress, "官方频道进度")
		gachaCountLegend(c, "出 S 抽数")
		count := 0
		for _, pool := range snap.Pools {
			kind, _ := account.ZZZPoolType(pool["gacha_type"])
			if kind != selected {
				continue
			}
			count++
			ui.Column(c).FillWidth().Gap(10).MarginTop(8).Children(func() {
				ui.Row(c).FillWidth().Gap(9).Wrap().AlignItems(ui.Center).Children(func() {
					version := accountText(pool["version"])
					label := version + " 版本"
					if name := account.GachaVersionName("nap", version); name != "" {
						label += " · " + name
					}
					ui.Text(c, label).FontSize(17).Bold().Wrap()
					gachaBadge(c, accountPoolState(pool["gacha_state"]), c.Theme().TextMuted)
				})
				records := 0
				for _, rec := range accountObjects(pool["cur_records"]) {
					id := accountText(rec["item_id"])
					if id == "0" || id == "—" {
						continue
					}
					records++
					a.gachaRecord(c, rec, zzzRecordItem(pool, rec), "count", zzzScale(selected), "nap")
				}
				if records == 0 {
					gachaEmpty(c, "暂无 S 级记录")
				}
			})
		}
		if count == 0 {
			gachaEmpty(c, "暂无该频道的官方卡池记录。")
		}
	})
}
