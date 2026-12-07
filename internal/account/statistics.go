package account

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// StarRailPools lists the six official statistics pool names (not the numeric
// full-pull API pool types). These endpoints do not return individual 3/4-star pulls.
func StarRailPools() []string {
	return []string{"GachaType_AvatarUp", "GachaType_EquipmentUp", "GachaType_CollabAvatarUp", "GachaType_CollabEquipmentUp", "GachaType_Newbie", "GachaType_Standard"}
}

// ZZZPoolType accepts the numeric and official enum forms.
func ZZZPoolType(v any) (int, bool) {
	if n, e := strconv.Atoi(text(v)); e == nil && n > 0 {
		return n, true
	}
	n, ok := map[string]int{"GACHA_TYPE_PERMANENT": 1, "GACHA_TYPE_CHARACTER_UP": 2, "GACHA_TYPE_WEAPON_UP": 3, "GACHA_TYPE_BANGBOO": 5, "GACHA_TYPE_CHARACTER_RETURN": 102, "GACHA_TYPE_WEAPON_RETURN": 103}[text(v)]
	return n, ok
}
func validateIdentity(d Object, r Role) error {
	for _, key := range []string{"uid", "game_uid", "badge_uid"} {
		if v := text(d[key]); v != "" && v != r.GameUID {
			return ErrRoleMismatch
		}
	}
	for _, key := range []string{"region", "badge_region"} {
		if v := text(d[key]); v != "" && v != r.Region {
			return ErrRoleMismatch
		}
	}
	if v := text(d["game_biz"]); v != "" && v != r.GameBiz {
		return ErrRoleMismatch
	}
	for _, v := range d {
		if nested := object(v); nested != nil {
			if e := validateIdentity(nested, r); e != nil {
				return e
			}
		}
		if list, ok := v.([]any); ok {
			for _, entry := range list {
				if nested := object(entry); nested != nil {
					if e := validateIdentity(nested, r); e != nil {
						return e
					}
				}
			}
		}
	}
	return nil
}
func (c *Client) zzzCall(ctx context.Context, cred *Credential, r Role, path string, extra url.Values) (Object, error) {
	q := url.Values{"uid": {r.GameUID}, "region": {r.Region}}
	for k, v := range extra {
		q[k] = v
	}
	d, _, e := c.call(ctx, "ZZZ statistics", "GET", c.zzz+path, q, nil, http.Header{"Cookie": {cred.cookie}, "Referer": {"https://act.mihoyo.com/zzz/event/gacha-record/index.html"}})
	if e == nil {
		e = validateIdentity(d, r)
	}
	return d, e
}

// FetchZZZ reads official summaries and all reported historical versions. It
// checks role ownership first and does not save until the entire fetch succeeds.
func (c *Client) FetchZZZ(ctx context.Context, cred *Credential, r Role) (*Snapshot, error) {
	if cred == nil || r.GameBiz != "nap_cn" || !validRole(r) {
		return nil, ErrRoleMismatch
	}
	roles, e := c.WebRoles(ctx, cred)
	if e != nil {
		return nil, e
	}
	if e = requireRole(roles, r); e != nil {
		return nil, e
	}
	index, e := c.zzzCall(ctx, cred, r, "/api/zzz/index", nil)
	if e != nil {
		return nil, e
	}
	stats, ok := index["type_stats"].([]any)
	if !ok {
		return nil, ErrInvalidResponse
	}
	pools := []Object{}
	for _, v := range stats {
		stat := object(v)
		kind, ok := ZZZPoolType(stat["gacha_type"])
		if !ok {
			continue
		}
		k := strconv.Itoa(kind)
		current, e := c.zzzCall(ctx, cred, r, "/api/zzz/cur_pool_stat", url.Values{"gacha_type": {k}})
		if e != nil {
			return nil, e
		}
		rows, e := objectList(current, "list", r)
		if e != nil {
			return nil, e
		}
		pools = append(pools, rows...)
		versions := []string{}
		seen := map[string]bool{}
		for _, v := range array(stat["has_data_vers"]) {
			ver := text(v)
			if ver != "" && ver != text(index["cur_ver"]) && !seen[ver] {
				versions = append(versions, ver)
				seen[ver] = true
			}
		}
		for start := 0; start < len(versions); start += 4 {
			end := start + 4
			if end > len(versions) {
				end = len(versions)
			}
			historic, e := c.zzzCall(ctx, cred, r, "/api/zzz/hist_pool_stat", url.Values{"gacha_type": {k}, "vers": {strings.Join(versions[start:end], ",")}})
			if e != nil {
				return nil, e
			}
			rows, e := objectList(historic, "list", r)
			if e != nil {
				return nil, e
			}
			pools = append(pools, rows...)
		}
	}
	snap := &Snapshot{Version: 1, AccountID: cred.aid, Game: "zzz", Kind: ZZZStatistics, Role: r, Updated: time.Now().Unix(), Index: index, Pools: pools}
	return cleanSnapshot(snap)
}
func objectList(d Object, key string, r Role) ([]Object, error) {
	rows, ok := d[key].([]any)
	if !ok {
		return nil, ErrInvalidResponse
	}
	out := make([]Object, 0, len(rows))
	for _, v := range rows {
		o := object(v)
		if o == nil {
			return nil, ErrInvalidResponse
		}
		if e := validateIdentity(o, r); e != nil {
			return nil, e
		}
		out = append(out, o)
	}
	return out, nil
}

// exchangeRecordCookie performs the official SToken type 1 -> web token type 4 exchange.
// Success without the expected token is not authorization.
func (c *Client) exchangeRecordCookie(ctx context.Context, s *Session) (string, error) {
	if !validSession(s) {
		return "", ErrCredentials
	}
	body, _ := jsonBody(Object{"mid": s.mid, "dst_token_type": 4, "src_token": Object{"token_type": 1, "token": s.token}})
	n, e := rand.Int(rand.Reader, big.NewInt(99999))
	if e != nil {
		return "", errors.New("secure randomness unavailable")
	}
	nonce := strconv.FormatInt(n.Int64()+100001, 10)
	t := strconv.FormatInt(time.Now().Unix(), 10)
	hash := md5.Sum([]byte("salt=" + exchangeSalt + "&t=" + t + "&r=" + nonce + "&b=" + string(body) + "&q="))
	h := qrHeaders(s.device, true)
	h.Set("DS", t+","+nonce+","+hex.EncodeToString(hash[:]))
	h.Set("x-rpc-client_type", "2")
	h.Set("x-rpc-game_biz", "bbs_cn")
	h.Set("x-rpc-app_version", appVersion)
	h.Set("x-rpc-sdk_version", "2.44.0")
	h.Set("x-rpc-account_version", "2.44.0")
	h.Set("User-Agent", "okhttp/4.9.3")
	// The verified exchange is on mihoyo.com, unlike the older QR passport host.
	endpoint := c.passport
	if endpoint == "https://passport-api.miyoushe.com" {
		endpoint = "https://passport-api.mihoyo.com"
	}
	d, _, e := c.call(ctx, "Star Rail session exchange", "POST", endpoint+"/account/ma-cn-session/app/exchange", nil, body, h)
	if e != nil {
		return "", e
	}
	token := object(d["token"])
	if number(token["token_type"]) != 4 || !safeCookie(text(token["token"])) {
		return "", ErrCredentials
	}
	if u := object(d["user_info"]); u != nil {
		if aid := text(u["aid"]); aid != "" && aid != s.aid {
			return "", ErrAccountMismatch
		}
		if mid := text(u["mid"]); mid != "" && mid != s.mid {
			return "", ErrAccountMismatch
		}
	}
	cookie := "account_id=" + s.aid + "; account_id_v2=" + s.aid + "; cookie_token_v2=" + text(token["token"]) + "; ltmid_v2=" + s.mid + "; account_mid_v2=" + s.mid
	return cookie, nil
}

func (c *Client) starCookie(ctx context.Context, s *Session, r Role) (string, error) {
	cookie, e := c.recordCookie(ctx, s)
	if e != nil {
		return "", e
	}
	var body []byte
	var h http.Header
	var d Object
	body, _ = jsonBody(Object{"game_biz": "hkrpg_cn", "lang": "zh-cn", "region": r.Region, "uid": r.GameUID})
	h = starHeaders(cookie)
	// Badge lives on api-takumi.mihoyo.com rather than miyoushe.com.
	badge := c.binding
	if badge == "https://api-takumi.miyoushe.com" {
		badge = "https://api-takumi.mihoyo.com"
	}
	d, headers, e := c.call(ctx, "Star Rail badge login", "POST", badge+"/common/badge/v1/login/account", nil, body, h)
	if e != nil {
		if recordAuthorizationRejected(e) {
			e = errors.Join(e, c.rejectRecordCookie(cookie))
		}
		return "", e
	}
	if e = validateIdentity(d, r); e != nil {
		return "", e
	}
	event := ""
	for _, v := range (&http.Response{Header: headers}).Cookies() {
		if v.Name == "e_hkrpg_token" && safeCookie(v.Value) {
			if event != "" && event != v.Value {
				return "", ErrCredentials
			}
			event = v.Value
		}
	}
	if event == "" {
		return "", errors.New("Star Rail badge login did not grant an event token")
	}
	return cookie + "; e_hkrpg_token=" + event, nil
}
func starHeaders(cookie string) http.Header {
	return http.Header{"Cookie": {cookie}, "Origin": {"https://act.mihoyo.com"}, "Referer": {starReferer}, "User-Agent": {"Mozilla/5.0 miHoYoBBS/" + appVersion}}
}
func (c *Client) starCall(ctx context.Context, cookie string, r Role, path string, extra url.Values) (Object, error) {
	q := url.Values{"game_biz": {"hkrpg_cn"}, "uid": {r.GameUID}, "region": {r.Region}, "badge_uid": {r.GameUID}, "badge_region": {r.Region}}
	for k, v := range extra {
		q[k] = v
	}
	d, _, e := c.call(ctx, "Star Rail statistics", "GET", c.star+path, q, nil, starHeaders(cookie))
	if e == nil {
		e = validateIdentity(d, r)
	}
	return d, e
}

// FetchStarRail fetches all six official statistics/five-star pools, following
// version_id + next_max_id until has_more=false. No authkey/GameToken is used.
// This is NOT full individual-pull history; progress nodes are stored separately.
func (c *Client) FetchStarRail(ctx context.Context, s *Session, r Role) (*Snapshot, error) {
	if r.GameBiz != "hkrpg_cn" || !validRole(r) {
		return nil, ErrRoleMismatch
	}
	roles, e := c.AppRoles(ctx, s)
	if e != nil {
		return nil, e
	}
	if e = requireRole(roles, r); e != nil {
		return nil, e
	}
	cookie, e := c.starCookie(ctx, s, r)
	if e != nil {
		return nil, e
	}
	index, e := c.starCall(ctx, cookie, r, "/index", nil)
	if e != nil {
		return nil, e
	}
	brief, e := c.starCall(ctx, cookie, r, "/brief", nil)
	if e != nil {
		return nil, e
	}
	pools := []StarPool{}
	for _, kind := range StarRailPools() {
		stat, e := c.starCall(ctx, cookie, r, "/pool_stat", url.Values{"gacha_type": {kind}})
		if e != nil {
			return nil, e
		}
		if _, e = objectList(stat, "cards", r); e != nil {
			return nil, e
		}
		pool := StarPool{Type: kind, Stat: stat, FiveStar: []Object{}, Progress: []Object{}}
		version, maxID := "0", "0"
		seen := map[string]bool{}
		finished := false
		for page := 0; page < 10000; page++ {
			cursor := version + "|" + maxID
			if seen[cursor] {
				return nil, errors.New("Star Rail pagination repeated a cursor")
			}
			seen[cursor] = true
			if page > 0 {
				if e = waitPage(ctx, c.pageDelay); e != nil {
					return nil, e
				}
			}
			d, e := c.starCall(ctx, cookie, r, "/five_star_list", url.Values{"gacha_type": {kind}, "version_id": {version}, "max_id": {maxID}})
			if e != nil {
				return nil, e
			}
			rows, e := objectList(d, "list", r)
			if e != nil {
				return nil, e
			}
			for _, row := range rows {
				if item := object(row["item"]); len(item) > 0 {
					if !nonempty(row["uuid"]) && !nonempty(row["id"]) {
						return nil, ErrInvalidResponse
					}
					pool.FiveStar = append(pool.FiveStar, row)
				} else {
					pool.Progress = append(pool.Progress, row)
				}
			}
			more, ok := d["has_more"].(bool)
			if !ok {
				return nil, ErrInvalidResponse
			}
			if !more {
				finished = true
				break
			}
			version = text(d["version_id"])
			maxID = text(d["next_max_id"])
			if version == "" || maxID == "" || maxID == "0" {
				return nil, errors.New("Star Rail pagination is missing a continuation cursor")
			}
		}
		if !finished {
			return nil, errors.New("Star Rail pagination exceeded its safety limit; snapshot was not saved")
		}
		pool.Complete = true
		pool.FiveStar = mergeStarRows(nil, pool.FiveStar)
		pools = append(pools, pool)
	}
	return cleanSnapshot(&Snapshot{Version: 1, AccountID: s.aid, Game: "star-rail", Kind: StarRailStatistics, Role: r, Updated: time.Now().Unix(), Index: index, Brief: brief, StarPools: pools})
}

func (c *Client) SyncZZZ(ctx context.Context, cred *Credential, r Role, store *SnapshotStore) (*Snapshot, error) {
	next, e := c.FetchZZZ(ctx, cred, r)
	if e != nil {
		return nil, e
	}
	return store.MergeSave(next)
}
func (c *Client) SyncStarRail(ctx context.Context, s *Session, r Role, store *SnapshotStore) (*Snapshot, error) {
	next, e := c.FetchStarRail(ctx, s, r)
	if e != nil {
		return nil, e
	}
	return store.MergeSave(next)
}
