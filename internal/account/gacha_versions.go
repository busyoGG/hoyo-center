package account

import (
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed data/gacha-versions-cn.json
var gachaVersionsCN []byte

type gachaVersionInfo struct {
	Name  string
	From  string
	Until string
}

var gachaVersionCatalog = sync.OnceValue(func() map[string]map[string]gachaVersionInfo {
	out := map[string]map[string]gachaVersionInfo{}
	_ = json.Unmarshal(gachaVersionsCN, &out)
	return out
})

// GachaVersionName resolves a release number (not a banner phase) to its CN title.
func GachaVersionName(game, version string) string {
	parts := strings.Split(version, ".")
	if len(parts) < 2 {
		return ""
	}
	return gachaVersionCatalog()[game][strings.Join(parts[:2], ".")].Name
}

// StarRailWishVersion uses explicit server-local draw times, never record IDs
// or the statistics version_id cursor. Unsupported regions stay unassigned.
func StarRailWishVersion(region string, row Object) string {
	if region != "prod_gf_cn" && region != "prod_qd_cn" {
		return ""
	}
	zone := time.FixedZone("CN", 8*3600)
	stamp, e := time.ParseInLocation("2006-01-02 15:04:05", text(row["time"]), zone)
	if e != nil {
		return ""
	}
	for version, entry := range gachaVersionCatalog()["hkrpg"] {
		start, e := time.ParseInLocation("2006-01-02 15:04:05", entry.From, zone)
		if e != nil {
			continue
		}
		end, e := time.ParseInLocation("2006-01-02 15:04:05", entry.Until, zone)
		if e == nil && !stamp.Before(start) && stamp.Before(end) {
			return version
		}
	}
	return ""
}

// StarRailRecordsWithTimes joins previously imported full pulls by immutable
// draw ID AND item identity within the selected role and numeric pool. It does
// not mutate the official snapshot. ID estimates remain separate from real times.
func StarRailRecordsWithTimes(snap *Snapshot, pool *StarPool) []Object {
	numeric := map[string]string{"GachaType_AvatarUp": "11", "GachaType_EquipmentUp": "12", "GachaType_CollabAvatarUp": "21", "GachaType_CollabEquipmentUp": "22", "GachaType_Newbie": "2", "GachaType_Standard": "1"}[pool.Type]
	draws := map[string]Object{}
	for _, p := range snap.ImportedPools {
		if p.Type == numeric {
			for _, row := range p.Records {
				draws[text(row["id"])] = row
			}
		}
	}
	out := make([]Object, 0, len(pool.FiveStar))
	for _, row := range pool.FiveStar {
		copy := Object{}
		for k, v := range row {
			copy[k] = v
		}
		item := object(row["item"])
		itemID := text(item["item_id"])
		if itemID == "" {
			itemID = text(item["id"])
		}
		draw := draws[text(row["id"])]
		if text(row["time"]) == "" && itemID != "" && text(draw["item_id"]) == itemID && text(draw["time"]) != "" {
			copy["time"] = draw["time"]
			copy["time_source"] = "imported-draw"
		}

		if text(copy["time"]) == "" && itemID != "" {
			label, version := StarRailIDEstimate(snap.Role.Region, text(row["id"]))
			if label != "" {
				copy["estimated_time"] = label
				copy["estimated_version"] = version
				copy["estimated_time_source"] = "statistics-id"
			}
		}
		out = append(out, copy)
	}
	return out
}

// StarRailIDEstimate is an opt-in presentation heuristic, not an official time.
// Only recognized hour-watermark IDs are used. A +/- one-hour safety margin
// around the candidate hour keeps release-boundary estimates unassigned; this
// margin is a UI policy, not a proven bound on the statistical service's error.
func StarRailIDEstimate(region, id string) (label, version string) {
	if region != "prod_gf_cn" && region != "prod_qd_cn" {
		return "", ""
	}
	if len(id) != 19 || !digits.MatchString(id) {
		return "", ""
	}
	sec, err := strconv.ParseInt(id[:10], 10, 64)
	if err != nil || sec%3600 != 600 {
		return "", ""
	}
	stamp := time.Unix(sec, 0).UTC().Truncate(time.Hour)
	if stamp.Before(time.Date(2023, 4, 26, 0, 0, 0, 0, time.UTC)) || stamp.After(time.Now()) {
		return "", ""
	}
	zone := time.FixedZone("CN", 8*3600)
	label = "约 " + stamp.In(zone).Format("2006-01-02 15") + " 时"
	from, until := stamp.Add(-time.Hour), stamp.Add(2*time.Hour)
	for v, entry := range gachaVersionCatalog()["hkrpg"] {
		start, e1 := time.ParseInLocation("2006-01-02 15:04:05", entry.From, zone)
		end, e2 := time.ParseInLocation("2006-01-02 15:04:05", entry.Until, zone)
		if e1 == nil && e2 == nil && !from.Before(start) && !until.After(end) {
			return label, v
		}
	}
	return label, ""
}
