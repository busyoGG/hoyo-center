package account

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type IncomeAmount struct {
	Key, Name  string
	Amount     int64
	Categories []IncomeCategory
}
type IncomeCategory struct {
	Name   string
	Amount int64
}
type IncomeSnapshot struct {
	Version         int
	AccountID       string
	Role            Role
	Month           string
	Available       []string
	Queried         int64
	OfficialUpdated *int64
	Amounts         []IncomeAmount
}

func IncomeTitle(code string) string {
	return map[string]string{"hk4e": "旅行札记", "hkrpg": "开拓月历"}[code]
}
func incomeMonth(raw string, reference time.Time) (string, error) {
	if len(raw) == 6 {
		t, e := time.Parse("200601", raw)
		if e == nil {
			return t.Format("2006-01"), nil
		}
	}
	if len(raw) == 7 {
		t, e := time.Parse("2006-01", raw)
		if e == nil {
			return t.Format("2006-01"), nil
		}
	}
	n, e := strconv.Atoi(raw)
	if e == nil && n >= 1 && n <= 12 {
		year := reference.Year()
		if n > int(reference.Month()) {
			year--
		}
		return fmt.Sprintf("%04d-%02d", year, n), nil
	}
	return "", ErrInvalidResponse
}
func (c *Client) FetchIncome(ctx context.Context, w *Credential, s *Session, r Role, month string) (*IncomeSnapshot, error) {
	cookie, aid, err := c.chronicleCookie(ctx, w, s, r)
	if err != nil {
		return nil, err
	}
	path := ""
	q := url.Values{"uid": {r.GameUID}, "region": {r.Region}, "month": {strings.ReplaceAll(month, "-", "")}, "lang": {"zh-cn"}}
	switch r.GameBiz {
	case "hk4e_cn":
		path = "https://hk4e-api.mihoyo.com/event/ys_ledger/monthInfo"
		q.Del("uid")
		q.Del("region")
		q.Set("bind_uid", r.GameUID)
		q.Set("bind_region", r.Region)
		m, e := time.Parse("2006-01", month)
		if e != nil {
			return nil, ErrInvalidResponse
		}
		q.Set("month", strconv.Itoa(int(m.Month())))
	case "hkrpg_cn":
		path = "https://api-takumi.mihoyo.com/event/srledger/month_info"
	default:
		return nil, ErrRoleMismatch
	}
	if c.recordHost != "" {
		u, _ := url.Parse(path)
		path = c.recordHost + u.Path
	}
	h, err := recordHeaders(cookie, q, nil)
	if err != nil {
		return nil, err
	}
	h.Set("Referer", "https://act.mihoyo.com/")
	scope := verificationScope{service: path, cookie: cookie, biz: r.GameBiz, region: r.Region, uid: r.GameUID}
	if proof, ok := ctx.Value(verificationContextKey{}).(verificationProof); ok && proof.request != nil && proof.request.scope == scope && time.Now().Before(proof.expires) {
		h.Set("x-rpc-challenge", proof.challenge)
	}
	d, headers, code, err := c.request(ctx, "资源收入", "GET", path, q, nil, h)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		api := &APIError{Operation: "资源收入", Code: code}
		if recordAuthorizationRejected(api) {
			return nil, errors.Join(api, c.rejectRecordCookie(cookie))
		}
		if code == 1034 || code == 10035 {
			return nil, &VerificationRequired{APIError: api, cookie: cookie, path: path, query: q.Encode(), trace: headers.Get("x-trace-id"), game: map[string]string{"hk4e_cn": "2", "hkrpg_cn": "6", "nap_cn": "8"}[r.GameBiz], scope: scope}
		}
		return nil, api
	}
	if err = validateChronicleIdentity(d, r); err != nil {
		return nil, err
	}
	return parseIncome(aid, r, month, d, time.Now())
}
func parseIncome(aid string, r Role, requested string, d Object, now time.Time) (*IncomeSnapshot, error) {
	loc := time.FixedZone("CN", 8*3600)
	now = now.In(loc)
	month, err := incomeMonth(text(d["data_month"]), now)
	if err != nil || month != requested {
		return nil, ErrInvalidResponse
	}
	out := &IncomeSnapshot{Version: 1, AccountID: aid, Role: r, Month: month, Queried: now.Unix()}
	if list, ok := d["optional_month"].([]any); ok {
		for _, v := range list {
			if m, e := incomeMonth(text(v), now); e == nil {
				out.Available = append(out.Available, m)
			}
		}
	}
	data := object(d["month_data"])
	if data == nil {
		return nil, ErrInvalidResponse
	}
	defs := map[string][][3]string{"hk4e_cn": {{"primogems", "原石", "current_primogems"}, {"mora", "摩拉", "current_mora"}}, "hkrpg_cn": {{"hcoin", "星琼", "current_hcoin"}, {"rails_pass", "星轨通票与星轨专票", "current_rails_pass"}}}
	for _, def := range defs[r.GameBiz] {
		if v, ok := data[def[2]]; ok {
			n, e := strconv.ParseInt(text(v), 10, 64)
			if e != nil || n < 0 {
				return nil, ErrInvalidResponse
			}
			item := IncomeAmount{Key: def[0], Name: def[1], Amount: n}
			if def[0] == "primogems" || def[0] == "hcoin" {
				if rows, ok := data["group_by"].([]any); ok {
					for _, v := range rows {
						m := object(v)
						name := text(m["action_name"])
						if name == "" {
							name = text(m["action"])
						}
						n, e := strconv.ParseInt(text(m["num"]), 10, 64)
						if name != "" && e == nil && n >= 0 {
							item.Categories = append(item.Categories, IncomeCategory{name, n})
						}
					}
				}
			}
			out.Amounts = append(out.Amounts, item)
		}
	}
	if len(out.Amounts) == 0 {
		return nil, ErrInvalidResponse
	}
	return out, nil
}
