package account

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type SnapshotKind string

const (
	ZZZStatistics      SnapshotKind = "zzz-statistics"
	StarRailStatistics SnapshotKind = "star-rail-statistics-five-star"
)

// StarPool keeps actual item-bearing five-star nodes separate from official
// progress nodes. Complete means pagination ended, not that all historical data
// is available forever. Neither collection represents full individual pulls.
type StarPool struct {
	Type     string   `json:"gacha_type"`
	Stat     Object   `json:"stat"`
	FiveStar []Object `json:"five_star"`
	Progress []Object `json:"progress"`
	Complete bool     `json:"pagination_complete"`
}

// Snapshot is safe to serialize/export: credential response objects are never
// stored, and the store applies a statistics-only field allow-list recursively.
type Snapshot struct {
	Version       int           `json:"version"`
	AccountID     string        `json:"account_id,omitempty"`
	Game          string        `json:"game,omitempty"`
	Kind          SnapshotKind  `json:"kind,omitempty"`
	Role          Role          `json:"role"`
	Updated       int64         `json:"updated"`
	Index         Object        `json:"index"`
	Brief         Object        `json:"brief,omitempty"`
	Pools         []Object      `json:"pools,omitempty"`
	StarPools     []StarPool    `json:"star_pools,omitempty"`
	GenshinPools  []GenshinPool `json:"genshin_pools,omitempty"`
	ImportedPools []GenshinPool `json:"imported_pulls,omitempty"`
	PullsUpdated  int64         `json:"pulls_updated,omitempty"`
}

// SnapshotStore uses <stateDir>/accounts/<aid>/<game>/<region>-<uid>.json,
// compatible with the Rust ZZZ location. One store should be shared per process.
// Writes are 0600 atomic replacements, directories 0700. Malformed existing
// snapshots cause an error instead of silently destroying historical records.
type SnapshotStore struct {
	root string
	mu   sync.Mutex
}

func NewSnapshotStore(stateDir string) *SnapshotStore { return &SnapshotStore{root: stateDir} }
func (s *SnapshotStore) path(aid, game string, r Role) (string, error) {
	if s == nil || s.root == "" || !digits.MatchString(aid) || !validRole(r) {
		return "", ErrSnapshot
	}
	if (game != "zzz" || r.GameBiz != "nap_cn") && (game != "star-rail" || r.GameBiz != "hkrpg_cn") && (game != "genshin" || r.GameBiz != "hk4e_cn") {
		return "", ErrSnapshot
	}
	return filepath.Join(s.root, "accounts", aid, game, r.Region+"-"+r.GameUID+".json"), nil
}
func (s *SnapshotStore) Load(aid, game string, r Role) (*Snapshot, error) {
	if s == nil {
		return nil, ErrSnapshot
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load(aid, game, r)
}
func (s *SnapshotStore) load(aid, game string, r Role) (*Snapshot, error) {
	path, e := s.path(aid, game, r)
	if e != nil {
		return nil, e
	}
	info, e := os.Lstat(path)
	if errors.Is(e, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if e != nil || !info.Mode().IsRegular() || info.Size() > 64*1024*1024 {
		return nil, ErrSnapshot
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, ErrSnapshot
	}
	var snap Snapshot
	if decode(b, &snap) != nil || snap.Version != 1 {
		return nil, ErrSnapshot
	}
	// Rust snapshots lack game, account_id, kind and role.game_biz. Their path is
	// already account scoped. Only allow this legacy shape for ZZZ.
	if game == "zzz" && snap.AccountID == "" && snap.Game == "" && snap.Kind == "" {
		snap.AccountID = aid
		snap.Game = game
		snap.Kind = ZZZStatistics
		if snap.Role.GameBiz == "" {
			snap.Role.GameBiz = "nap_cn"
		}
	}
	if snap.AccountID != aid || snap.Game != game || !sameRole(snap.Role, r) {
		return nil, ErrSnapshot
	}
	return cleanSnapshot(&snap)
}

// MergeSave merges under a mutex and writes only after validating both snapshots.
// Fresh totals win; historical ZZZ pools and Star Rail item nodes are retained.
func (s *SnapshotStore) MergeSave(next *Snapshot) (*Snapshot, error) {
	if s == nil {
		return nil, ErrSnapshot
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mergeSave(next)
}
func (s *SnapshotStore) mergeSave(next *Snapshot) (*Snapshot, error) {
	clean, e := cleanSnapshot(next)
	if e != nil {
		return nil, e
	}
	path, e := s.path(clean.AccountID, clean.Game, clean.Role)
	if e != nil {
		return nil, e
	}
	old, e := s.load(clean.AccountID, clean.Game, clean.Role)
	if e != nil && !errors.Is(e, ErrNotFound) {
		return nil, e
	}
	if old != nil {
		mergeSnapshot(clean, old)
	}
	b, e := json.MarshalIndent(clean, "", "  ")
	if e != nil {
		return nil, ErrSnapshot
	}
	dir := filepath.Dir(path)
	if os.MkdirAll(dir, 0700) != nil {
		return nil, ErrSnapshot
	}
	f, e := os.CreateTemp(dir, ".snapshot-*")
	if e != nil {
		return nil, ErrSnapshot
	}
	name := f.Name()
	defer os.Remove(name)
	if f.Chmod(0600) != nil {
		f.Close()
		return nil, ErrSnapshot
	}
	if _, e = f.Write(b); e != nil {
		f.Close()
		return nil, ErrSnapshot
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return nil, ErrSnapshot
	}
	if f.Close() != nil {
		return nil, ErrSnapshot
	}
	if os.Rename(name, path) != nil {
		return nil, ErrSnapshot
	}
	if d, e := os.Open(dir); e == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return clean, nil
}

// Export returns sanitized snapshot JSON only, never Vault credentials or URLs
// containing authentication parameters. It does not create a file.
func (s *Snapshot) Export() ([]byte, error) {
	clean, e := cleanSnapshot(s)
	if e != nil {
		return nil, e
	}
	return json.MarshalIndent(clean, "", "  ")
}

// Only known statistics fields are persisted. Unknown token/cookie/server
// diagnostics cannot accidentally be written with raw response preservation.
var statsFields = func() map[string]bool {
	m := map[string]bool{}
	for _, k := range strings.Fields(`uigf_gacha_type time cur_ver head_icon_url big_icon element_id path_id total_pull_count obtained_character_count type_stats total_gacha_count total_s_count total_count total_s total_up s_count up_count avr_up_count next_s_cur_times gacha_type has_data_vers gacha_state cur_item_list cur_records item_id record_time sort count is_up up_tag version start_ts end_ts name icon item_type rank_type rarity id uuid gacha_count got_item item items cards gacha_id version_id pool_name up_item total_num total_gacha_num total_five_star_num five_star_count five_star_num avatar_count equipment_count average_count average_up_count avg_count avg_up_count up_rate s_rate total_up_count total_five_star_count total_up_num cur_count pity_count total avg description value type bg_icon rarity_icon is_new is_collab title pool_id pool_type start_time end_time gacha_num total_gacha five_star_num gacha_times total_times up_times avg_times up_avg_times total_cost gacha_count_avg total_avg_count total_avatar_count total_equipment_count has_data versions cur_version avatar equipment`) {
		m[k] = true
	}
	return m
}()

func sanitize(v any) any {
	if o := object(v); o != nil {
		out := Object{}
		for k, val := range o {
			if statsFields[k] {
				if safe := sanitize(val); safe != nil {
					out[k] = safe
				}
			}
		}
		return out
	}
	switch val := v.(type) {
	case []any:
		out := make([]any, 0, len(val))
		for _, x := range val {
			out = append(out, sanitize(x))
		}
		return out
	case string:
		lower := strings.ToLower(val)
		for _, key := range []string{"authkey", "stoken", "cookie_token", "e_hkrpg_token", "game_token", "gametoken", "account_mid", "set-cookie"} {
			if strings.Contains(lower, key) {
				return nil
			}
		}
		if strings.Contains(lower, "://") {
			// Official icons are display-only; discard URLs with query or fragment so
			// signed URLs can never reach snapshots or export.
			if !strings.HasPrefix(lower, "https://") || strings.ContainsAny(val, "?#@") {
				return nil
			}
		}
		return val
	case bool, json.Number, nil:
		return val
	}
	return nil
}
func cleanSnapshot(s *Snapshot) (*Snapshot, error) {
	if s == nil || s.Version != 1 || !digits.MatchString(s.AccountID) || !validRole(s.Role) {
		return nil, ErrSnapshot
	}
	if (s.Game != "zzz" || s.Kind != ZZZStatistics || s.Role.GameBiz != "nap_cn") && (s.Game != "star-rail" || s.Kind != StarRailStatistics || s.Role.GameBiz != "hkrpg_cn") && (s.Game != "genshin" || s.Kind != GenshinRecords || s.Role.GameBiz != "hk4e_cn") {
		return nil, ErrSnapshot
	}
	// Round-trip normalizes caller-supplied integer values without float64 loss,
	// and makes a deep copy so merging cannot mutate callers' snapshots.
	b, e := json.Marshal(s)
	if e != nil {
		return nil, ErrSnapshot
	}
	var out Snapshot
	if decode(b, &out) != nil {
		return nil, ErrSnapshot
	}
	out.Index = object(sanitize(out.Index))
	out.Brief = object(sanitize(out.Brief))
	for i, p := range out.Pools {
		if validateIdentity(p, out.Role) != nil {
			return nil, ErrRoleMismatch
		}
		out.Pools[i] = object(sanitize(p))
	}
	seen := map[string]bool{}
	allowed := map[string]bool{}
	for _, k := range StarRailPools() {
		allowed[k] = true
	}
	for i, p := range out.StarPools {
		if !allowed[p.Type] || seen[p.Type] {
			return nil, ErrSnapshot
		}
		seen[p.Type] = true
		p.Stat = object(sanitize(p.Stat))
		for j, row := range p.FiveStar {
			if validateIdentity(row, out.Role) != nil {
				return nil, ErrRoleMismatch
			}
			row = object(sanitize(row))
			if len(object(row["item"])) == 0 || (!nonempty(row["uuid"]) && !nonempty(row["id"])) {
				return nil, ErrSnapshot
			}
			p.FiveStar[j] = row
		}
		for j, row := range p.Progress {
			if validateIdentity(row, out.Role) != nil {
				return nil, ErrRoleMismatch
			}
			p.Progress[j] = object(sanitize(row))
		}
		out.StarPools[i] = p
	}
	if e := validateImportedPools(&out); e != nil {
		return nil, e
	}
	seenPools := map[string]bool{}
	for i, p := range out.GenshinPools {
		valid := false
		for _, kind := range GenshinPools() {
			if kind == p.Type {
				valid = true
			}
		}
		if !valid || seenPools[p.Type] {
			return nil, ErrSnapshot
		}
		seenPools[p.Type] = true
		ids := map[string]bool{}
		for j, row := range p.Records {
			if validateIdentity(row, out.Role) != nil {
				return nil, ErrRoleMismatch
			}
			id := text(row["id"])
			if !digits.MatchString(id) || ids[id] || GenshinPoolType(text(row["gacha_type"])) != p.Type {
				return nil, ErrSnapshot
			}
			ids[id] = true
			p.Records[j] = object(sanitize(row))
		}
		sortGenshinRecords(p.Records)
		out.GenshinPools[i] = p
	}
	return &out, nil
}
func keyFields(o Object, fields ...string) string {
	values := []any{}
	for _, f := range fields {
		values = append(values, o[f])
	}
	b, _ := json.Marshal(values)
	return string(b)
}
func mergeSnapshot(next, old *Snapshot) {
	if next.AccountID != old.AccountID || next.Game != old.Game || next.Kind != old.Kind || !sameRole(next.Role, old.Role) {
		return
	}
	next.ImportedPools = mergePullPools(next.ImportedPools, old.ImportedPools)
	if next.PullsUpdated < old.PullsUpdated {
		next.PullsUpdated = old.PullsUpdated
	}
	if next.Game == "genshin" {
		merged := map[string]GenshinPool{}
		for _, p := range old.GenshinPools {
			merged[p.Type] = p
		}
		for _, p := range next.GenshinPools {
			if prior, ok := merged[p.Type]; ok {
				p.Complete = p.Complete || prior.Complete
				p.Records = mergeStarRows(prior.Records, p.Records)
			}
			sortGenshinRecords(p.Records)
			merged[p.Type] = p
		}
		next.GenshinPools = nil
		for _, kind := range GenshinPools() {
			if p, ok := merged[kind]; ok {
				next.GenshinPools = append(next.GenshinPools, p)
			}
		}
	} else if next.Game == "zzz" {
		merged := map[string]Object{}
		for _, list := range [][]Object{old.Pools, next.Pools} {
			for _, p := range list {
				// Normalize enum vs numeric pool types so migrations cannot split a pool.
				cp := Object{}
				for k, v := range p {
					cp[k] = v
				}
				if n, ok := ZZZPoolType(cp["gacha_type"]); ok {
					cp["gacha_type"] = json.Number(strconvI(n))
				}
				k := keyFields(cp, "gacha_type", "version", "start_ts", "end_ts")
				if prior := merged[k]; prior != nil {
					cp["cur_records"] = mergeMultiset(array(prior["cur_records"]), array(cp["cur_records"]))
				}
				merged[k] = cp
			}
		}
		next.Pools = nil
		keys := []string{}
		for k := range merged {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			next.Pools = append(next.Pools, merged[k])
		}
	} else {
		merged := map[string]StarPool{}
		order := []string{}
		for _, p := range old.StarPools {
			merged[p.Type] = p
			order = append(order, p.Type)
		}
		for _, p := range next.StarPools {
			if prior, ok := merged[p.Type]; ok {
				p.FiveStar = mergeStarRows(prior.FiveStar, p.FiveStar)
				p.Stat = mergeCards(p.Stat, prior.Stat)
			} else {
				order = append(order, p.Type)
			}
			merged[p.Type] = p
		}
		next.StarPools = nil
		for _, k := range order {
			next.StarPools = append(next.StarPools, merged[k])
		}
	}
}
func strconvI(n int) string { b, _ := json.Marshal(n); return string(b) }
func mergeMultiset(old, new []any) []any {
	key := func(v any) string {
		return keyFields(object(v), "item_id", "record_time", "sort", "count", "is_up", "up_tag")
	}
	counts := map[string]int{}
	out := append([]any{}, old...)
	for _, v := range old {
		counts[key(v)]++
	}
	for _, v := range new {
		k := key(v)
		if counts[k] > 0 {
			counts[k]--
		} else {
			out = append(out, v)
		}
	}
	return out
}
func mergeStarRows(old, new []Object) []Object {
	out := []Object{}
	positions := map[string]int{}
	for _, list := range [][]Object{old, new} {
		for _, r := range list {
			k := text(r["uuid"])
			if k == "" {
				k = "id:" + text(r["id"])
			}
			if pos, ok := positions[k]; ok {
				out[pos] = r
			} else {
				positions[k] = len(out)
				out = append(out, r)
			}
		}
	}
	return out
}
func mergeCards(next, old Object) Object {
	if next == nil {
		next = Object{}
	}
	merged := map[string]any{}
	order := []string{}
	for _, o := range []Object{old, next} {
		for _, v := range array(o["cards"]) {
			row := object(v)
			k := keyFields(row, "gacha_id", "version", "pool_name")
			if _, ok := merged[k]; !ok {
				order = append(order, k)
			}
			merged[k] = v
		}
	}
	cards := []any{}
	for _, k := range order {
		cards = append(cards, merged[k])
	}
	next["cards"] = cards
	return next
}
