package account

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

var ErrUIGF = errors.New("invalid or unsupported UIGF file")
var ErrNoPulls = errors.New("no individual pull records to export")

type uigfInfo struct {
	Version          string          `json:"version,omitempty"`
	Lang             string          `json:"lang,omitempty"`
	LegacyVersion    string          `json:"uigf_version,omitempty"`
	UID              json.RawMessage `json:"uid,omitempty"`
	Timezone         *int            `json:"region_time_zone,omitempty"`
	ExportTimestamp  any             `json:"export_timestamp"`
	ExportApp        string          `json:"export_app"`
	ExportAppVersion string          `json:"export_app_version"`
}
type uigfEntry struct {
	UID      json.RawMessage `json:"uid"`
	Timezone int             `json:"timezone"`
	Lang     string          `json:"lang,omitempty"`
	List     []Object        `json:"list"`
}
type uigfFile struct {
	Info     uigfInfo    `json:"info"`
	Genshin  []uigfEntry `json:"hk4e,omitempty"`
	StarRail []uigfEntry `json:"hkrpg,omitempty"`
	ZZZ      []uigfEntry `json:"nap,omitempty"`
	List     []Object    `json:"list,omitempty"`
}

func pullGame(r Role) string {
	switch r.GameBiz {
	case "hk4e_cn":
		return "genshin"
	case "hkrpg_cn":
		return "star-rail"
	case "nap_cn":
		return "zzz"
	}
	return ""
}
func pullPools(s *Snapshot) []GenshinPool {
	if s.Game == "genshin" {
		return s.GenshinPools
	}
	return s.ImportedPools
}

// IndividualPulls returns actual stored draws, not statistics/progress nodes.
func (s *Snapshot) IndividualPulls() []Object {
	if s == nil {
		return nil
	}
	var rows []Object
	for _, p := range pullPools(s) {
		rows = append(rows, p.Records...)
	}
	sortGenshinRecords(rows)
	return rows
}

func uigfUID(raw json.RawMessage) string {
	var v any
	if decode(raw, &v) != nil {
		return ""
	}
	return text(v)
}
func pullKind(game, kind string) (string, bool) {
	switch game {
	case "genshin":
		for _, k := range []string{"100", "200", "301", "302", "400", "500"} {
			if kind == k {
				return GenshinPoolType(k), true
			}
		}
	case "star-rail":
		for _, k := range []string{"1", "2", "11", "12", "21", "22"} {
			if kind == k {
				return k, true
			}
		}
	case "zzz":
		for _, k := range []string{"1", "2", "3", "5"} {
			if kind == k {
				return k, true
			}
		}
	}
	return "", false
}

func normalizePull(row Object, game, uid string, offset int) (Object, string, error) {
	id := text(row["id"])
	kind := text(row["gacha_type"])
	pool, ok := pullKind(game, kind)
	if !ok || !digits.MatchString(id) || len(id) > 19 || !nonempty(row["item_id"]) {
		return nil, "", ErrUIGF
	}
	if game == "star-rail" && !nonempty(row["gacha_id"]) {
		return nil, "", ErrUIGF
	}
	if v := text(row["uid"]); v != "" && v != uid {
		return nil, "", ErrRoleMismatch
	}
	date, e := time.ParseInLocation("2006-01-02 15:04:05", text(row["time"]), time.FixedZone("UIGF", offset*3600))
	if e != nil {
		return nil, "", ErrUIGF
	}
	// Persist all CN draws in server local time, never the desktop timezone.
	out := Object{"id": id, "gacha_type": kind, "item_id": text(row["item_id"]), "time": date.In(time.FixedZone("CN", 8*3600)).Format("2006-01-02 15:04:05")}
	for _, key := range []string{"name", "item_type", "rank_type", "count", "gacha_id"} {
		if v := text(row[key]); v != "" {
			out[key] = v
		}
	}
	if rank := text(out["rank_type"]); rank != "" {
		if game == "zzz" {
			if rank != "2" && rank != "3" && rank != "4" {
				return nil, "", ErrUIGF
			}
		} else if rank != "3" && rank != "4" && rank != "5" {
			return nil, "", ErrUIGF
		}
	}
	if game == "genshin" {
		if v := text(row["uigf_gacha_type"]); v != "" && v != pool {
			return nil, "", ErrUIGF
		}
		out["uigf_gacha_type"] = pool
	}
	return out, pool, nil
}

// ParseUIGF selects only the current role. No file-supplied account identity or
// credential field is copied. Statistics-only data is never converted to draws.
func ParseUIGF(b []byte, aid string, r Role) (*Snapshot, error) {
	var f uigfFile
	if decode(b, &f) != nil {
		return nil, ErrUIGF
	}
	game := pullGame(r)
	if game == "" || !validRole(r) || !digits.MatchString(aid) {
		return nil, ErrRoleMismatch
	}
	entries := f.Genshin
	if game == "star-rail" {
		entries = f.StarRail
	}
	if game == "zzz" {
		entries = f.ZZZ
	}
	switch f.Info.Version {
	case "v4.0", "v4.1", "v4.2":
	default:
		version := strings.TrimPrefix(f.Info.LegacyVersion, "v")
		if game != "genshin" || (version != "2.2" && version != "2.3" && version != "2.4" && version != "3.0") {
			return nil, ErrUIGF
		}
		offset := 8
		if f.Info.Timezone != nil {
			offset = *f.Info.Timezone
		}
		uid := uigfUID(f.Info.UID)
		if uid == "" && len(f.List) > 0 {
			uid = text(f.List[0]["uid"])
		}
		raw, _ := json.Marshal(uid)
		entries = []uigfEntry{{UID: raw, Timezone: offset, Lang: f.Info.Lang, List: f.List}}
	}
	snap := &Snapshot{Version: 1, AccountID: aid, Game: game, Role: r, Updated: time.Now().Unix(), Index: Object{}}
	switch game {
	case "genshin":
		snap.Kind = GenshinRecords
	case "star-rail":
		snap.Kind = StarRailStatistics
	case "zzz":
		snap.Kind = ZZZStatistics
	}
	pools := map[string][]Object{}
	seen := map[string]Object{}
	matched := false
	for _, entry := range entries {
		if uigfUID(entry.UID) != r.GameUID {
			continue
		}
		matched = true
		if entry.Timezone < -12 || entry.Timezone > 14 {
			return nil, ErrUIGF
		}
		// Names in other languages must not be matched against Chinese UP lists.
		if entry.Lang != "" && entry.Lang != "zh-cn" {
			return nil, fmt.Errorf("%w: language must be zh-cn", ErrUIGF)
		}
		for _, row := range entry.List {
			out, kind, e := normalizePull(row, game, r.GameUID, entry.Timezone)
			if e != nil {
				return nil, e
			}
			id := text(out["id"])
			if old, ok := seen[id]; ok {
				if text(old["item_id"]) != text(out["item_id"]) || text(old["gacha_type"]) != text(out["gacha_type"]) || text(old["time"]) != text(out["time"]) {
					return nil, ErrUIGF
				}
				continue
			}
			seen[id] = out
			pools[kind] = append(pools[kind], out)
		}
	}
	if !matched {
		return nil, ErrRoleMismatch
	}
	kinds := []string{}
	for kind := range pools {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	var result []GenshinPool
	for _, kind := range kinds {
		rows := pools[kind]
		sortGenshinRecords(rows)
		result = append(result, GenshinPool{Type: kind, Records: rows})
	}
	if game == "genshin" {
		snap.GenshinPools = result
	} else {
		snap.ImportedPools = result
	}
	return snap, nil
}

// ImportUIGF merges the full validated file only after role/format checks pass.
func (s *SnapshotStore) ImportUIGF(b []byte, aid string, r Role) (*Snapshot, int, error) {
	next, e := ParseUIGF(b, aid, r)
	if e != nil {
		return nil, 0, e
	}
	count := len(next.IndividualPulls())
	saved, e := s.savePulls(next)
	return saved, count, e
}

// savePulls preserves official aggregates and their sync timestamp atomically.
func (s *SnapshotStore) savePulls(next *Snapshot) (*Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, e := s.load(next.AccountID, next.Game, next.Role)
	if e != nil && !errors.Is(e, ErrNotFound) {
		return nil, e
	}
	if old != nil {
		// Duplicate IDs represent one draw. Keep saved optional names/rarity when
		// an interchange file omits them, and reject contradictory identities.
		prior := map[string]Object{}
		for _, row := range old.IndividualPulls() {
			prior[text(row["id"])] = row
		}
		for _, pool := range pullPools(next) {
			for _, row := range pool.Records {
				if existing := prior[text(row["id"])]; existing != nil {
					for _, key := range []string{"item_id", "gacha_type", "time"} {
						if text(existing[key]) != text(row[key]) {
							return nil, ErrUIGF
						}
					}
					for key, value := range existing {
						if !nonempty(row[key]) {
							row[key] = value
						}
					}
				}
			}
		}
		next.Index = old.Index
		next.Brief = old.Brief
		next.Updated = old.Updated
	}
	saved, e := s.mergeSave(next)
	return saved, e
}

func (s *Snapshot) ExportUIGF() ([]byte, error) {
	clean, e := cleanSnapshot(s)
	if e != nil {
		return nil, e
	}
	rows := clean.IndividualPulls()
	if len(rows) == 0 {
		return nil, ErrNoPulls
	}
	list := make([]Object, 0, len(rows))
	for _, row := range rows {
		out, _, e := normalizePull(row, clean.Game, clean.Role.GameUID, 8)
		if e != nil {
			return nil, e
		}
		// UIGF fields are explicitly selected; credentials/URLs and internal account
		// IDs can never enter an export. Optional names/rarity remain optional.
		list = append(list, out)
	}
	uid, _ := json.Marshal(clean.Role.GameUID)
	entry := uigfEntry{UID: uid, Timezone: 8, Lang: "zh-cn", List: list}
	f := uigfFile{Info: uigfInfo{Version: "v4.2", ExportTimestamp: time.Now().Unix(), ExportApp: "Hoyo Center", ExportAppVersion: "mygo"}}
	switch clean.Game {
	case "genshin":
		f.Genshin = []uigfEntry{entry}
	case "star-rail":
		f.StarRail = []uigfEntry{entry}
	case "zzz":
		f.ZZZ = []uigfEntry{entry}
	}
	return json.MarshalIndent(f, "", "  ")
}

// Kept separate from official summary pools so importing raw draws never adds
// them to summary counters or duplicates server-supplied five-star nodes.
func validateImportedPools(s *Snapshot) error {
	seen := map[string]bool{}
	for i, p := range s.ImportedPools {
		if _, ok := pullKind(s.Game, p.Type); !ok {
			return ErrUIGF
		}
		for j, row := range p.Records {
			out, kind, e := normalizePull(row, s.Game, s.Role.GameUID, 8)
			if e != nil || kind != p.Type || seen[text(row["id"])] {
				return ErrUIGF
			}
			seen[text(row["id"])] = true
			p.Records[j] = out
		}
		sortGenshinRecords(p.Records)
		s.ImportedPools[i] = p
	}
	return nil
}

func mergePullPools(next, old []GenshinPool) []GenshinPool {
	pools := map[string]GenshinPool{}
	for _, list := range [][]GenshinPool{old, next} {
		for _, p := range list {
			if prior, ok := pools[p.Type]; ok {
				p.Records = mergeStarRows(prior.Records, p.Records)
			}
			sortGenshinRecords(p.Records)
			pools[p.Type] = p
		}
	}
	out := []GenshinPool{}
	for _, p := range pools {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		a, _ := strconv.Atoi(out[i].Type)
		b, _ := strconv.Atoi(out[j].Type)
		return a < b
	})
	return out
}
