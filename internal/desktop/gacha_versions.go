package desktop

import (
	"sort"
	"strconv"
	"strings"

	"github.com/busyoGG/hoyo-center/internal/account"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type gachaVersionGroup struct {
	version string
	rows    []account.Object
	cards   []account.Object
}

// A heading is tied to the rows actually in that group, never to adjacent UI.
func gachaVersionHeading(game, version string) {
	label := version + " 版本"
	if name := account.GachaVersionName(game, version); name != "" {
		label += " · " + name
	}
	if version == "" {
		label = "版本未确认"
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(9), s.Margin(8, 0, 0, 0), s.Align(s.Center)).Children(func() {
		ui.Text(label).Style(s.FontSize(17), s.FontWeight(s.Bold))
	})
}
func gachaVersionGroups(rows, cards []account.Object, versionOf func(account.Object) string) []gachaVersionGroup {
	groups := map[string]*gachaVersionGroup{}
	get := func(version string) *gachaVersionGroup {
		if groups[version] == nil {
			groups[version] = &gachaVersionGroup{version: version}
		}
		return groups[version]
	}
	for _, card := range cards {
		get(gachaKnownVersion(card)).cards = append(get(gachaKnownVersion(card)).cards, card)
	}
	for _, row := range rows {
		version := versionOf(row)
		g := get(version)
		g.rows = append(g.rows, row)
	}
	out := []gachaVersionGroup{}
	for _, g := range groups {
		out = append(out, *g)
	}
	sort.SliceStable(out, func(i, j int) bool { return gachaVersionNewer(out[i].version, out[j].version) })
	return out
}
func gachaKnownVersion(row account.Object) string {
	v := accountText(row["version"])
	if v == "—" || v == "0" {
		return ""
	}
	return v
}
func gachaVersionNewer(a, b string) bool {
	if a == "" {
		return false
	}
	if b == "" {
		return true
	}
	av, bv := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(av) || i < len(bv); i++ {
		x, y := 0, 0
		if i < len(av) {
			x, _ = strconv.Atoi(av[i])
		}
		if i < len(bv) {
			y, _ = strconv.Atoi(bv[i])
		}
		if x != y {
			return x > y
		}
	}
	return a > b
}
func genshinVersionGroups(rows []account.Object, region string) []gachaVersionGroup {
	return gachaVersionGroups(rows, nil, func(row account.Object) string { v, _ := account.GenshinWishVersion(region, row); return v })
}
func starVersionGroups(rows, cards []account.Object, regions ...string) []gachaVersionGroup {
	// A genuine gacha_id can associate a row to its card. version_id is an opaque
	// pagination cursor, NOT a game version, and item names are not chronology.
	versions := map[string]string{}
	for _, card := range cards {
		id := accountText(card["gacha_id"])
		v := gachaKnownVersion(card)
		if id == "—" {
			continue
		}
		if prior, ok := versions[id]; ok && prior != v {
			versions[id] = ""
		} else if !ok {
			versions[id] = v
		}
	}
	return gachaVersionGroups(rows, cards, func(row account.Object) string {
		if v := gachaKnownVersion(row); v != "" {
			return v
		}
		if v := versions[accountText(row["gacha_id"])]; v != "" {
			return v
		}
		if len(regions) > 0 {
			if v := account.StarRailWishVersion(regions[0], row); v != "" {
				return v + ".0"
			}

			if accountText(row["time"]) == "—" && accountText(row["estimated_time_source"]) == "statistics-id" {
				if v := accountText(row["estimated_version"]); v != "—" && v != "" {
					return v + ".0"
				}
			}
		}
		return ""
	})
}
