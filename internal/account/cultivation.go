package account

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type CultivationNode struct {
	ID, Name, Icon string
	Current, Max   int
}
type CultivationSource struct {
	CharacterID, Name, Icon string
	Level                   CultivationNode
	Equipment               *CultivationNode
	Skills                  []CultivationNode
	Element, Promote        int
	Queried                 int64
}
type CultivationTarget struct {
	Level, Equipment int
	Skills           map[string]int
}
type CultivationMaterial struct {
	ID, Name, Icon string
	Required       int64
	Owned          *int64
}
type CultivationPlan struct {
	Source     CultivationSource
	Target     CultivationTarget
	Materials  []CultivationMaterial
	Calculated int64
}
type CultivationBook struct {
	Version   int
	AccountID string
	Role      Role
	Plans     []CultivationPlan
}

func CultivationSupported(biz string) bool { return biz == "hk4e_cn" || biz == "hkrpg_cn" }
func CultivationDefaults(s CultivationSource) CultivationTarget {
	t := CultivationTarget{Level: s.Level.Current, Skills: map[string]int{}}
	if s.Equipment != nil {
		t.Equipment = s.Equipment.Current
	}
	for _, n := range s.Skills {
		t.Skills[n.ID] = n.Current
	}
	return t
}
func validCultivationSource(s CultivationSource) bool {
	if !digits.MatchString(s.CharacterID) || s.Name == "" || s.Level.Current < 1 || s.Level.Max < s.Level.Current || s.Level.Max > 100 {
		return false
	}
	seen := map[string]bool{}
	nodes := s.Skills
	if s.Equipment != nil {
		nodes = append(append([]CultivationNode{}, nodes...), *s.Equipment)
	}
	for _, n := range nodes {
		if !digits.MatchString(n.ID) || seen[n.ID] || n.Current < 0 || n.Max < n.Current || n.Max > 100 || n.Name == "" {
			return false
		}
		seen[n.ID] = true
	}
	return true
}
func validateCultivationTarget(s CultivationSource, t CultivationTarget) error {
	if !validCultivationSource(s) || t.Level < s.Level.Current || t.Level > s.Level.Max {
		return ErrInvalidResponse
	}
	if s.Equipment != nil && (t.Equipment < s.Equipment.Current || t.Equipment > s.Equipment.Max) {
		return ErrInvalidResponse
	}
	if s.Equipment == nil && t.Equipment != 0 {
		return ErrInvalidResponse
	}
	if len(t.Skills) != len(s.Skills) {
		return ErrInvalidResponse
	}
	for _, n := range s.Skills {
		v, ok := t.Skills[n.ID]
		if !ok || v < n.Current || v > n.Max {
			return ErrInvalidResponse
		}
	}
	return nil
}
func cultivationNode(m Object, id, name, icon, current, max string) CultivationNode {
	return CultivationNode{ID: text(m[id]), Name: text(m[name]), Icon: safeOfficialLink(text(m[icon])), Current: number(m[current]), Max: number(m[max])}
}
func parseCultivationSource(biz, id string, d Object) (*CultivationSource, error) {
	a := object(d["avatar"])
	s := &CultivationSource{CharacterID: id, Queried: time.Now().Unix()}
	if biz == "hk4e_cn" {
		if text(a["id"]) != id {
			return nil, ErrRoleMismatch
		}
		s.Level = cultivationNode(a, "id", "name", "icon", "level_current", "max_level")
		s.Element = number(a["element_attr_id"])
		s.Promote = number(a["promote_level"])
		w := object(d["weapon"])
		if w == nil {
			w = object(a["weapon"])
		}
		if text(w["id"]) != "" && number(w["id"]) > 0 {
			n := cultivationNode(w, "id", "name", "icon", "level_current", "max_level")
			s.Equipment = &n
		}
		for _, m := range rows(d, "skill_list") {
			n := cultivationNode(m, "group_id", "name", "icon", "level_current", "max_level")
			if n.Max > 1 {
				s.Skills = append(s.Skills, n)
			}
		}
	} else if biz == "hkrpg_cn" {
		if text(a["item_id"]) != id {
			return nil, ErrRoleMismatch
		}
		s.Level = cultivationNode(a, "item_id", "item_name", "icon_url", "cur_level", "max_level")
		if w := object(d["equipment"]); number(w["item_id"]) > 0 {
			n := cultivationNode(w, "item_id", "item_name", "item_url", "cur_level", "max_level")
			s.Equipment = &n
		}
		for _, key := range []string{"skills", "skills_other", "skills_servant", "skills_special"} {
			for _, m := range rows(d, key) {
				n := cultivationNode(m, "point_id", "item_name", "item_url", "cur_level", "max_level")
				if n.Name == "" {
					n.Name = "行迹 #" + n.ID
				}
				if n.Max > 1 {
					s.Skills = append(s.Skills, n)
				}
			}
		}
	} else {
		return nil, ErrRoleMismatch
	}
	s.Name = s.Level.Name
	s.Icon = s.Level.Icon
	if !validCultivationSource(*s) {
		return nil, ErrInvalidResponse
	}
	return s, nil
}
func (c *Client) cultivationAuth(ctx context.Context, w *Credential, s *Session, r Role) (http.Header, url.Values, string, error) {
	if !CultivationSupported(r.GameBiz) || !validRole(r) {
		return nil, nil, "", ErrRoleMismatch
	}
	if r.GameBiz == "hk4e_cn" {
		cookie, aid, e := c.chronicleCookie(ctx, w, s, r)
		if e != nil {
			return nil, nil, "", e
		}
		h := http.Header{"Cookie": {cookie}, "Referer": {"https://act.mihoyo.com/ys/event/calculator/index.html"}, "x-rpc-cal_type": {"0"}, "x-rpc-stat_platform": {"4"}}
		return h, url.Values{"uid": {r.GameUID}, "region": {r.Region}, "lang": {"zh-cn"}}, aid, nil
	}
	if s == nil {
		return nil, nil, "", ErrCredentials
	}
	if w != nil && w.aid != s.aid {
		return nil, nil, "", ErrAccountMismatch
	}
	roles, e := c.AppRoles(ctx, s)
	if e != nil {
		return nil, nil, "", e
	}
	if e = requireRole(roles, r); e != nil {
		return nil, nil, "", e
	}
	cookie, e := c.starCookie(ctx, s, r)
	if e != nil {
		return nil, nil, "", e
	}
	h := starHeaders(cookie)
	h.Set("Referer", "https://act.mihoyo.com/sr/event/cultivation-tool/index.html")
	return h, url.Values{"game_biz": {r.GameBiz}, "game": {"hkrpg"}, "badge_uid": {r.GameUID}, "badge_region": {r.Region}}, s.aid, nil
}
func (c *Client) cultivationRequest(ctx context.Context, r Role, h http.Header, q url.Values, endpoint, method string, body []byte) (Object, error) {
	base := "https://api-takumi.mihoyo.com/event/e20200928calculate"
	if r.GameBiz == "hkrpg_cn" {
		base = c.starCultivation
	}
	if c.recordHost != "" {
		base = c.recordHost
	}
	d, headers, code, e := c.request(ctx, "养成计算", method, base+endpoint, q, body, h)
	if e != nil {
		return nil, e
	}
	if code != 0 {
		api := &APIError{Operation: "养成计算", Code: code}
		if code == 1034 || code == 10035 {
			return nil, &VerificationRequired{APIError: api, cookie: h.Get("Cookie"), path: base + endpoint, query: q.Encode(), body: string(body), trace: headers.Get("x-trace-id"), game: map[string]string{"hk4e_cn": "2", "hkrpg_cn": "6"}[r.GameBiz]}
		}
		return nil, api
	}
	if e = validateChronicleIdentity(d, r); e != nil {
		return nil, e
	}
	return d, nil
}
func (c *Client) FetchCultivationSource(ctx context.Context, w *Credential, s *Session, r Role, id string) (*CultivationSource, error) {
	if !digits.MatchString(id) {
		return nil, ErrInvalidResponse
	}
	h, q, _, e := c.cultivationAuth(ctx, w, s, r)
	if e != nil {
		return nil, e
	}
	endpoint := "/v1/sync/avatar/detail"
	if r.GameBiz == "hk4e_cn" {
		q.Set("avatar_id", id)
	} else {
		endpoint = "/calc/avatar/detail"
		q.Set("item_id", id)
	}
	d, e := c.cultivationRequest(ctx, r, h, q, endpoint, "GET", nil)
	if e != nil {
		return nil, e
	}
	return parseCultivationSource(r.GameBiz, id, d)
}
func cultivationBody(r Role, s CultivationSource, t CultivationTarget) (Object, error) {
	if e := validateCultivationTarget(s, t); e != nil {
		return nil, e
	}
	id, _ := strconv.ParseInt(s.CharacterID, 10, 64)
	if r.GameBiz == "hk4e_cn" {
		item := Object{"avatar_id": id, "avatar_level_current": s.Level.Current, "avatar_level_target": t.Level, "avatar_promote_level": s.Promote, "element_attr_id": s.Element}
		skills := []Object{}
		for _, n := range s.Skills {
			if t.Skills[n.ID] > n.Current {
				sid, _ := strconv.ParseInt(n.ID, 10, 64)
				skills = append(skills, Object{"id": sid, "level_current": n.Current, "level_target": t.Skills[n.ID]})
			}
		}
		item["skill_list"] = skills
		if s.Equipment != nil && t.Equipment > s.Equipment.Current {
			wid, _ := strconv.ParseInt(s.Equipment.ID, 10, 64)
			item["weapon"] = Object{"id": wid, "level_current": s.Equipment.Current, "level_target": t.Equipment}
		}
		return Object{"uid": r.GameUID, "region": r.Region, "lang": "zh-cn", "items": []Object{item}}, nil
	}
	body := Object{"uid": r.GameUID, "region": r.Region, "game": "hkrpg", "avatar": Object{"item_id": id, "cur_level": s.Level.Current, "target_level": t.Level}}
	skills := []Object{}
	for _, n := range s.Skills {
		if t.Skills[n.ID] > n.Current {
			sid, _ := strconv.ParseInt(n.ID, 10, 64)
			skills = append(skills, Object{"item_id": sid, "cur_level": n.Current, "target_level": t.Skills[n.ID]})
		}
	}
	body["skill_list"] = skills
	if s.Equipment != nil && t.Equipment > s.Equipment.Current {
		wid, _ := strconv.ParseInt(s.Equipment.ID, 10, 64)
		body["equipment"] = Object{"item_id": wid, "cur_level": s.Equipment.Current, "target_level": t.Equipment}
	}
	return body, nil
}
func (c *Client) ComputeCultivation(ctx context.Context, w *Credential, s *Session, r Role, id string, target CultivationTarget) (*CultivationPlan, error) {
	source, e := c.FetchCultivationSource(ctx, w, s, r, id)
	if e != nil {
		return nil, e
	}
	body, e := cultivationBody(r, *source, target)
	if e != nil {
		return nil, e
	}
	h, q, _, e := c.cultivationAuth(ctx, w, s, r)
	if e != nil {
		return nil, e
	}
	endpoint := "/v3/batch_compute"
	if r.GameBiz == "hkrpg_cn" {
		endpoint = "/calc/compute"
	} else {
		q = nil
	}
	b, e := jsonBody(body)
	if e != nil {
		return nil, e
	}
	d, e := c.cultivationRequest(ctx, r, h, q, endpoint, "POST", b)
	if e != nil {
		return nil, e
	}
	materials, e := parseCultivationMaterials(r.GameBiz, d)
	if e != nil {
		return nil, e
	}
	return &CultivationPlan{Source: *source, Target: target, Materials: materials, Calculated: time.Now().Unix()}, nil
}
func parseCultivationMaterials(biz string, d Object) ([]CultivationMaterial, error) {
	out := []CultivationMaterial{}
	index := map[string]int{}
	keys := []string{"overall_consume"}
	if biz == "hkrpg_cn" {
		keys = []string{"avatar_consume", "equipment_consume", "skill_consume"}
	}
	recognized := false
	for _, key := range keys {
		if _, ok := d[key].([]any); !ok {
			continue
		}
		recognized = true
		for _, m := range rows(d, key) {
			id, name, icon := text(m["id"]), text(m["name"]), text(m["icon"])
			if biz == "hkrpg_cn" {
				id, name, icon = text(m["item_id"]), text(m["item_name"]), text(m["item_url"])
			}
			n, e := strconv.ParseInt(text(m["num"]), 10, 64)
			if !digits.MatchString(id) || name == "" || e != nil || n < 0 {
				return nil, ErrInvalidResponse
			}
			if i, ok := index[id]; ok {
				if n > 1<<60-out[i].Required {
					return nil, ErrInvalidResponse
				}
				out[i].Required += n
				continue
			}
			v := CultivationMaterial{ID: id, Name: name, Icon: safeOfficialLink(icon), Required: n}
			if biz == "hkrpg_cn" {
				if raw, ok := object(d["user_owns_materials"])[id]; ok {
					owned, e := strconv.ParseInt(text(raw), 10, 64)
					if e != nil || owned < 0 {
						return nil, ErrInvalidResponse
					}
					v.Owned = &owned
				}
			}
			index[id] = len(out)
			out = append(out, v)
		}
	}
	if !recognized {
		return nil, ErrInvalidResponse
	}
	return out, nil
}
