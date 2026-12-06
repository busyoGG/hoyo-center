package account

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResourceParsing(t *testing.T) {
	d := Object{"tickets": []any{Object{"ticket_type": "GACHA_TICKET_TYPE_POLYCHROME", "ticket_cnt": json.Number("9007199254740993")}, Object{"ticket_type": "GACHA_TICKET_TYPE_MASTER_TAPE", "ticket_cnt": json.Number("0")}, Object{"ticket_type": "future", "ticket_cnt": 99}}}
	m, e := parseZZZResources(d)
	require(t, e == nil && m["polychrome"] == 9007199254740993, "integer precision lost")
	require(t, m["master_tape"] == 0, "zero missing")
	_, ok := m["boopon"]
	require(t, !ok, "missing field became zero")
	for _, v := range []any{nil, -1, 1.5, "bad", "9223372036854775808"} {
		_, e = parseZZZResources(Object{"tickets": []any{Object{"ticket_type": "GACHA_TICKET_TYPE_POLYCHROME", "ticket_cnt": v}}})
		require(t, e != nil, "invalid balance accepted")
	}
	_, e = parseZZZResources(Object{"tickets": []any{Object{"ticket_type": "future", "ticket_cnt": 1}}})
	require(t, e != nil, "unknown tickets accepted as balance")
}
func TestResourceCacheIsolation(t *testing.T) {
	s := ResourceStore{Root: t.TempDir()}
	r := testRole("nap_cn")
	b := &ResourceBalance{AccountID: "123", Role: r, Updated: time.Now().Unix(), Amounts: map[string]int64{"polychrome": 123}}
	require(t, s.Save(b) == nil, "save failed")
	got, e := s.Load("123", r)
	require(t, e == nil && got.Amounts["polychrome"] == 123, "load failed")
	_, e = s.Load("999", r)
	require(t, e == ErrNotFound, "account leak")
	other := r
	other.GameUID = "200"
	_, e = s.Load("123", other)
	require(t, e == ErrNotFound, "role leak")
	other = r
	other.Region = "other_cn"
	_, e = s.Load("123", other)
	require(t, e == ErrNotFound, "region leak")
	path, _ := s.path("123", r)
	st, _ := os.Stat(path)
	require(t, st.Mode().Perm() == 0600, "cache permissions")
	b.AccountID = "999"
	raw, _ := json.Marshal(b)
	os.WriteFile(path, raw, 0600)
	_, e = s.Load("123", r)
	require(t, e != nil, "cache identity mismatch accepted")
	_, e = s.path("../escape", r)
	require(t, e != nil, "unsafe cache path")
	files, _ := filepath.Glob(filepath.Dir(path) + "/.resources-*")
	require(t, len(files) == 0, "temporary cache remained")
}
func TestFetchZZZResources(t *testing.T) {
	r := testRole("nap_cn")
	calls := 0
	c := testClient(t, func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/binding/api/getUserGameRolesByCookieToken":
			respond(w, Object{"list": []Role{r}})
		case "/zzzrecord/cur_gacha_detail":
			calls++
			require(t, req.Method == "GET" && req.URL.Query().Get("uid") == r.GameUID && req.URL.Query().Get("region") == r.Region, "invalid query")
			require(t, strings.Contains(req.Header.Get("Cookie"), "web-secret"), "missing cookie")
			respond(w, Object{"tickets": []any{Object{"ticket_type": "GACHA_TICKET_TYPE_POLYCHROME", "ticket_cnt": 0}}})
		default:
			t.Error("unexpected route", req.URL.Path)
		}
	})
	c.zzzRecord = c.binding + "/zzzrecord"
	web := &Credential{aid: "123", cookie: "cookie_token_v2=web-secret"}
	b, e := c.FetchZZZResources(context.Background(), web, r)
	require(t, e == nil && b.Amounts["polychrome"] == 0 && b.AccountID == "123", "fetch failed")
	other := r
	other.GameUID = "999"
	_, e = c.FetchZZZResources(context.Background(), web, other)
	require(t, e == ErrRoleMismatch && calls == 1, "unowned role fetched")
}

func TestStarResourceParsingAndIsolation(t *testing.T) {
	d := Object{"coin_id": "2", "user_owns_materials": Object{"2": json.Number("9007199254740993")}, "avatar_consume": []any{Object{"item_id": "2", "num": 100}}}
	m, e := parseStarRailResources(d)
	require(t, e == nil && m["credits"] == 9007199254740993, "inventory precision or cost confusion")
	for _, bad := range []Object{{}, {"coin_id": "2", "user_owns_materials": Object{}}, {"coin_id": "1", "user_owns_materials": Object{"2": 100}}, {"coin_id": "2", "user_owns_materials": Object{"2": -1}}} {
		_, e = parseStarRailResources(bad)
		require(t, e != nil, "invalid credit accepted")
	}
	r := testRole("hkrpg_cn")
	store := ResourceStore{Root: t.TempDir()}
	b := &ResourceBalance{AccountID: "123", Role: r, Updated: time.Now().Unix(), Amounts: map[string]int64{"credits": 0}}
	noError(t, store.Save(b))
	got, e := store.Load("123", r)
	require(t, e == nil && got.Amounts["credits"] == 0, "star cache failed")
	other := r
	other.GameUID = "999"
	_, e = store.Load("123", other)
	require(t, e == ErrNotFound, "role leak")
	_, e = store.Load("999", r)
	require(t, e == ErrNotFound, "account leak")
	other = r
	other.GameBiz = "nap_cn"
	_, e = store.Load("123", other)
	require(t, e == ErrNotFound, "cross-game cache leak")
}
func TestFetchStarRailResources(t *testing.T) {
	r := testRole("hkrpg_cn")
	calls := 0
	c := testClient(t, func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/binding/api/getUserGameRolesByStoken":
			respond(w, roleData("hkrpg_cn"))
		case "/account/ma-cn-session/app/exchange":
			respond(w, Object{"token": Object{"token_type": 4, "token": "fake-transient"}})
		case "/common/badge/v1/login/account":
			http.SetCookie(w, &http.Cookie{Name: "e_hkrpg_token", Value: "fake-event"})
			respond(w, Object{})
		case "/cultivation/calc/compute":
			calls++
			require(t, req.Method == "POST" && req.URL.Query().Get("badge_uid") == r.GameUID, "wrong method/identity")
			require(t, !strings.Contains(req.Header.Get("Cookie"), "app-secret"), "app token leaked to cultivate")
			respond(w, Object{"coin_id": "2", "user_owns_materials": Object{"2": 123}})
		default:
			t.Error("unexpected route", req.URL.Path)
		}
	})
	c.starCultivation = c.binding + "/cultivation"
	b, e := c.FetchStarRailResources(context.Background(), testSession(), r)
	require(t, e == nil && b != nil && b.Amounts["credits"] == 123, "fetch star credit failed")
	r.GameUID = "999"
	_, e = c.FetchStarRailResources(context.Background(), testSession(), r)
	require(t, e == ErrRoleMismatch && calls == 1, "unowned role fetched")
}
