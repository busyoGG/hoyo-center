package account

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func respond(w http.ResponseWriter, data any) {
	_ = json.NewEncoder(w).Encode(map[string]any{"retcode": 0, "data": data})
}
func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	c := NewClient()
	c.passport = server.URL
	c.binding = server.URL
	c.zzz = server.URL + "/zzz"
	c.star = server.URL + "/star"
	c.genshin = server.URL + "/genshin"
	c.pageDelay = 0
	return c
}
func require(t *testing.T, ok bool, msg string) {
	t.Helper()
	if !ok {
		t.Fatal(msg)
	}
}
func noError(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func testSession() *Session {
	return &Session{aid: "123", mid: "mid123", token: "app-secret", device: "12345678-1111-4111-8111-123456789abc"}
}
func testRole(biz string) Role {
	return Role{GameBiz: biz, GameUID: "100", Region: "prod_gf_cn", Nickname: "test"}
}
func roleData(biz string) Object {
	return Object{"list": []any{Object{"game_biz": biz, "game_uid": "100", "region": "prod_gf_cn"}}}
}

func TestWebQRRolesZZZHistory(t *testing.T) {
	var mu sync.Mutex
	paths := []string{}
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		path := r.URL.Path
		if strings.Contains(path, "QRLogin") {
			require(t, r.Header.Get("Cookie") == "", "QR must not carry credentials")
			require(t, r.Header.Get("x-rpc-device_id") != "", "QR device missing")
		} else {
			require(t, strings.Contains(r.Header.Get("Cookie"), "cookie_token_v2=web-secret"), "web cookie missing")
			require(t, !strings.Contains(r.Header.Get("Cookie"), "app-secret"), "App token leaked")
		}
		switch path {
		case "/account/ma-cn-passport/web/createQRLogin":
			respond(w, Object{"url": "https://user.mihoyo.com/login-platform/mobile.html?tk=qr-secret", "ticket": "ticket-secret"})
		case "/account/ma-cn-passport/web/queryQRLoginStatus":
			w.Header().Add("Set-Cookie", "cookie_token_v2=web-secret; Secure; HttpOnly")
			w.Header().Add("Set-Cookie", "account_id_v2=123; Secure")
			w.Header().Add("Set-Cookie", "tracking=must-drop")
			respond(w, Object{"status": "Confirmed", "user_info": Object{"aid": "123"}})
		case "/binding/api/getUserGameRolesByCookieToken":
			require(t, r.URL.Query().Get("game_biz") == "nap_cn", "wrong role business")
			respond(w, roleData("nap_cn"))
		case "/zzz/api/zzz/index":
			respond(w, Object{"cur_ver": "3", "total_gacha_count": "120", "type_stats": []any{Object{"gacha_type": "GACHA_TYPE_CHARACTER_UP", "has_data_vers": []any{"3", "2", "1", "0", "a", "b"}}}})
		case "/zzz/api/zzz/cur_pool_stat":
			respond(w, Object{"list": []any{Object{"gacha_type": 2, "version": "3", "cur_records": []any{Object{"item_id": 1, "count": 50}}}}})
		case "/zzz/api/zzz/hist_pool_stat":
			versions := strings.Split(r.URL.Query().Get("vers"), ",")
			require(t, len(versions) <= 4, "history chunk too large")
			rows := []any{}
			for _, v := range versions {
				rows = append(rows, Object{"gacha_type": 2, "version": v, "cur_records": []any{Object{"item_id": 2, "count": 30}}})
			}
			respond(w, Object{"list": rows})
		default:
			t.Errorf("unexpected path %s", path)
			http.NotFound(w, r)
		}
	})
	ctx := context.Background()
	q, e := c.CreateWebQR(ctx, "")
	noError(t, e)
	poll, e := c.PollWebQR(ctx, q)
	noError(t, e)
	require(t, poll.Status == Confirmed, "not confirmed")
	require(t, !strings.Contains(poll.Credential.cookie, "tracking"), "tracking persisted")
	roles, e := c.WebRoles(ctx, poll.Credential)
	noError(t, e)
	require(t, len(roles) == 1, "role count")
	store := NewSnapshotStore(t.TempDir())
	snap, e := c.SyncZZZ(ctx, poll.Credential, roles[0], store)
	noError(t, e)
	require(t, len(snap.Pools) == 6, "missing historic versions")
	_, e = c.SyncZZZ(ctx, poll.Credential, roles[0], store)
	noError(t, e)
	loaded, e := store.Load("123", "zzz", roles[0])
	noError(t, e)
	require(t, len(loaded.Pools) == 6, "history duplicated")
	b, e := loaded.Export()
	noError(t, e)
	require(t, !strings.Contains(string(b), "secret"), "export leaked credentials")
	mu.Lock()
	defer mu.Unlock()
	require(t, len(paths) > 5, "routes not exercised")
}

func TestAppConsentPollingAndGenshin(t *testing.T) {
	queries := 0
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/account/ma-cn-passport/app/createQRLogin":
			require(t, r.Header.Get("Cookie") == "", "QR leaked cookie")
			respond(w, Object{"url": "https://user.mihoyo.com/login-platform/mobile.html?token_types=1", "ticket": "ticket"})
		case "/account/ma-cn-passport/app/queryQRLoginStatus":
			queries++
			require(t, r.Header.Get("Cookie") == "", "poll leaked cookie")
			if queries == 1 {
				respond(w, Object{"status": "Scanned"})
				return
			}
			respond(w, Object{"status": "Confirmed", "user_info": Object{"aid": "123", "mid": "mid123"}, "tokens": []any{Object{"token_type": 4, "token": "not-stoken"}, Object{"token_type": 1, "token": "app-secret"}}})
		case "/binding/api/getUserGameRolesByStoken":
			verifyDS1(t, r)
			respond(w, Object{"list": []any{Object{"game_biz": "hk4e_cn", "game_uid": "100", "region": "prod_gf_cn"}, Object{"game_biz": "nap_cn", "game_uid": "200", "region": "prod_gf_cn"}}})
		case "/binding/api/genAuthKey":
			verifyDS1(t, r)
			var b Object
			_ = json.NewDecoder(r.Body).Decode(&b)
			require(t, b["auth_appid"] == "webview_gacha" && b["game_biz"] == "hk4e_cn" && b["game_uid"] == float64(100), "genAuthKey body")
			respond(w, Object{"authkey_ver": 1, "sign_type": 2, "authkey": "key%2Bwith%2Fslash%3D"})
		case "/genshin":
			require(t, r.Header.Get("Cookie") == "" && r.Header.Get("DS") == "", "SToken leaked to record endpoint")
			q := r.URL.Query()
			require(t, q.Get("authkey") == "key+with/slash=", "authkey encoded incorrectly")
			for k, v := range map[string]string{"authkey_ver": "1", "sign_type": "2", "auth_appid": "webview_gacha", "game_biz": "hk4e_cn", "region": "prod_gf_cn", "gacha_type": "301", "size": "20", "page": "1", "end_id": "0"} {
				require(t, q.Get(k) == v, "missing record parameter "+k)
			}
			respond(w, Object{"list": []any{Object{"uid": "100", "id": "90071992547409931234"}}})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	ctx := context.Background()
	require(t, (*Credential)(nil).AccountID() == "" && (*Session)(nil).AccountID() == "" && (*QR)(nil).URL() == "", "nil accessors")
	require(t, testSession().AccountID() == "123", "App account accessor")
	_, e := c.CreateAppQR(ctx, false, "123")
	require(t, errors.Is(e, ErrConsent), "consent not required")
	q, e := c.CreateAppQR(ctx, true, "123")
	noError(t, e)
	require(t, strings.HasPrefix(q.URL(), "https://user.mihoyo.com/"), "QR rendering URL")
	p, e := c.PollAppQR(ctx, q)
	noError(t, e)
	require(t, p.Status == Scanned && p.Session == nil, "scan mistaken for authorization")
	p, e = c.PollAppQR(ctx, q)
	noError(t, e)
	require(t, p.Status == Confirmed && p.Session.token == "app-secret", "wrong token type")
	roles, e := c.AppRoles(ctx, p.Session)
	noError(t, e)
	require(t, len(roles) == 2 && roles[1].GameBiz == "nap_cn", "supported App roles missing")
	access, e := c.VerifyGenshinAccess(ctx, p.Session, roles[0])
	noError(t, e)
	require(t, access.Count == 1 && !access.FullHistory, "access scope misleading")
	q.expected = "999"
	_, e = c.PollAppQR(ctx, q)
	require(t, errors.Is(e, ErrAccountMismatch), "QR account mismatch accepted")
	for _, v := range []any{q, p.Session, &Credential{aid: "123", cookie: "web-secret"}} {
		for _, format := range []string{"%v", "%+v", "%#v"} {
			require(t, !strings.Contains(fmt.Sprintf(format, v), "secret"), "format leaked secret")
		}
		b, e := json.Marshal(v)
		noError(t, e)
		require(t, !strings.Contains(string(b), "secret"), "JSON leaked secret")
	}
}
func verifyDS1(t *testing.T, r *http.Request) {
	t.Helper()
	require(t, strings.Contains(r.Header.Get("Cookie"), "stoken=app-secret"), "missing SToken")
	ds := strings.Split(r.Header.Get("DS"), ",")
	require(t, len(ds) == 3, "missing DS1")
	sum := md5.Sum([]byte("salt=" + appSalt + "&t=" + ds[0] + "&r=" + ds[1]))
	require(t, ds[2] == hex.EncodeToString(sum[:]), "DS1 hash")
	require(t, r.Header.Get("x-rpc-client_type") == "2" && r.Header.Get("x-rpc-app_version") == appVersion, "App profile")
}

func TestStarRailExchangeSixPoolsPaginationAndMerge(t *testing.T) {
	var callsMu sync.Mutex
	calls := map[string]int{}
	secondSync := false
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		callsMu.Lock()
		calls[path]++
		callsMu.Unlock()
		switch path {
		case "/binding/api/getUserGameRolesByStoken":
			verifyDS1(t, r)
			respond(w, roleData("hkrpg_cn"))
		case "/account/ma-cn-session/app/exchange":
			require(t, r.Header.Get("Cookie") == "", "exchange leaked original Cookie")
			b, _ := io.ReadAll(r.Body)
			var data Object
			noError(t, decode(b, &data))
			require(t, text(data["mid"]) == "mid123" && number(data["dst_token_type"]) == 4, "exchange identity/type")
			src := object(data["src_token"])
			require(t, number(src["token_type"]) == 1 && text(src["token"]) == "app-secret", "exchange source")
			ds := strings.Split(r.Header.Get("DS"), ",")
			require(t, len(ds) == 3, "missing DS2")
			sum := md5.Sum([]byte("salt=" + exchangeSalt + "&t=" + ds[0] + "&r=" + ds[1] + "&b=" + string(b) + "&q="))
			require(t, ds[2] == hex.EncodeToString(sum[:]), "DS2 does not hash exact body")
			for _, h := range []string{"x-rpc-sdk_version", "x-rpc-account_version", "x-rpc-device_id", "x-rpc-game_biz"} {
				require(t, r.Header.Get(h) != "", "missing exchange header")
			}
			respond(w, Object{"token": Object{"token_type": 4, "token": "transient-web-secret"}})
		case "/common/badge/v1/login/account":
			cookie := r.Header.Get("Cookie")
			require(t, strings.Contains(cookie, "cookie_token_v2=transient-web-secret") && !strings.Contains(cookie, "app-secret"), "badge credential separation")
			var body Object
			_ = json.NewDecoder(r.Body).Decode(&body)
			require(t, body["uid"] == "100" && body["region"] == "prod_gf_cn" && body["game_biz"] == "hkrpg_cn", "badge role body")
			w.Header().Add("Set-Cookie", "e_hkrpg_token=event-secret; Secure; HttpOnly")
			w.Header().Add("Set-Cookie", "tracking=must-drop")
			respond(w, Object{})
		default:
			require(t, strings.HasPrefix(path, "/star/"), "unexpected route")
			cookie := r.Header.Get("Cookie")
			require(t, strings.Contains(cookie, "e_hkrpg_token=event-secret") && strings.Contains(cookie, "cookie_token_v2=transient-web-secret") && !strings.Contains(cookie, "stoken=") && !strings.Contains(cookie, "tracking="), "statistics credential separation")
			require(t, r.Header.Get("Origin") == "https://act.mihoyo.com" && r.Header.Get("Referer") == starReferer, "statistics origin")
			q := r.URL.Query()
			for k, v := range map[string]string{"game_biz": "hkrpg_cn", "uid": "100", "region": "prod_gf_cn", "badge_uid": "100", "badge_region": "prod_gf_cn"} {
				require(t, q.Get(k) == v, "missing statistics identity")
			}
			switch path {
			case "/star/index":
				respond(w, Object{"total_count": "123", "stoken": "must-not-persist", "unknown": Object{"cookie": "must-not-persist"}})
			case "/star/brief":
				respond(w, Object{"items": []any{Object{"item_id": "2", "count": 3}}})
			case "/star/pool_stat":
				respond(w, Object{"cards": []any{Object{"gacha_id": "1", "version": "3", "total_count": 100}}})
			case "/star/five_star_list":
				kind := q.Get("gacha_type")
				require(t, kind != "", "missing pool type")
				first := Object{"uuid": kind + "-a", "id": json.Number("90071992547409931234"), "item": Object{"id": "1", "name": "first", "icon": "https://example.test/icon.png"}, "gacha_count": 70}
				last := Object{"uuid": kind + "-b", "id": "90071992547409931235", "item": Object{"id": "2", "name": "second"}, "gacha_count": 50}
				if q.Get("max_id") == "0" {
					require(t, q.Get("version_id") == "0", "first page cursor")
					if secondSync {
						respond(w, Object{"list": []any{last}, "has_more": false})
						return
					}
					respond(w, Object{"list": []any{Object{"id": "progress", "gacha_count": 25}, first}, "version_id": "90071992547409931230", "next_max_id": "90071992547409931234", "has_more": true})
				} else {
					require(t, q.Get("version_id") == "90071992547409931230" && q.Get("max_id") == "90071992547409931234", "continuation precision")
					respond(w, Object{"list": []any{first, last}, "has_more": false})
				}
			default:
				http.NotFound(w, r)
			}
		}
	})
	ctx := context.Background()
	store := NewSnapshotStore(t.TempDir())
	r := testRole("hkrpg_cn")
	snap, e := c.SyncStarRail(ctx, testSession(), r, store)
	noError(t, e)
	require(t, len(snap.StarPools) == 6, "not six pools")
	for _, p := range snap.StarPools {
		require(t, len(p.FiveStar) == 2 && len(p.Progress) == 1 && p.Complete, "pagination/dedup/progress separation")
	}
	callsMu.Lock()
	require(t, calls["/star/five_star_list"] == 12 && calls["/star/pool_stat"] == 6, "six pools not fully paginated")
	callsMu.Unlock()
	secondSync = true
	snap, e = c.SyncStarRail(ctx, testSession(), r, store)
	noError(t, e)
	for _, p := range snap.StarPools {
		require(t, len(p.FiveStar) == 2, "history merge lost old item or duplicated UUID")
	}
	b, e := snap.Export()
	noError(t, e)
	for _, secret := range []string{"app-secret", "transient-web-secret", "event-secret", "must-not-persist", "stoken", "authkey"} {
		require(t, !strings.Contains(string(b), secret), "snapshot leaked secret field")
	}
	require(t, strings.Contains(string(b), "90071992547409931234"), "large ID lost precision")
	loaded, e := store.Load("123", "star-rail", r)
	noError(t, e)
	require(t, len(loaded.StarPools) == 6, "load mismatch")
	path, e := store.path("123", "star-rail", r)
	noError(t, e)
	info, e := os.Stat(path)
	noError(t, e)
	require(t, info.Mode().Perm() == 0600, "snapshot permissions")
	_, e = store.Load("999", "star-rail", r)
	require(t, errors.Is(e, ErrNotFound), "cross-account read")
	other := r
	other.GameUID = "999"
	_, e = store.Load("123", "star-rail", other)
	require(t, errors.Is(e, ErrNotFound), "cross-UID read")
}

func TestStarRailFailuresNeverSavePartialData(t *testing.T) {
	for _, mode := range []string{"exchange-type", "badge-missing", "role", "uid", "nested-uid", "loop", "no-cursor", "api", "http", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			pages := 0
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/binding/api/getUserGameRolesByStoken":
					if mode == "role" {
						respond(w, roleData("hk4e_cn"))
					} else {
						respond(w, roleData("hkrpg_cn"))
					}
				case "/account/ma-cn-session/app/exchange":
					typ := 4
					if mode == "exchange-type" {
						typ = 1
					}
					respond(w, Object{"token": Object{"token_type": typ, "token": "transient-secret"}})
				case "/common/badge/v1/login/account":
					if mode != "badge-missing" {
						w.Header().Add("Set-Cookie", "e_hkrpg_token=event-secret")
					}
					respond(w, Object{})
				case "/star/index":
					if mode == "api" {
						_, _ = io.WriteString(w, `{"retcode":-100,"message":"https://secret.test/?stoken=secret","data":{}}`)
						return
					}
					if mode == "http" {
						http.Error(w, "secret https://secret.test", 403)
						return
					}
					if mode == "invalid" {
						_, _ = io.WriteString(w, `{"retcode":0,"data":`)
						return
					}
					if mode == "uid" {
						respond(w, Object{"uid": "999"})
						return
					}
					respond(w, Object{})
				case "/star/brief":
					respond(w, Object{})
				case "/star/pool_stat":
					if mode == "nested-uid" {
						respond(w, Object{"cards": []any{Object{"item": Object{"uid": "999"}}}})
						return
					}
					respond(w, Object{"cards": []any{}})
				case "/star/five_star_list":
					pages++
					require(t, pages < 4, "pagination did not stop")
					if mode == "no-cursor" {
						respond(w, Object{"list": []any{}, "has_more": true})
					} else {
						respond(w, Object{"list": []any{}, "has_more": true, "next_max_id": "10", "version_id": "1"})
					}
				default:
					t.Errorf("unexpected route %s", r.URL.Path)
				}
			})
			root := t.TempDir()
			store := NewSnapshotStore(root)
			_, e := c.SyncStarRail(context.Background(), testSession(), testRole("hkrpg_cn"), store)
			require(t, e != nil, "expected failure")
			require(t, !strings.Contains(e.Error(), "secret") && !strings.Contains(e.Error(), "http://") && !strings.Contains(e.Error(), "https://"), "unsafe error")
			entries, err := os.ReadDir(root)
			noError(t, err)
			require(t, len(entries) == 0, "partial snapshot saved")
		})
	}
}

func TestQRFailureStatesAndValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		code   int
		data   Object
		status QRStatus
		fail   bool
	}{
		{"waiting", 0, Object{"status": "Created"}, Waiting, false},
		{"scanned", 0, Object{"status": "Scanned"}, Scanned, false},
		{"expired", -3501, nil, Expired, false}, {"cancelled", -3505, nil, Cancelled, false},
		{"unknown", 0, Object{"status": "Other"}, "", true},
		{"verify", 0, Object{"status": "Confirmed", "need_realperson": true}, "", true},
		{"cookie-not-stoken", 0, Object{"status": "Confirmed", "user_info": Object{"aid": "123", "mid": "mid"}, "tokens": []any{Object{"token_type": 4, "token": "secret"}}}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(Object{"retcode": tc.code, "data": tc.data})
			})
			p, e := c.PollAppQR(context.Background(), &QR{app: true, ticket: "test", device: "device"})
			require(t, (e != nil) == tc.fail, "unexpected error state")
			if e == nil {
				require(t, p.Status == tc.status, "wrong poll state")
			}
		})
	}
	for _, raw := range []string{"https://evil.test/login-platform/mobile.html?token_types=1", "http://user.mihoyo.com/login-platform/mobile.html?token_types=1", "https://user.mihoyo.com/login-platform/mobile.html?token_types=4", "https://user.mihoyo.com/other?token_types=1"} {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) { respond(w, Object{"url": raw, "ticket": "secret"}) })
		_, e := c.CreateAppQR(context.Background(), true, "")
		require(t, e != nil, "unsafe App QR URL accepted")
	}
	h := make(http.Header)
	h.Add("Set-Cookie", "cookie_token_v2=secret")
	h.Add("Set-Cookie", "account_id_v2=999")
	_, e := webCredential(h, Object{"aid": "123"})
	require(t, errors.Is(e, ErrAccountMismatch), "mismatched cookie account")
}

type memorySecrets struct {
	data map[string][]byte
	fail bool
}

func (m *memorySecrets) Get(s, a string) ([]byte, error) {
	if m.fail {
		return nil, errors.New("unsafe secret error")
	}
	b, ok := m.data[s+"|"+a]
	if !ok {
		return nil, ErrNotFound
	}
	return append([]byte(nil), b...), nil
}
func (m *memorySecrets) Set(s, a string, b []byte) error {
	if m.fail {
		return errors.New("unsafe secret error")
	}
	m.data[s+"|"+a] = append([]byte(nil), b...)
	return nil
}
func (m *memorySecrets) Delete(s, a string) error {
	if m.fail {
		return errors.New("unsafe secret error")
	}
	delete(m.data, s+"|"+a)
	return nil
}
func TestVaultLegacySchemaSeparationAndFailures(t *testing.T) {
	m := &memorySecrets{data: map[string][]byte{}}
	legacy := &memorySecrets{data: map[string][]byte{WebKeyring + "|" + KeyringAccount: []byte(`{"aid":"123","cookie":"account_id_v2=123; cookie_token_v2=web-secret"}`), AppKeyring + "|" + KeyringAccount: []byte(`{"aid":"123","mid":"mid123","token":"app-secret","device":"test-device"}`)}}
	v := NewVaultWithStore(m)
	v.legacy = legacy
	web, app, e := v.Load()
	noError(t, e)
	require(t, web.AccountID() == "123", "web account accessor")
	require(t, web.aid == "123" && app.token == "app-secret", "GPUI schema not decoded")
	noError(t, v.SaveWeb(web))
	noError(t, v.SaveApp(app))
	require(t, len(m.data) == 2, "authorization separation")
	require(t, strings.Contains(string(m.data[AppKeyring+"|"+KeyringAccount]), `"token":"app-secret"`), "App schema changed")
	bad := *app
	bad.aid = "999"
	e = v.SaveApp(&bad)
	require(t, errors.Is(e, ErrAccountMismatch), "App mismatch accepted")
	e = v.SaveWeb(&Credential{aid: "999", cookie: "account_id_v2=999; cookie_token_v2=other"})
	require(t, errors.Is(e, ErrAccountMismatch), "web mismatch accepted")
	noError(t, v.ForgetApp())
	web, app, e = v.Load()
	noError(t, e)
	require(t, web != nil && app == nil, "forget App erased web or resurrected legacy")
	m.fail = true
	e = v.SaveWeb(web)
	require(t, errors.Is(e, ErrKeyring) && !strings.Contains(e.Error(), "unsafe"), "keyring error leaked")
	m.fail = false
	noError(t, v.ForgetWeb())
	web, app, e = v.Load()
	noError(t, e)
	require(t, web == nil && app == nil, "forget failed")
	m.data[WebKeyring+"|"+KeyringAccount] = []byte(`{"aid":"123","cookie":"cookie_token_v2=secret; account_id=999"}`)
	_, _, e = v.Load()
	require(t, e != nil, "invalid stored identity accepted")
}

func TestSnapshotMultisetLegacyIsolationAndSanitization(t *testing.T) {
	root := t.TempDir()
	store := NewSnapshotStore(root)
	r := testRole("nap_cn")
	path, e := store.path("123", "zzz", r)
	noError(t, e)
	noError(t, os.MkdirAll(filepath.Dir(path), 0700))
	noError(t, os.WriteFile(path, []byte(`{"version":1,"role":{"game_uid":"100","region":"prod_gf_cn"},"updated":1,"index":{},"pools":[{"gacha_type":2,"version":"1","cur_records":[{"item_id":1,"count":50},{"item_id":1,"count":50}]}]}`), 0600))
	old, e := store.Load("123", "zzz", r)
	noError(t, e)
	require(t, old.Kind == ZZZStatistics, "legacy metadata missing")
	next := &Snapshot{Version: 1, AccountID: "123", Game: "zzz", Kind: ZZZStatistics, Role: r, Index: Object{"stoken": "secret", "name": "https://example.test/?authkey=secret", "type_stats": []any{Object{"cookie": "secret", "total_count": 9}}}, Pools: []Object{{"gacha_type": "GACHA_TYPE_CHARACTER_UP", "version": "1", "cur_records": []any{Object{"item_id": 1, "count": 50}, Object{"item_id": 2, "count": 20}}}}}
	for i := 0; i < 3; i++ {
		next, e = store.MergeSave(next)
		noError(t, e)
	}
	require(t, len(next.Pools) == 1 && len(array(next.Pools[0]["cur_records"])) == 3, "multiset merge is not idempotent")
	b, e := next.Export()
	noError(t, e)
	require(t, !strings.Contains(string(b), "secret") && !strings.Contains(string(b), "cookie"), "export not sanitized")
	wrong := *next
	wrong.AccountID = "999"
	mergeSnapshot(next, &wrong)
	require(t, next.AccountID == "123", "cross-account merge")
	badRole := r
	badRole.Region = "../../escape"
	_, e = store.path("123", "zzz", badRole)
	require(t, e != nil, "path traversal")
	// Refuse corrupted existing snapshots rather than overwrite history.
	noError(t, os.WriteFile(path, []byte(`{broken`), 0600))
	_, e = store.MergeSave(next)
	require(t, errors.Is(e, ErrSnapshot), "corrupt history overwritten")
	data, e := os.ReadFile(path)
	noError(t, e)
	require(t, string(data) == `{broken`, "old bytes overwritten")
}

func TestTransportRedirectAndUIDErrorsSanitized(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("followed redirect with credentials") }))
	defer target.Close()
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL+"/?authkey=secret", 302) })
	_, e := c.AppRoles(context.Background(), testSession())
	require(t, e != nil && !strings.Contains(e.Error(), "secret") && !strings.Contains(e.Error(), target.URL), "redirect error leaked URL")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, e = c.AppRoles(ctx, testSession())
	require(t, errors.Is(e, context.Canceled), "context lost")
	c = testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/binding/api/getUserGameRolesByStoken":
			respond(w, roleData("hk4e_cn"))
		case "/binding/api/genAuthKey":
			respond(w, Object{"authkey": "literal+base64/key=", "authkey_ver": 1, "sign_type": 2})
		default:
			require(t, r.URL.Query().Get("authkey") == "literal+base64/key=", "literal plus lost")
			respond(w, Object{"list": []any{Object{"uid": "999"}}})
		}
	})
	_, e = c.VerifyGenshinAccess(context.Background(), testSession(), testRole("hk4e_cn"))
	require(t, errors.Is(e, ErrRoleMismatch), "UID inconsistency accepted")
	// Ensure a wrapped transport URL cannot escape through the public errors.
	c.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, &url.Error{Op: "GET", URL: "https://secret.test/?authkey=secret", Err: errors.New("secret")}
	})
	_, e = c.AppRoles(context.Background(), testSession())
	require(t, e != nil && !strings.Contains(e.Error(), "secret") && !strings.Contains(e.Error(), "://"), "transport error leaked")
}

func TestWaitPageCancellation(t *testing.T) {
	noError(t, waitPage(context.Background(), time.Nanosecond))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require(t, errors.Is(waitPage(ctx, time.Hour), context.Canceled), "pagination ignored cancellation")
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
