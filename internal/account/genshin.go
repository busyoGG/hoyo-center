package account

import (
	"context"
	"sort"
	"strconv"
	"time"
)

const GenshinRecords SnapshotKind = "genshin-pulls"

type GenshinPool struct {
	Type     string   `json:"gacha_type"`
	Records  []Object `json:"records"`
	Complete bool     `json:"pagination_complete"`
}

func GenshinPools() []string { return []string{"301", "302", "200", "100", "500"} }
func GenshinPoolType(kind string) string {
	if kind == "400" {
		return "301"
	}
	return kind
}

// SyncGenshin reads the server-visible history, keeping authkey only in memory.
// A failed page never replaces the previously saved records.
func (c *Client) SyncGenshin(ctx context.Context, s *Session, r Role, store *SnapshotStore) (*Snapshot, error) {
	q, err := c.genshinAuthParameters(ctx, s, r)
	if err != nil {
		return nil, err
	}
	snap := &Snapshot{Version: 1, AccountID: s.aid, Game: "genshin", Kind: GenshinRecords, Role: r, Updated: time.Now().Unix(), Index: Object{}}
	for _, kind := range GenshinPools() {
		pool := GenshinPool{Type: kind}
		end := "0"
		seen := map[string]bool{}
		for page := 1; ; page++ {
			if err = waitPage(ctx, c.pageDelay); err != nil {
				return nil, err
			}
			q.Set("gacha_type", kind)
			q.Set("page", strconv.Itoa(page))
			q.Set("end_id", end)
			d, _, e := c.call(ctx, "Genshin records", "GET", c.genshin, q, nil, nil)
			if e != nil {
				return nil, e
			}
			rows, ok := d["list"].([]any)
			if !ok {
				return nil, ErrInvalidResponse
			}
			if len(rows) == 0 {
				pool.Complete = true
				break
			}
			for _, v := range rows {
				row := object(v)
				id := text(row["id"])
				if text(row["uid"]) != r.GameUID {
					return nil, ErrRoleMismatch
				}
				if !digits.MatchString(id) || seen[id] || GenshinPoolType(text(row["gacha_type"])) != kind {
					return nil, ErrInvalidResponse
				}
				if rank := text(row["rank_type"]); rank != "3" && rank != "4" && rank != "5" {
					return nil, ErrInvalidResponse
				}
				seen[id] = true
				pool.Records = append(pool.Records, row)
			}
			end = text(object(rows[len(rows)-1])["id"])
		}
		sortGenshinRecords(pool.Records)
		snap.GenshinPools = append(snap.GenshinPools, pool)
	}
	if store != nil {
		return store.MergeSave(snap)
	}
	return snap, nil
}

func sortGenshinRecords(rows []Object) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := text(rows[i]["id"]), text(rows[j]["id"])
		if len(a) != len(b) {
			return len(a) < len(b)
		}
		return a < b
	})
}
