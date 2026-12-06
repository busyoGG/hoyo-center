package account

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// ResourceBalance contains only normalized balances, never the raw API payload.
// Updated is retrieval time; the service does not supply an inventory timestamp.
type ResourceBalance struct {
	AccountID string           `json:"account_id"`
	Role      Role             `json:"role"`
	Updated   int64            `json:"updated"`
	Amounts   map[string]int64 `json:"amounts"`
}
type ResourceDefinition struct{ Key, Name, TicketType string }

func ZZZResources() []ResourceDefinition {
	return []ResourceDefinition{
		{"polychrome", "菲林", "GACHA_TICKET_TYPE_POLYCHROME"},
		{"encrypted_master_tape", "加密母带", "GACHA_TICKET_TYPE_ENCRYPTED_MASTER_TAPE"},
		{"master_tape", "原装母带", "GACHA_TICKET_TYPE_MASTER_TAPE"},
		{"boopon", "邦布券", "GACHA_TICKET_TYPE_BOOPON"},
		{"monochrome", "复色菲林", "GACHA_TICKET_TYPE_RECHARGE_MONOCHROME"},
	}
}
func parseZZZResources(d Object) (map[string]int64, error) {
	rows, ok := d["tickets"].([]any)
	if !ok {
		return nil, ErrInvalidResponse
	}
	types := map[string]string{}
	for _, v := range ZZZResources() {
		types[v.TicketType] = v.Key
	}
	out := map[string]int64{}
	for _, row := range rows {
		m := object(row)
		key := types[text(m["ticket_type"])]
		if key == "" {
			continue
		}
		if _, dup := out[key]; dup {
			return nil, ErrInvalidResponse
		}
		n, e := strconv.ParseInt(text(m["ticket_cnt"]), 10, 64)
		if e != nil || n < 0 {
			return nil, ErrInvalidResponse
		}
		out[key] = n
	}
	if len(out) == 0 {
		return nil, ErrInvalidResponse
	}
	return out, nil
}
func (c *Client) FetchZZZResources(ctx context.Context, cred *Credential, r Role) (*ResourceBalance, error) {
	if cred == nil || !digits.MatchString(cred.aid) {
		return nil, ErrCredentials
	}
	if r.GameBiz != "nap_cn" || !validRole(r) {
		return nil, ErrRoleMismatch
	}
	roles, e := c.WebRoles(ctx, cred)
	if e != nil {
		return nil, e
	}
	if e = requireRole(roles, r); e != nil {
		return nil, e
	}
	d, _, e := c.call(ctx, "ZZZ resource balance", "GET", c.zzzRecord+"/cur_gacha_detail", url.Values{"uid": {r.GameUID}, "region": {r.Region}}, nil, http.Header{"Cookie": {cred.cookie}, "Referer": {"https://act.mihoyo.com/"}, "x-rpc-app_version": {appVersion}})
	if e != nil {
		return nil, e
	}
	if e = validateIdentity(d, r); e != nil {
		return nil, e
	}
	amounts, e := parseZZZResources(d)
	if e != nil {
		return nil, e
	}
	return &ResourceBalance{AccountID: cred.aid, Role: r, Updated: time.Now().Unix(), Amounts: amounts}, nil
}

// ResourceStore shares the account storage root but not the gacha snapshot files.
type ResourceStore struct{ Root string }

func resourceDefinitions(biz string) []ResourceDefinition {
	switch biz {
	case "nap_cn":
		return ZZZResources()
	case "hkrpg_cn":
		return StarRailResources()
	}
	return nil
}
func (s ResourceStore) path(aid string, r Role) (string, error) {
	if !digits.MatchString(aid) || !validRole(r) || len(resourceDefinitions(r.GameBiz)) == 0 {
		return "", ErrRoleMismatch
	}
	game := "zzz"
	if r.GameBiz == "hkrpg_cn" {
		game = "starrail"
	}
	return filepath.Join(s.Root, "accounts", aid, "resources", game, r.Region+"-"+r.GameUID+".json"), nil
}
func validBalance(b *ResourceBalance, aid string, r Role) bool {
	if b == nil || b.AccountID != aid || !sameRole(b.Role, r) || b.Updated <= 0 || b.Updated > time.Now().Add(time.Minute).Unix() || len(b.Amounts) == 0 {
		return false
	}
	allowed := map[string]bool{}
	for _, d := range resourceDefinitions(r.GameBiz) {
		allowed[d.Key] = true
	}
	for k, v := range b.Amounts {
		if !allowed[k] || v < 0 {
			return false
		}
	}
	return true
}
func (s ResourceStore) Load(aid string, r Role) (*ResourceBalance, error) {
	p, e := s.path(aid, r)
	if e != nil {
		return nil, e
	}
	data, e := os.ReadFile(p)
	if os.IsNotExist(e) {
		return nil, ErrNotFound
	}
	if e != nil {
		return nil, ErrSnapshot
	}
	var b ResourceBalance
	if decode(data, &b) != nil || !validBalance(&b, aid, r) {
		return nil, ErrSnapshot
	}
	return &b, nil
}
func (s ResourceStore) Save(b *ResourceBalance) error {
	if b == nil || !validBalance(b, b.AccountID, b.Role) {
		return ErrSnapshot
	}
	p, e := s.path(b.AccountID, b.Role)
	if e != nil {
		return e
	}
	data, e := json.MarshalIndent(b, "", "  ")
	if e != nil {
		return ErrSnapshot
	}
	if os.MkdirAll(filepath.Dir(p), 0700) != nil {
		return ErrSnapshot
	}
	f, e := os.CreateTemp(filepath.Dir(p), ".resources-*")
	if e != nil {
		return ErrSnapshot
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(data); e != nil {
		f.Close()
		return ErrSnapshot
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return ErrSnapshot
	}
	if f.Close() != nil || os.Rename(f.Name(), p) != nil {
		return ErrSnapshot
	}
	return nil
}

// Resources keeps resource caches under the same injected account root.
func (s *SnapshotStore) Resources() ResourceStore { return ResourceStore{Root: s.root} }
