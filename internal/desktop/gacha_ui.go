package desktop

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/apppaths"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var gachaArt = struct {
	sync.Mutex
	images       map[string]*ui.Bitmap
	pending      map[string]bool
	retryAfter   map[string]time.Time
	refreshAfter map[string]time.Time
}{images: map[string]*ui.Bitmap{}, pending: map[string]bool{}, retryAfter: map[string]time.Time{}, refreshAfter: map[string]time.Time{}}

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
	now := time.Now()
	gachaArt.Lock()
	img, known := gachaArt.images[raw]
	pending := gachaArt.pending[raw]
	due := !known || (img == nil && !now.Before(gachaArt.retryAfter[raw])) || (img != nil && !gachaArt.refreshAfter[raw].IsZero() && !now.Before(gachaArt.refreshAfter[raw]))
	start := a.running && due && !pending
	if start {
		gachaArt.pending[raw] = true
	}
	gachaArt.Unlock()
	if !start {
		return img
	}
	go func() {
		ctx := a.accountContext()
		select {
		case artworkDownloads <- struct{}{}:
		case <-ctx.Done():
			gachaArt.Lock()
			delete(gachaArt.pending, raw)
			gachaArt.Unlock()
			return
		}
		sum := sha256.Sum256([]byte(raw))
		path := filepath.Join(apppaths.Root(), "artwork", fmt.Sprintf("%x.img", sum[:]))
		bitmap, fresh := loadArtwork(ctx, raw, path, artworkHTTPClient(), time.Now())
		<-artworkDownloads
		gachaArt.Lock()
		if bitmap == nil {
			bitmap = img
		}
		gachaArt.images[raw] = bitmap
		next := time.Now().Add(30 * time.Second)
		if fresh {
			next = time.Now().Add(artworkFreshFor)
		}
		if bitmap == nil {
			gachaArt.retryAfter[raw] = next
		} else {
			gachaArt.refreshAfter[raw] = next
			delete(gachaArt.retryAfter, raw)
		}
		delete(gachaArt.pending, raw)
		gachaArt.Unlock()
		a.Update(func() {})
	}()
	return img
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
func gachaTone(n int, _ bool) s.Color {
	light, dark := s.Hex("#269A82"), s.Hex("#62C5AD")
	switch {
	case n >= 80:
		light, dark = s.Hex("#DA6573"), s.Hex("#ED8794")
	case n >= 65:
		light, dark = s.Hex("#DE9552"), s.Hex("#EBAD70")
	case n >= 40:
		light, dark = s.Hex("#B1AA45"), s.Hex("#D2C967")
	}
	return s.LightDark(light, dark)
}
func gachaRecordBackground(count int, known, _ bool) s.Color {
	if !known {
		return s.LightDark(s.Hex("#E8EDF2"), s.Hex("#223044"))
	}
	return s.LightDark(gachaTone(count, false).Alpha(.11), gachaTone(count, true).Alpha(.14))
}
func gachaBadge(text string, color s.Color) {
	ui.Text(text).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(color), s.Padding(3, 8), s.Radius(8), s.Background(color.Alpha(.12)))
}

// Genshin reuses the Star Rail badge; it is not claimed to be Genshin artwork.
func gachaUPBadge(game string) {
	if game == "hk4e" {
		game = "hkrpg"
	}
	if img := picture("gacha/" + game + "-up.png"); img != nil {
		w, h := float32(30), float32(21)
		if game == "hkrpg" {
			w, h = 24, 24
		}
		ui.Image(img).Fit(ui.Contain).Style(s.Width(w), s.Height(h), s.NoShrink(true)).Label("UP")
		return
	}
	gachaBadge("UP", s.Palette.Accent)
}

func gachaAccent() s.Color {
	return s.LightDark(s.Hex("#208E7C"), s.Hex("#79E2CF"))
}

func gachaChannelMetric(label, value string, tone s.Color) {
	ui.Column().Style(s.Grow(1), s.MinWidth(110), s.Gap(8), s.Padding(16), s.Radius(18), s.Background(tone.Alpha(.055))).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Text(value).Style(s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(tone))
	})
}

func gachaMetric(label, value string, accent bool) {
	color := s.Palette.Text
	if accent {
		color = s.Palette.Accent
	}
	gachaChannelMetric(label, value, color)
}

var genshinArtNames = sync.OnceValue(func() map[string]string {
	names := map[string]string{}
	_ = json.Unmarshal(assetBytes("gacha/genshin-portraits.json"), &names)
	return names
})

func (a *App) gachaRecord(rec, item account.Object, key string, max int, game string) {
	c := ui.Current()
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
		tone = s.Palette.TextMuted
	}
	icon := gachaIconURL(item)
	if icon == "" {
		icon = gachaIconURL(rec)
	}
	if icon == "" {
		icon = gameArtworkURL(game, name)
	}
	if icon == "" && game == "hk4e" {
		icon = genshinArtNames()[accountText(rec["item_id"])]
		if icon == "" {
			icon = genshinArtNames()[name]
		}
	}
	background := gachaRecordBackground(count, known, c.Theme().Dark)
	ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Padding(12, 14), s.Radius(18), s.Background(background)).Children(func() {
		ui.Box().Style(s.Width(58), s.Height(58), s.NoShrink(true), s.Radius(16), s.Overflow(s.Clip), s.Background(tone.Alpha(.12))).Children(func() {
			image := ui.NewSignal(a.gachaIcon(icon))
			var cancel func()
			if image.Peek() == nil && officialArtURL(icon) {
				var retry func()
				retry = func() {
					cancel = c.After(30*time.Second, func() {
						img := a.gachaIcon(icon)
						image.Set(img)
						if img == nil {
							retry()
						}
					})
				}
				retry()
				ui.OnCleanup(func() {
					if cancel != nil {
						cancel()
					}
				})
			}
			ui.DynamicOn(image.Get, func(img *ui.Bitmap) {
				if img != nil {
					ui.Image(img).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				} else {
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() { featureIcon("star", 30, tone) })
				}
			})
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Text(name).Style(s.FontSize(14), s.FontWeight(s.Bold))
				if gachaIsUP(rec) {
					gachaUPBadge(game)
				}
				ui.Spacer()
				label := "— 抽"
				if known {
					label = fmt.Sprintf("%d 抽", count)
				}
				ui.Text(label).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(tone))
			})
			if stamp := accountText(rec["time"]); stamp != "—" {
				label := stamp
				if accountText(rec["time_source"]) == "imported-draw" {
					label += " · 逐抽记录核对"
				}
				ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			} else if estimate := accountText(rec["estimated_time"]); game == "hkrpg" && estimate != "—" {
				ui.Text(estimate+" · ID 推算").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			}
			ui.Box().Style(s.Width(s.Fill), s.Height(7), s.Radius(4), s.Background(tone.Alpha(.10)), s.Overflow(s.Clip)).Children(func() {
				if known && count > 0 {
					fraction := float32(count) / float32(max)
					if fraction > 1 {
						fraction = 1
					}
					ui.Box().Style(s.Width(s.Percent(fraction*100)), s.Height(7), s.Radius(4), s.Background(tone))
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

func (a *App) renderAccountZZZ(g *accountGameUI, snap *account.Snapshot) {
	c := ui.Current()
	gachaOverview("累计调频", accountText(snap.Index["total_gacha_count"]), "累计 S 级", accountText(snap.Index["total_s_count"]), "官方统计")
	gachaPanel(func() {
		gachaPanelTitle("卡池统计", "选择卡池，查看高稀有度记录", "S 级历史")
		if g.pool == "" {
			g.pool = "2"
		}
		keys, labels := []string{}, []string{}
		for _, p := range accountZZZPools {
			keys = append(keys, strconv.Itoa(p.kind))
			labels = append(labels, p.name)
		}
		gachaPoolTabs(g, keys, labels)
		ui.Dynamic(func() {
			_ = g.poolSelection().Get()
			selected, _ := strconv.Atoi(g.pool)
			progress := []string{}
			for _, stat := range accountObjects(snap.Index["type_stats"]) {
				if kind, _ := account.ZZZPoolType(stat["gacha_type"]); kind == selected {
					if n, ok := gachaCount(stat, "next_s_cur_times"); ok {
						progress = append(progress, strconv.Itoa(n))
					}
					ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Wrap(true)).Children(func() {
						gachaChannelMetric("频道调频", accountText(stat["total_count"]), gachaAccent())
						gachaChannelMetric("S 级数量", accountText(stat["s_count"]), zzzRarityTone("4", c.Theme().Dark))
						gachaChannelMetric("UP 数量", accountText(stat["up_count"]), zzzRarityTone("3", c.Theme().Dark))
						gachaChannelMetric("平均 UP 抽数", accountText(stat["avr_up_count"]), zzzRarityTone("2", c.Theme().Dark))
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
			renderGachaLuck(gachaLuckFromRecords(luckRows, "count", zzzScale(selected), false), "S 级")
			gachaCurrentProgress(progress, "官方频道进度")
			gachaCountLegend("出 S 抽数")
			count := 0
			for _, pool := range snap.Pools {
				kind, _ := account.ZZZPoolType(pool["gacha_type"])
				if kind != selected {
					continue
				}
				count++
				ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Margin(8, 0, 0, 0)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Wrap(true), s.Align(s.Center)).Children(func() {
						version := accountText(pool["version"])
						label := version + " 版本"
						if name := account.GachaVersionName("nap", version); name != "" {
							label += " · " + name
						}
						ui.Text(label).Style(s.FontSize(17), s.FontWeight(s.Bold))
						gachaBadge(accountPoolState(pool["gacha_state"]), s.Palette.TextMuted)
					})
					records := 0
					for _, rec := range accountObjects(pool["cur_records"]) {
						id := accountText(rec["item_id"])
						if id == "0" || id == "—" {
							continue
						}
						records++
						a.gachaRecord(rec, zzzRecordItem(pool, rec), "count", zzzScale(selected), "nap")
					}
					if records == 0 {
						gachaEmpty("暂无 S 级记录")
					}
				})
			}
			if count == 0 {
				gachaEmpty("暂无该频道的官方卡池记录。")
			}
		})
	})
}
