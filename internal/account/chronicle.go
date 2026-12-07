package account

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Chronicle is a display-only, typed snapshot. Raw authenticated responses are
// never persisted. Availability and missing data are not inferred as zero scores.
type CalendarItem struct {
	RewardTotal    *int64
	RewardObtained *int64

	ID         string
	Kind       string
	Title      string
	Detail     string
	Start, End int64
	URL        string
	Featured   []string // legacy snapshots retain their text labels
	Artwork    string
	Entities   []CalendarEntity
}

// CalendarEntity preserves official character, equipment and reward artwork.
type CalendarEntity struct {
	Name, Icon, Kind, Rarity string
	Quantity                 string
}
type BattleMember struct {
	ID, Name, Icon string
	Level          int
	Rank           string
}
type BattleTeam struct {
	Label, Detail string
	Members       []BattleMember
}
type BattleStage struct {
	Title, Result, Time string
	Teams               []BattleTeam
}
type BattleSeason struct {
	ID, Title, Summary, Period string
	Stages                     []BattleStage
}
type Chronicle struct {
	Notes      []NoteEntry
	Overview   []ProfileStat
	Characters []CharacterItem

	Version            int
	CalendarArtVersion int
	AccountID          string
	Role               Role
	Section            string
	Previous           bool
	Updated            int64
	Notice             string
	Items              []CalendarItem
	Seasons            []BattleSeason
}
type BattleMode struct {
	Key, Name   string
	HistoryPair bool
}

func BattleModes(biz string) []BattleMode {
	switch biz {
	case "hk4e_cn":
		return []BattleMode{{"spiralAbyss", "深境螺旋", true}, {"role_combat", "幻想真境剧诗", false}, {"hard_challenge", "幽境危战", false}}
	case "hkrpg_cn":
		return []BattleMode{{"challenge", "忘却之庭 · 混沌回忆", true}, {"challenge_story", "虚构叙事", true}, {"challenge_boss", "末日幻影", true}, {"challenge_peak", "异相仲裁", false}}
	case "bh3_cn":
		return []BattleMode{{"newAbyssReport", "超弦空间", false}, {"latestOldAbyssReport", "量子奇点／迪拉克之海", false}, {"battleFieldReport", "记忆战场", false}, {"godWar", "往世乐土", false}}
	case "nap_cn":
		return []BattleMode{{"hadal_info_v2", "式舆防卫战", true}, {"hadal_mem_detail_v2", "危局强袭战", true}}
	}
	return nil
}
func knownChronicle(biz, section string) bool {
	if !SupportedGameBiz(biz) {
		return false
	}
	if biz == "hyg_cn" {
		return profileSection(section)
	}
	if section == "calendar" {
		return Game(biz).Calendar
	}
	if section == "notes" {
		return Game(biz).Notes
	}
	if profileSection(section) {
		return true
	}
	for _, m := range BattleModes(biz) {
		if m.Key == section {
			return true
		}
	}
	return false
}
func (c *Client) chronicleCookie(ctx context.Context, web *Credential, s *Session, r Role) (string, string, error) {
	if !validRole(r) || !SupportedGameBiz(r.GameBiz) {
		return "", "", ErrRoleMismatch
	}
	if r.GameBiz == "nap_cn" && web != nil {
		roles, e := c.WebRoles(ctx, web)
		if e != nil {
			return "", "", e
		}
		if e = requireRole(roles, r); e != nil {
			return "", "", e
		}
		return web.cookie, web.aid, nil
	}
	if s == nil {
		return "", "", ErrCredentials
	}
	if web != nil && web.aid != s.aid {
		return "", "", ErrAccountMismatch
	}
	roles, e := c.AppRoles(ctx, s)
	if e != nil {
		return "", "", e
	}
	if e = requireRole(roles, r); e != nil {
		return "", "", e
	}
	cookie, e := c.recordCookie(ctx, s)
	return cookie, s.aid, e
}
func recordHeaders(cookie string, q url.Values, body []byte) (http.Header, error) {
	n, e := rand.Int(rand.Reader, big.NewInt(100000))
	if e != nil {
		return nil, e
	}
	t := strconv.FormatInt(time.Now().Unix(), 10)
	r := strconv.FormatInt(n.Int64()+100001, 10)
	digest := md5.Sum([]byte("salt=xV8v4Qu54lUKrEYFZkJhB8cuOh9Asafs&t=" + t + "&r=" + r + "&b=" + string(body) + "&q=" + q.Encode()))
	return http.Header{"Cookie": {cookie}, "Referer": {"https://webstatic.mihoyo.com/"}, "Origin": {"https://webstatic.mihoyo.com"}, "x-rpc-app_version": {"2.11.1"}, "x-rpc-client_type": {"5"}, "x-rpc-language": {"zh-cn"}, "x-rpc-lang": {"zh-cn"}, "DS": {t + "," + r + "," + hex.EncodeToString(digest[:])}}, nil
}
func (c *Client) recordQuery(ctx context.Context, cookie string, r Role, endpoint, method string, p Object, uid bool) (Object, error) {
	host := c.recordHost
	if host == "" {
		host = "https://api-takumi-record.mihoyo.com"
	}
	if c.recordHost == "" {
		if r.GameBiz == "bh3_cn" {
			host = "https://act-api-takumi.mihoyo.com"
		}
		if r.GameBiz == "hyg_cn" {
			host = "https://api-takumi.mihoyo.com"
		}
	}
	base := map[string]string{"hk4e_cn": "/game_record/app/genshin/api/", "hkrpg_cn": "/game_record/app/hkrpg/api/", "nap_cn": "/event/game_record_zzz/api/zzz/", "bh3_cn": "/game_record/appv2/honkai3rd/api/", "hyg_cn": "/event/game_record_hyg/api/hyg/"}[r.GameBiz]
	if base == "" {
		return nil, ErrRoleMismatch
	}
	if r.GameBiz == "hyg_cn" {
		uid = true
	}
	q := url.Values{}
	body := []byte(nil)
	if p == nil {
		p = Object{}
	}
	if uid {
		p["uid"] = r.GameUID
		p["region"] = r.Region
	} else {
		p["role_id"] = r.GameUID
		p["server"] = r.Region
	}
	if method == "POST" {
		body, _ = jsonBody(p)
	} else {
		for k, v := range p {
			q.Set(k, text(v))
		}
	}
	h, e := recordHeaders(cookie, q, body)
	if e != nil {
		return nil, e
	}
	path := host + base + endpoint
	scope := verificationScope{service: host + base, cookie: cookie, biz: r.GameBiz, region: r.Region, uid: r.GameUID}
	if proof, ok := ctx.Value(verificationContextKey{}).(verificationProof); ok && proof.request != nil && time.Now().Before(proof.expires) && proof.request.scope == scope {
		if proof.shared || (proof.request.path == path && proof.request.query == q.Encode() && proof.request.body == string(body)) {
			h.Set("x-rpc-challenge", proof.challenge)
		}
	}
	d, headers, code, e := c.request(ctx, "米游社 "+endpoint, method, path, q, body, h)
	if e != nil {
		return nil, e
	}
	if code != 0 {
		api := &APIError{Operation: "米游社 " + endpoint, Code: code}
		if recordAuthorizationRejected(api) {
			if err := c.rejectRecordCookie(cookie); err != nil {
				return nil, errors.Join(api, err)
			}
		}
		if code == 1034 || code == 10035 {
			return nil, &VerificationRequired{APIError: api, cookie: cookie, path: path, query: q.Encode(), body: string(body), trace: headers.Get("x-trace-id"), game: map[string]string{"hk4e_cn": "2", "hkrpg_cn": "6", "nap_cn": "8", "bh3_cn": "1", "hyg_cn": "10"}[r.GameBiz], scope: scope}
		}
		return nil, api
	}
	if d == nil {
		return nil, ErrInvalidResponse
	}
	if e = validateChronicleIdentity(d, r); e != nil {
		return nil, e
	}
	return d, nil
}
func (c *Client) FetchChronicle(ctx context.Context, web *Credential, s *Session, r Role, section string, previous bool) (*Chronicle, error) {
	if !knownChronicle(r.GameBiz, section) {
		return nil, ErrRoleMismatch
	}
	cookie, aid, e := c.chronicleCookie(ctx, web, s, r)
	if e != nil {
		return nil, e
	}
	out := &Chronicle{Version: 1, AccountID: aid, Role: r, Section: section, Previous: previous, Updated: time.Now().Unix()}
	if r.GameBiz == "bh3_cn" {
		return c.fetchHonkaiChronicle(ctx, cookie, r, out)
	}
	if profileSection(section) {
		if previous {
			return nil, ErrInvalidResponse
		}
		if e = c.fetchProfile(ctx, cookie, r, out); e != nil {
			return nil, e
		}
		return out, nil
	}
	if section == "notes" {
		endpoint := "note"
		if r.GameBiz == "hk4e_cn" {
			endpoint = "dailyNote"
		}
		d, err := c.recordQuery(ctx, cookie, r, endpoint, "GET", nil, false)
		if err != nil {
			return nil, err
		}
		out.Notes, err = parseNotes(r.GameBiz, d)
		if err != nil {
			return nil, err
		}
		return out, nil
	}
	if section == "calendar" {
		endpoint := map[string]string{"hk4e_cn": "act_calendar", "hkrpg_cn": "get_act_calender", "nap_cn": "activity_calendar"}[r.GameBiz]
		method := "GET"
		if r.GameBiz == "hk4e_cn" {
			method = "POST"
		}
		d, e := c.recordQuery(ctx, cookie, r, endpoint, method, nil, r.GameBiz == "nap_cn")
		if e != nil {
			return nil, e
		}
		if r.GameBiz == "nap_cn" {
			b, e := c.recordQuery(ctx, cookie, r, "gacha_calendar", "GET", nil, true)
			if e != nil {
				return nil, e
			}
			for k, v := range b {
				d[k] = v
			}
		}
		out.Items, e = parseCalendar(r.GameBiz, d)
		out.CalendarArtVersion = 2
		if e != nil {
			return nil, e
		}
	} else {
		p := Object{}
		pair := false
		for _, m := range BattleModes(r.GameBiz) {
			if m.Key == section {
				pair = m.HistoryPair
			}
		}
		if pair {
			n := 1
			if previous {
				n = 2
			}
			p["schedule_type"] = n
		}
		if r.GameBiz == "hkrpg_cn" {
			if section == "challenge_peak" {
				p["schedule_type"] = 3
			} else {
				p["need_all"] = "true"
			}
		}
		if section == "role_combat" || section == "hard_challenge" {
			p["need_detail"] = "true"
		}
		d, e := c.recordQuery(ctx, cookie, r, section, "GET", p, section == "hadal_mem_detail_v2")
		if e != nil {
			return nil, e
		}
		out.Seasons, e = parseBattle(section, d)
		if e != nil {
			return nil, e
		}
	}
	if section != "calendar" {
		endpoint := "character/list"
		method := "POST"
		p := Object(nil)
		if r.GameBiz == "hkrpg_cn" {
			endpoint = "avatar/info"
			method = "GET"
			p = Object{"need_wiki": "true"}
		}
		if r.GameBiz == "nap_cn" {
			endpoint = "avatar/basic"
			method = "GET"
		}
		// Skip the extra call when no teams were returned.
		hasMembers := false
		for _, s := range out.Seasons {
			for _, st := range s.Stages {
				for _, t := range st.Teams {
					if len(t.Members) > 0 {
						hasMembers = true
					}
				}
			}
		}
		if hasMembers {
			if d, e := c.recordQuery(ctx, cookie, r, endpoint, method, p, false); e == nil {
				lookup := map[string]BattleMember{}
				for _, key := range []string{"list", "avatar_list"} {
					for _, m := range members(d[key]) {
						lookup[m.ID] = m
					}
				}
				for i := range out.Seasons {
					for j := range out.Seasons[i].Stages {
						for k := range out.Seasons[i].Stages[j].Teams {
							team := &out.Seasons[i].Stages[j].Teams[k]
							for n := range team.Members {
								m := &team.Members[n]
								if entry, ok := lookup[m.ID]; ok {
									if strings.HasPrefix(m.Name, "角色 #") {
										m.Name = entry.Name
									}
									if m.Icon == "" {
										m.Icon = entry.Icon
									}
								}
							}
						}
					}
				}
			}
		}
	}

	if section != "calendar" {
		for _, season := range out.Seasons {
			for _, stage := range season.Stages {
				for _, team := range stage.Teams {
					for _, member := range team.Members {
						if strings.HasPrefix(member.Name, "角色 #") {
							out.Notice = "部分出战角色名称未能从官方名册补全，已保留原始角色 ID；等级与配队来自战绩记录。"
						}
					}
				}
			}
		}
	}
	return out, nil
}
func first(o Object, keys ...string) string {
	for _, k := range keys {
		if s := text(o[k]); s != "" {
			return s
		}
	}
	return ""
}
func rows(o Object, key string) []Object {
	out := []Object{}
	for _, v := range array(o[key]) {
		if m := object(v); m != nil {
			out = append(out, m)
		}
	}
	return out
}
func unixField(v any) int64 {
	n, _ := strconv.ParseInt(text(v), 10, 64)
	if n > 1e12 {
		n /= 1000
	}
	return n
}
func safeOfficialLink(raw string) string {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	for _, domain := range []string{"mihoyo.com", "miyoushe.com", "hoyolab.com", "hoyoverse.com"} {
		if h == domain || strings.HasSuffix(h, "."+domain) {
			return raw
		}
	}
	return ""
}
func parseCalendar(biz string, d Object) ([]CalendarItem, error) {
	keys := map[string][]string{"hk4e_cn": {"avatar_card_pool_list", "weapon_card_pool_list", "mixed_card_pool_list", "act_list", "fixed_act_list"}, "hkrpg_cn": {"avatar_card_pool_list", "equip_card_pool_list", "act_list", "challenge_list"}, "nap_cn": {"activity_list", "avatar_gacha_schedule_list", "weapon_gacha_schedule_list"}}[biz]
	out := []CalendarItem{}
	recognized := false
	for _, key := range keys {
		if _, ok := d[key].([]any); ok {
			recognized = true
		} else {
			continue
		}
		for _, m := range rows(d, key) {
			kind := "event"
			if strings.Contains(key, "pool") || strings.Contains(key, "gacha") {
				kind = "banner"
			}
			if key == "fixed_act_list" || key == "challenge_list" {
				kind = "challenge"
			}
			item := CalendarItem{ID: first(m, "pool_id", "activity_id", "id", "group_id", "insurance_id"), Kind: kind, Title: first(m, "pool_name", "name", "name_mi18n"), Detail: first(m, "desc", "panel_desc", "show_text"), URL: safeOfficialLink(first(m, "jump_url", "strategy", "url"))}
			item.Artwork = safeOfficialLink(first(m, "icon", "icon_url", "image", "banner"))
			item.Start = unixField(m["start_timestamp"])
			item.End = unixField(m["end_timestamp"])
			if item.Start == 0 {
				item.Start = unixField(m["start_ts"])
			}
			if item.End == 0 {
				item.End = unixField(m["end_ts"])
			}
			if ti := object(m["time_info"]); ti != nil {
				item.Start = unixField(ti["start_ts"])
				item.End = unixField(ti["end_ts"])
			}
			if n, ok := exactAmount(m["monochrome_cnt"]); ok && biz == "nap_cn" {
				item.RewardTotal = &n
			}
			if n, ok := exactAmount(m["monochrome_got_cnt"]); ok && biz == "nap_cn" {
				item.RewardObtained = &n
			}
			for _, f := range []string{"avatars", "weapon", "avatar_list", "equip_list", "weapon_list", "reward_list", "special_reward"} {
				entries := rows(m, f)
				if f == "special_reward" {
					if reward := object(m[f]); reward != nil {
						entries = []Object{reward}
					}
				}
				for _, v := range entries {
					label := first(v, "name", "avatar_name", "item_name", "weapon_name")
					if label == "" {
						label = first(v, "avatar_id", "weapon_id", "item_id", "id")
						if label != "" {
							label = "物品 #" + label
						}
					}
					if label != "" {
						kind := "角色"
						if f == "reward_list" || f == "special_reward" {
							kind = "奖励"
						} else if f == "weapon" || f == "equip_list" || f == "weapon_list" {
							kind = "装备"
						}
						if f == "special_reward" {
							duplicate := false
							for _, entity := range item.Entities {
								if entity.Name == label {
									duplicate = true
									break
								}
							}
							if duplicate {
								continue
							}
						}
						item.Entities = append(item.Entities, CalendarEntity{Name: label, Icon: safeOfficialLink(first(v, "icon", "icon_url", "item_avatar_icon_path", "item_url", "image")), Kind: kind, Rarity: first(v, "rarity", "rank"), Quantity: rewardQuantity(v)})
						if f != "reward_list" && f != "special_reward" {
							item.Featured = append(item.Featured, label)
						}
					}
				}
			}
			if item.Title == "" {
				item.Title = strings.Join(item.Featured, " / ")
			}
			if item.Title == "" {
				if kind == "banner" {
					item.Title = "官方卡池"
				} else {
					item.Title = "官方活动"
				}
			}
			out = append(out, item)
		}
	}
	if !recognized {
		return nil, ErrInvalidResponse
	}
	return out, nil
}
func members(raw any) []BattleMember {
	out := []BattleMember{}
	for _, v := range array(raw) {
		m := object(v)
		if m == nil {
			continue
		}
		id := first(m, "avatar_id", "id")
		name := first(m, "name", "avatar_name")
		if name == "" {
			name = "角色 #" + id
		}
		out = append(out, BattleMember{ID: id, Name: name, Icon: safeOfficialLink(first(m, "icon", "avatar_icon", "role_square_url", "image")), Level: int(number(m["level"])), Rank: first(m, "rank", "actived_constellation_num")})
	}
	return out
}
func metric(o Object, k, label string) string {
	v, ok := o[k]
	if !ok {
		return ""
	}
	return label + text(v)
}
func joinParts(parts ...string) string {
	out := []string{}
	for _, s := range parts {
		if s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, " · ")
}
func result(o Object) string {
	return joinParts(metric(o, "star", "★ "), metric(o, "star_num", "★ "), metric(o, "score", "得分 "), metric(o, "round_num", "轮数 "), metric(o, "second", "用时（秒） "), metric(o, "rating", "评级 "))
}
func calendarDate(v any) string {
	if o := object(v); o != nil {
		if number(o["year"]) > 0 {
			return fmt.Sprintf("%04d-%02d-%02d %02d:%02d", int(number(o["year"])), int(number(o["month"])), int(number(o["day"])), int(number(o["hour"])), int(number(o["minute"])))
		}
		return ""
	}
	if n := unixField(v); n > 0 {
		return time.Unix(n, 0).In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04")
	}
	if str, ok := v.(string); ok {
		return str
	}
	return ""
}
func battlePeriod(o Object) string {
	start := o["start_time"]
	if start == nil {
		start = o["begin_time"]
	}
	if start == nil {
		start = o["hadal_begin_time"]
	}
	end := o["end_time"]
	if end == nil {
		end = o["hadal_end_time"]
	}
	return joinParts(calendarDate(start), calendarDate(end))
}
func parseBattle(section string, d Object) ([]BattleSeason, error) {
	out := []BattleSeason{}
	season := BattleSeason{ID: first(d, "schedule_id", "zone_id", "season_id"), Title: first(d, "name", "name_mi18n"), Period: battlePeriod(d), Summary: joinParts(metric(d, "total_star", "星数 "), metric(d, "star_num", "星数 "), metric(d, "max_floor", "最高进度 "), metric(d, "total_score", "总分 "))}
	switch section {
	case "spiralAbyss":
		if _, ok := d["floors"].([]any); !ok && d["is_unlock"] != false {
			return nil, ErrInvalidResponse
		}
		for _, floor := range rows(d, "floors") {
			for _, level := range rows(floor, "levels") {
				st := BattleStage{Title: "第 " + text(floor["index"]) + " 层 · 第 " + text(level["index"]) + " 间", Result: result(level)}
				for _, b := range rows(level, "battles") {
					label := "上半"
					if number(b["index"]) == 2 {
						label = "下半"
					}
					st.Teams = append(st.Teams, BattleTeam{Label: label, Detail: calendarDate(b["timestamp"]), Members: members(b["avatars"])})
				}
				season.Stages = append(season.Stages, st)
			}
		}
		out = append(out, season)
	case "challenge", "challenge_story", "challenge_boss":
		if _, ok := d["all_floor_detail"].([]any); !ok && d["has_data"] != false {
			return nil, ErrInvalidResponse
		}
		if season.Title == "" {
			for _, g := range rows(d, "groups") {
				if season.ID == "" || first(g, "schedule_id") == season.ID {
					season.ID = first(g, "schedule_id")
					season.Title = first(g, "name_mi18n")
					season.Period = battlePeriod(g)
				}
			}
		}
		for _, f := range rows(d, "all_floor_detail") {
			st := BattleStage{Title: first(f, "name", "maze_id"), Result: result(f)}
			for i, k := range []string{"node_1", "node_2", "node_3"} {
				if n := object(f[k]); n != nil {
					st.Teams = append(st.Teams, BattleTeam{Label: fmt.Sprintf("队伍 %d", i+1), Detail: joinParts(result(n), calendarDate(n["challenge_time"])), Members: members(n["avatars"])})
				}
			}
			season.Stages = append(season.Stages, st)
		}
		out = append(out, season)
	case "role_combat":
		list, ok := d["data"].([]any)
		if !ok {
			return nil, ErrInvalidResponse
		}
		for _, v := range list {
			m := object(v)
			stat := object(m["stat"])
			sch := object(m["schedule"])
			s := BattleSeason{ID: first(sch, "schedule_id"), Title: first(sch, "name"), Period: battlePeriod(sch), Summary: joinParts(metric(stat, "max_round_id", "幕数 "), metric(stat, "medal_num", "勋章 "), metric(stat, "difficulty_id", "难度 "))}
			for _, b := range rows(object(m["detail"]), "rounds_data") {
				s.Stages = append(s.Stages, BattleStage{Title: "第 " + first(b, "round_id") + " 幕", Result: map[bool]string{true: "获得勋章", false: "未获勋章"}[b["is_get_medal"] == true], Time: calendarDate(b["finish_time"]), Teams: []BattleTeam{{Label: "出战配队", Members: members(b["avatars"])}}})
			}
			out = append(out, s)
		}
	case "hard_challenge":
		list, ok := d["data"].([]any)
		if !ok {
			return nil, ErrInvalidResponse
		}
		for _, v := range list {
			m := object(v)
			sch := object(m["schedule"])
			s := BattleSeason{ID: first(sch, "schedule_id"), Title: first(sch, "name"), Period: battlePeriod(sch)}
			for _, k := range []string{"single", "mp"} {
				mode := "单人"
				if k == "mp" {
					mode = "多人"
				}
				for _, b := range rows(object(m[k]), "challenge") {
					s.Stages = append(s.Stages, BattleStage{Title: mode + " · " + first(b, "name"), Result: result(b), Teams: []BattleTeam{{Label: "出战配队", Members: members(b["teams"])}}})
				}
			}
			out = append(out, s)
		}
	case "hadal_info_v2":
		ver := first(d, "hadal_ver")
		m := object(d["hadal_info_"+ver])
		if m == nil {
			return nil, ErrInvalidResponse
		}
		season.ID = first(m, "zone_id", "schedule_id")
		season.Period = battlePeriod(m)
		switch ver {
		case "v1":
			season.Summary = metric(m, "max_layer", "最高层数 ")
			for _, f := range rows(m, "all_floor_detail") {
				st := BattleStage{Title: joinParts(first(f, "zone_name"), "第 "+first(f, "layer_index")+" 层"), Result: result(f), Time: calendarDate(f["floor_challenge_time"])}
				for i, k := range []string{"node_1", "node_2"} {
					if n := object(f[k]); n != nil {
						st.Teams = append(st.Teams, BattleTeam{Label: fmt.Sprintf("队伍 %d", i+1), Detail: metric(n, "battle_time", "用时（秒） "), Members: members(n["avatars"])})
					}
				}
				season.Stages = append(season.Stages, st)
			}
		case "v2":
			brief := object(m["brief"])
			season.Summary = joinParts(metric(brief, "score", "得分 "), metric(brief, "max_score", "最高分 "), metric(brief, "rating", "评级 "))
			for _, key := range []string{"fourth_layer_detail", "fitfh_layer_detail"} {
				floor := object(m[key])
				if floor == nil {
					continue
				}
				for _, f := range rows(floor, "layer_challenge_info_list") {
					season.Stages = append(season.Stages, BattleStage{Title: map[string]string{"fourth_layer_detail": "第四防线", "fitfh_layer_detail": "第五防线"}[key] + " · " + first(f, "layer_id"), Result: joinParts(result(f), result(floor), metric(f, "battle_time", "用时（秒） ")), Time: calendarDate(floor["challenge_time"]), Teams: []BattleTeam{{Label: "出战配队", Members: members(f["avatar_list"])}}})
				}
			}
		default:
			return nil, ErrInvalidResponse
		}
		out = append(out, season)
	case "hadal_mem_detail_v2":
		if _, ok := d["list"].([]any); !ok && d["has_data"] != false {
			return nil, ErrInvalidResponse
		}
		for _, k := range []string{"list", "hard_list"} {
			for _, b := range rows(d, k) {
				title := first(objectFirst(b["boss"]), "name")
				if k == "hard_list" {
					title = "高危 · " + title
				}
				st := BattleStage{Title: title, Result: result(b), Time: calendarDate(b["challenge_time"]), Teams: []BattleTeam{{Label: "出战配队", Members: members(b["avatar_list"])}}}
				season.Stages = append(season.Stages, st)
			}
		}
		out = append(out, season)
	case "challenge_peak":
		list, ok := d["challenge_peak_records"].([]any)
		if !ok {
			return nil, ErrInvalidResponse
		}
		for _, v := range list {
			m := object(v)
			g := object(m["group"])
			s := BattleSeason{ID: first(g, "group_id"), Title: first(g, "name_mi18n"), Period: battlePeriod(g), Summary: joinParts(metric(m, "boss_stars", "王棋星数 "), metric(m, "mob_stars", "骑士星数 "))}
			boss := object(m["boss_record"])
			if boss != nil {
				s.Stages = append(s.Stages, BattleStage{Title: first(object(m["boss_info"]), "name_mi18n"), Time: calendarDate(boss["challenge_time"]), Result: result(boss), Teams: []BattleTeam{{Label: "王棋配队", Members: members(boss["avatars"])}}})
			}
			for _, b := range rows(m, "mob_records") {
				s.Stages = append(s.Stages, BattleStage{Title: "骑士 · " + first(b, "maze_id"), Time: calendarDate(b["challenge_time"]), Result: result(b), Teams: []BattleTeam{{Label: "出战配队", Members: members(b["avatars"])}}})
			}
			out = append(out, s)
		}
	default:
		return nil, ErrInvalidResponse
	}
	return out, nil
}

// ChronicleStore uses isolated normalized snapshots, separate from gacha/paused
// currency work. Failed refreshes never overwrite an existing successful snapshot.
type ChronicleStore struct{ Root string }

func (s ChronicleStore) path(aid string, r Role, section string, previous bool) (string, error) {
	if !digits.MatchString(aid) || !validRole(r) || !knownChronicle(r.GameBiz, section) {
		return "", ErrRoleMismatch
	}
	return filepath.Join(s.Root, "accounts", aid, "chronicle", r.GameBiz, r.Region+"-"+r.GameUID, fmt.Sprintf("%s-%t.json", section, previous)), nil
}
func (s ChronicleStore) Save(v *Chronicle) error {
	if v == nil || v.Version != 1 || v.Updated <= 0 {
		return ErrSnapshot
	}
	p, e := s.path(v.AccountID, v.Role, v.Section, v.Previous)
	if e != nil {
		return e
	}
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(p), ".chronicle-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), p)
}
func (s ChronicleStore) Load(aid string, r Role, section string, previous bool) (*Chronicle, error) {
	p, e := s.path(aid, r, section, previous)
	if e != nil {
		return nil, e
	}
	b, e := os.ReadFile(p)
	if errors.Is(e, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if e != nil {
		return nil, e
	}
	var v Chronicle
	if json.Unmarshal(b, &v) != nil || v.Version != 1 || v.AccountID != aid || !sameRole(v.Role, r) || v.Section != section || v.Previous != previous || v.Updated <= 0 {
		return nil, ErrSnapshot
	}
	return &v, nil
}
func (s *SnapshotStore) Chronicles() ChronicleStore { return ChronicleStore{Root: s.root} }

func objectFirst(v any) Object {
	if a := array(v); len(a) > 0 {
		return object(a[0])
	}
	return object(v)
}
