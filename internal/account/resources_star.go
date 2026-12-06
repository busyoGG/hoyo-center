package account

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

func StarRailResources() []ResourceDefinition {
	return []ResourceDefinition{{"credits", "信用点", ""}}
}
func parseStarRailResources(d Object) (map[string]int64, error) {
	// The frontend explicitly uses user_owns_materials[coin_id] as inventory,
	// never avatar_consume.num (cost) or can_pay_materials (usable contribution).
	if text(d["coin_id"]) != "2" {
		return nil, ErrInvalidResponse
	}
	m := object(d["user_owns_materials"])
	raw, exists := m["2"]
	if !exists {
		return nil, ErrInvalidResponse
	}
	n, e := strconv.ParseInt(text(raw), 10, 64)
	if e != nil || n < 0 {
		return nil, ErrInvalidResponse
	}
	return map[string]int64{"credits": n}, nil
}
func (c *Client) FetchStarRailResources(ctx context.Context, s *Session, r Role) (*ResourceBalance, error) {
	if s == nil {
		return nil, ErrCredentials
	}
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
	q := url.Values{"game_biz": {"hkrpg_cn"}, "game": {"hkrpg"}, "badge_uid": {r.GameUID}, "badge_region": {r.Region}}
	body, e := jsonBody(Object{"avatar": Object{"item_id": 1001, "cur_level": 1, "target_level": 2}, "uid": r.GameUID, "region": r.Region, "game": "hkrpg"})
	if e != nil {
		return nil, e
	}
	h := starHeaders(cookie)
	h.Set("Referer", "https://act.mihoyo.com/sr/event/cultivation-tool/index.html")
	h.Set("x-rpc-lang", "zh-cn")
	d, _, e := c.call(ctx, "Star Rail credit balance", "POST", c.starCultivation+"/calc/compute", q, body, h)
	if e != nil {
		return nil, e
	}
	if e = validateIdentity(d, r); e != nil {
		return nil, e
	}
	amounts, e := parseStarRailResources(d)
	if e != nil {
		return nil, e
	}
	return &ResourceBalance{AccountID: s.aid, Role: r, Updated: time.Now().Unix(), Amounts: amounts}, nil
}
