package account

import (
	"embed"
	"encoding/json"
	"slices"
	"time"
)

// Source and attribution: docs/genshin-records.md. This is a CN historical
// schedule, not an official per-account statistics response.
//
//go:embed data/genshin-banners-cn.json
var genshinBannerFiles embed.FS

type genshinBanner struct {
	Version    string   `json:"version"`
	From       string   `json:"from"`
	To         string   `json:"to"`
	Characters []string `json:"characters"`
	Weapons    []string `json:"weapons"`
}

var genshinBanners = func() []genshinBanner {
	b, err := genshinBannerFiles.ReadFile("data/genshin-banners-cn.json")
	if err != nil {
		panic(err)
	}
	var periods []genshinBanner
	if err = json.Unmarshal(b, &periods); err != nil {
		panic(err)
	}
	return periods
}()

// GenshinUP matches five-star activity wishes against the CN banner schedule.
// known=false leaves missing/out-of-range data unlabelled. Chronicled wishes
// do not expose the selected fate target, so are deliberately not classified.
func GenshinUP(kind, region string, row Object) (up, known bool) {
	if (region != "cn_gf01" && region != "cn_qd01") || text(row["rank_type"]) != "5" {
		return false, false
	}
	kind = GenshinPoolType(kind)
	if kind != "301" && kind != "302" {
		return false, false
	}
	timestamp := text(row["time"])
	if _, err := time.Parse("2006-01-02 15:04:05", timestamp); err != nil {
		return false, false
	}
	name := text(row["name"])
	if name == "" {
		return false, false
	}
	// All strings use the same CN local-time format. Do not interpret them in
	// the computer timezone; moving the UI to another timezone changes nothing.
	for _, period := range genshinBanners {
		if timestamp < period.From || timestamp > period.To {
			continue
		}
		names := period.Characters
		if kind == "302" {
			names = period.Weapons
		}
		return slices.Contains(names, name), true
	}
	return false, false
}

// GenshinWishVersion uses the checked-in CN schedule, not the host timezone.
// Gaps, unknown dates and unsupported regions remain explicitly unassigned.
func GenshinWishVersion(region string, row Object) (string, bool) {
	if region != "cn_gf01" && region != "cn_qd01" {
		return "", false
	}
	timestamp := text(row["time"])
	if _, err := time.Parse("2006-01-02 15:04:05", timestamp); err != nil {
		return "", false
	}
	for _, period := range genshinBanners {
		if timestamp >= period.From && timestamp <= period.To {
			return period.Version, true
		}
	}
	return "", false
}
