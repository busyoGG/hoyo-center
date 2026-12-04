package account

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

// SyncZZZPulls reads actual individual draws, not the official summary nodes.
// All pools must succeed before saving; older UIGF history remains merged by ID.
func (c *Client) SyncZZZPulls(ctx context.Context, s *Session, r Role, store *SnapshotStore, progress func(int)) (*Snapshot, error) {
	if s == nil {
		return nil, ErrCredentials
	}
	if r.GameBiz != "nap_cn" || !validRole(r) {
		return nil, ErrRoleMismatch
	}
	roles, err := c.AppRoles(ctx, s)
	if err != nil {
		return nil, err
	}
	if err = requireRole(roles, r); err != nil {
		return nil, err
	}
	h, err := c.authorized(s)
	if err != nil {
		return nil, err
	}
	uid, err := strconv.ParseUint(r.GameUID, 10, 64)
	if err != nil {
		return nil, ErrRoleMismatch
	}
	body, _ := jsonBody(Object{"auth_appid": "webview_gacha", "game_biz": "nap_cn", "game_uid": uid, "region": r.Region})
	d, _, err := c.call(ctx, "ZZZ genAuthKey", "POST", c.binding+"/binding/api/genAuthKey", nil, body, h)
	if err != nil {
		return nil, err
	}
	if number(d["authkey_ver"]) != 1 || number(d["sign_type"]) != 2 || !nonempty(d["authkey"]) {
		return nil, ErrInvalidResponse
	}
	key, err := url.PathUnescape(text(d["authkey"]))
	if err != nil {
		return nil, ErrInvalidResponse
	}
	q := url.Values{"authkey": {key}, "authkey_ver": {"1"}, "sign_type": {"2"}, "auth_appid": {"webview_gacha"}, "game_biz": {"nap_cn"}, "region": {r.Region}, "lang": {"zh-cn"}, "size": {"20"}}
	snap := &Snapshot{Version: 1, AccountID: s.aid, Game: "zzz", Kind: ZZZStatistics, Role: r, Index: Object{}, PullsUpdated: time.Now().Unix()}
	count := 0
	seen := map[string]bool{}
	for _, kind := range []string{"2", "3", "1", "5"} {
		pool := GenshinPool{Type: kind}
		end := "0"
		for page := 1; ; page++ {
			if err = waitPage(ctx, c.pageDelay); err != nil {
				return nil, err
			}
			q.Set("real_gacha_type", kind)
			q.Set("page", strconv.Itoa(page))
			q.Set("end_id", end)
			d, _, err = c.call(ctx, "ZZZ individual records", "GET", c.zzzPulls, q, nil, nil)
			if err != nil {
				return nil, err
			}
			rows, ok := d["list"].([]any)
			if !ok {
				return nil, ErrInvalidResponse
			}
			if len(rows) == 0 {
				pool.Complete = true
				break
			}
			// The official CN response declares its server-local timezone.
			offset := 8
			if zone, ok := d["region_time_zone"]; ok {
				offset = number(zone)
				if offset < -12 || offset > 14 {
					return nil, ErrInvalidResponse
				}
			}
			for _, v := range rows {
				row := object(v)
				if text(row["uid"]) != r.GameUID {
					return nil, ErrRoleMismatch
				}
				out, poolKind, e := normalizePull(row, "zzz", r.GameUID, offset)
				if e != nil || poolKind != kind || seen[text(out["id"])] {
					return nil, ErrInvalidResponse
				}
				rank := text(out["rank_type"])
				if rank != "2" && rank != "3" && rank != "4" {
					return nil, ErrInvalidResponse
				}
				seen[text(out["id"])] = true
				pool.Records = append(pool.Records, out)
				count++
			}
			end = text(object(rows[len(rows)-1])["id"])
			if progress != nil {
				progress(count)
			}
		}
		sortGenshinRecords(pool.Records)
		snap.ImportedPools = append(snap.ImportedPools, pool)
	}
	if store != nil {
		return store.savePulls(snap)
	}
	return snap, nil
}
