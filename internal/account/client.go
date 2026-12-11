package account

import (
	"bytes"
	"context"
	"crypto/md5" // Official public DS protocol, not password hashing.
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	appID        = "bll8iq97cem8"
	appVersion   = "2.119.2"
	appSalt      = "24cf11fb14a84f0683e7cadf7c788ba2"
	exchangeSalt = "JwYDpKvLj6MrMqqYU6jTKF17KNO2PXoS"
	starReferer  = "https://act.mihoyo.com/sr/event/gt-aio/gacha-records/index.html"
)

// Client is safe for concurrent use. It reuses scoped record sessions, but never
// follows redirects or logs credentials. Tests use an isolated transport/store.
type Client struct {
	recordMu       sync.Mutex
	recordSessions map[string]recordSession
	proofMu        sync.Mutex
	proofEntry     verificationProofEntry
	proofLoaded    bool
	recordVault    *Vault

	recordHost string // empty uses the official CN battle chronicle host

	http                                                                        *http.Client
	passport, binding, zzz, star, genshin, zzzPulls, zzzRecord, starCultivation string
	pageDelay                                                                   time.Duration
}

func NewClient() *Client { return newClient(http.DefaultTransport) }
func newClient(rt http.RoundTripper) *Client {
	return &Client{http: &http.Client{Transport: rt, Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		passport: "https://passport-api.miyoushe.com", binding: "https://api-takumi.miyoushe.com",
		zzz:             "https://act-api-takumi.mihoyo.com/event/nap_gacha_record",
		zzzRecord:       "https://api-takumi-record.mihoyo.com/event/game_record_zzz/api/zzz",
		zzzPulls:        "https://public-operation-nap.mihoyo.com/common/gacha_record/api/getGachaLog",
		star:            "https://act-api-takumi.mihoyo.com/event/rpg_gacha_record",
		starCultivation: "https://act-api-takumi.mihoyo.com/event/rpgcultivate",
		genshin:         "https://public-operation-hk4e.mihoyo.com/gacha_info/api/getGachaLog", pageDelay: 300 * time.Millisecond}
}

func randomDevice() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", errors.New("secure randomness unavailable")
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:], nil
}
func jsonBody(v any) ([]byte, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return nil, ErrInvalidResponse
	}
	return b, nil
}
func decode(b []byte, target any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if d.Decode(target) != nil {
		return ErrInvalidResponse
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return ErrInvalidResponse
	}
	return nil
}

type envelope struct {
	Retcode *int   `json:"retcode"`
	Data    Object `json:"data"`
}

// request never returns URL-bearing *url.Error or any raw response text.
func (c *Client) request(ctx context.Context, op, method, endpoint string, q url.Values, body []byte, h http.Header) (Object, http.Header, int, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, nil, 0, errors.New("invalid service endpoint")
	}
	if q != nil {
		u.RawQuery = q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(body))
	if err != nil {
		return nil, nil, 0, errors.New("cannot prepare official request")
	}
	req.Header = h.Clone()
	if req.Header == nil {
		req.Header = make(http.Header)
	}
	req.Header.Set("Accept", "application/json")
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "Mozilla/5.0 HoyoCenter/0.1")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, 0, ctx.Err()
		}
		return nil, nil, 0, fmt.Errorf("%s: cannot connect to official service", op)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, 0, &APIError{Operation: op, HTTPStatus: resp.StatusCode}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024+1))
	if err != nil || len(b) > 16*1024*1024 {
		return nil, nil, 0, ErrInvalidResponse
	}
	var v envelope
	if decode(b, &v) != nil || v.Retcode == nil {
		return nil, nil, 0, ErrInvalidResponse
	}
	return v.Data, resp.Header, *v.Retcode, nil
}
func (c *Client) call(ctx context.Context, op, method, endpoint string, q url.Values, body []byte, h http.Header) (Object, http.Header, error) {
	d, h, code, e := c.request(ctx, op, method, endpoint, q, body, h)
	if e != nil {
		return nil, nil, e
	}
	if code != 0 {
		return nil, nil, &APIError{Operation: op, Code: code}
	}
	if d == nil {
		return nil, nil, ErrInvalidResponse
	}
	return d, h, nil
}
func qrHeaders(device string, app bool) http.Header {
	h := http.Header{"X-Rpc-App_id": {appID}, "X-Rpc-Device_id": {device}}
	if app {
		h.Set("x-rpc-device_name", "Hoyo Center")
		h.Set("x-rpc-device_model", "Linux PC")
	}
	return h
}

// CreateWebQR starts the existing unified account login; it requests no SToken.
func (c *Client) CreateWebQR(ctx context.Context, expectedAccount string) (*QR, error) {
	return c.createQR(ctx, false, expectedAccount)
}

// CreateAppQR requires explicit consent to broad App account-level SToken access.
// expectedAccount should be the unified account ID, or empty if no account is selected.
func (c *Client) CreateAppQR(ctx context.Context, consent bool, expectedAccount string) (*QR, error) {
	if !consent {
		return nil, ErrConsent
	}
	return c.createQR(ctx, true, expectedAccount)
}
func (c *Client) createQR(ctx context.Context, app bool, expected string) (*QR, error) {
	if expected != "" && !digits.MatchString(expected) {
		return nil, ErrCredentials
	}
	device, e := randomDevice()
	if e != nil {
		return nil, e
	}
	kind := "web"
	if app {
		kind = "app"
	}
	d, _, e := c.call(ctx, "create QR", "POST", c.passport+"/account/ma-cn-passport/"+kind+"/createQRLogin", nil, []byte(`{}`), qrHeaders(device, app))
	if e != nil {
		return nil, e
	}
	raw := text(d["url"])
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.Host != "user.mihoyo.com" || u.User != nil || (app && (u.Path != "/login-platform/mobile.html" || u.Query().Get("token_types") != "1")) || !nonempty(d["ticket"]) {
		return nil, ErrInvalidResponse
	}
	return &QR{url: raw, ticket: text(d["ticket"]), device: device, app: app, expected: expected}, nil
}
func (c *Client) poll(ctx context.Context, q *QR, app bool) (QRStatus, Object, http.Header, error) {
	if q == nil || q.app != app || q.ticket == "" {
		return "", nil, nil, ErrInvalidResponse
	}
	kind := "web"
	if app {
		kind = "app"
	}
	body, _ := jsonBody(Object{"ticket": q.ticket})
	d, h, code, e := c.request(ctx, "poll QR", "POST", c.passport+"/account/ma-cn-passport/"+kind+"/queryQRLoginStatus", nil, body, qrHeaders(q.device, app))
	if e != nil {
		return "", nil, nil, e
	}
	if code == -3501 {
		return Expired, nil, nil, nil
	}
	if code == -3505 {
		return Cancelled, nil, nil, nil
	}
	if code != 0 {
		return "", nil, nil, &APIError{Operation: "poll QR", Code: code}
	}
	switch text(d["status"]) {
	case "Created":
		return Waiting, nil, nil, nil
	case "Scanned":
		return Scanned, nil, nil, nil
	case "Confirmed":
		if d["need_realperson"] == true || object(d["realname_info"])["required"] == true {
			return "", nil, nil, errors.New("complete identity verification in the official app before authorizing")
		}
		return Confirmed, d, h, nil
	}
	return "", nil, nil, ErrInvalidResponse
}
func (c *Client) PollWebQR(ctx context.Context, q *QR) (WebPoll, error) {
	status, d, h, e := c.poll(ctx, q, false)
	if e != nil {
		return WebPoll{}, e
	}
	result := WebPoll{Status: status}
	if status != Confirmed {
		return result, nil
	}
	cred, e := webCredential(h, object(d["user_info"]))
	if e != nil {
		return WebPoll{}, e
	}
	if q.expected != "" && cred.aid != q.expected {
		return WebPoll{}, ErrAccountMismatch
	}
	result.Credential = cred
	return result, nil
}
func (c *Client) PollAppQR(ctx context.Context, q *QR) (AppPoll, error) {
	status, d, _, e := c.poll(ctx, q, true)
	if e != nil {
		return AppPoll{}, e
	}
	result := AppPoll{Status: status}
	if status != Confirmed {
		return result, nil
	}
	user := object(d["user_info"])
	s := &Session{aid: text(user["aid"]), mid: text(user["mid"]), device: q.device}
	tokens := array(d["tokens"])
	tokens = append(tokens, d["token"])
	for _, v := range tokens {
		t := object(v)
		if number(t["token_type"]) == 1 {
			s.token = text(t["token"])
			break
		}
	}
	if !validSession(s) {
		return AppPoll{}, ErrCredentials
	}
	if q.expected != "" && q.expected != s.aid {
		return AppPoll{}, ErrAccountMismatch
	}
	result.Session = s
	return result, nil
}
func webCredential(h http.Header, user Object) (*Credential, error) {
	allowed := map[string]bool{"account_id": true, "account_id_v2": true, "account_mid_v2": true, "cookie_token": true, "cookie_token_v2": true, "ltoken": true, "ltoken_v2": true, "ltuid": true, "ltuid_v2": true, "ltmid_v2": true}
	pairs := map[string]string{}
	for _, cookie := range (&http.Response{Header: h}).Cookies() {
		if allowed[cookie.Name] && safeCookie(cookie.Value) {
			if old, ok := pairs[cookie.Name]; ok && old != cookie.Value {
				return nil, ErrCredentials
			}
			pairs[cookie.Name] = cookie.Value
		}
	}
	aid := text(user["aid"])
	if aid == "" {
		aid = pairs["account_id_v2"]
	}
	if aid == "" {
		aid = pairs["account_id"]
	}
	for _, key := range []string{"account_id", "account_id_v2", "ltuid", "ltuid_v2"} {
		if pairs[key] != "" && pairs[key] != aid {
			return nil, ErrAccountMismatch
		}
	}
	if !digits.MatchString(aid) || (pairs["cookie_token"] == "" && pairs["cookie_token_v2"] == "") {
		return nil, ErrCredentials
	}
	if pairs["account_id"] == "" && pairs["account_id_v2"] == "" {
		pairs["account_id_v2"] = aid
	}
	values := url.Values{}
	for k, v := range pairs {
		values.Set(k, v)
	}
	// Values.Encode provides deterministic key sorting; cookie values are NOT URL encoded.
	var b strings.Builder
	for _, kv := range strings.Split(values.Encode(), "&") {
		key, _, _ := strings.Cut(kv, "=")
		if b.Len() > 0 {
			b.WriteString("; ")
		}
		b.WriteString(key + "=" + pairs[key])
	}
	return &Credential{aid: aid, cookie: b.String()}, nil
}
func safeCookie(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r <= 32 || r >= 127 || strings.ContainsRune(";\",\\", r) {
			return false
		}
	}
	return true
}
func validSession(s *Session) bool {
	return s != nil && digits.MatchString(s.aid) && safeCookie(s.mid) && safeCookie(s.token) && identifier.MatchString(strings.ReplaceAll(s.device, "-", ""))
}
func (c *Client) authorized(s *Session) (http.Header, error) {
	if !validSession(s) {
		return nil, ErrCredentials
	}
	r, e := randomDevice()
	if e != nil {
		return nil, e
	}
	r = strings.ReplaceAll(r, "-", "")[:6]
	t := strconv.FormatInt(time.Now().Unix(), 10)
	sum := md5.Sum([]byte("salt=" + appSalt + "&t=" + t + "&r=" + r))
	h := qrHeaders(s.device, true)
	h.Set("Cookie", "stuid="+s.aid+"; stoken="+s.token+"; mid="+s.mid)
	h.Set("DS", t+","+r+","+hex.EncodeToString(sum[:]))
	h.Set("x-rpc-client_type", "2")
	h.Set("x-rpc-app_version", appVersion)
	h.Set("Referer", "https://app.mihoyo.com")
	h.Set("User-Agent", "Mozilla/5.0 (Linux; Android 17) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Mobile Safari/537.36 miHoYoBBS/"+appVersion)
	return h, nil
}
func (c *Client) WebRoles(ctx context.Context, cred *Credential) ([]Role, error) {
	if cred == nil {
		return nil, ErrCredentials
	}
	d, _, e := c.call(ctx, "web roles", "GET", c.passport+"/binding/api/getUserGameRolesByCookieToken", url.Values{"game_biz": {"nap_cn"}}, nil, http.Header{"Cookie": {cred.cookie}})
	if e != nil {
		return nil, e
	}
	return parseRoles(d, true)
}
func (c *Client) AppRoles(ctx context.Context, s *Session) ([]Role, error) {
	h, e := c.authorized(s)
	if e != nil {
		return nil, e
	}
	d, _, e := c.call(ctx, "App roles", "GET", c.binding+"/binding/api/getUserGameRolesByStoken", nil, nil, h)
	if e != nil {
		return nil, e
	}
	return parseRoles(d, false)
}
func parseRoles(d Object, web bool) ([]Role, error) {
	if _, ok := d["list"].([]any); !ok {
		return nil, ErrInvalidResponse
	}
	roles := []Role{}
	for _, v := range array(d["list"]) {
		o := object(v)
		r := Role{GameBiz: text(o["game_biz"]), GameUID: text(o["game_uid"]), Region: text(o["region"]), Nickname: text(o["nickname"]), RegionName: text(o["region_name"])}
		if web {
			if r.GameBiz != "" && r.GameBiz != "nap_cn" {
				return nil, ErrRoleMismatch
			}
			r.GameBiz = "nap_cn"
		} else if !SupportedGameBiz(r.GameBiz) {
			continue
		}
		if !validRole(r) {
			return nil, ErrInvalidResponse
		}
		roles = append(roles, r)
	}
	return roles, nil
}
func requireRole(roles []Role, r Role) error {
	for _, v := range roles {
		if sameRole(v, r) {
			return nil
		}
	}
	return ErrRoleMismatch
}
func waitPage(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Access proves only a successful read of the Genshin limited-character first
// page. An empty page does not prove that the account has no historical pulls.
type Access struct {
	Count       int
	GameBiz     string
	Pool        int
	FullHistory bool
}

func (c *Client) genshinAuthParameters(ctx context.Context, s *Session, r Role) (url.Values, error) {
	if r.GameBiz != "hk4e_cn" || !validRole(r) {
		return nil, ErrRoleMismatch
	}
	roles, e := c.AppRoles(ctx, s)
	if e != nil {
		return nil, e
	}
	if e = requireRole(roles, r); e != nil {
		return nil, e
	}
	h, e := c.authorized(s)
	if e != nil {
		return nil, e
	}
	uid, e := strconv.ParseUint(r.GameUID, 10, 64)
	if e != nil {
		return nil, ErrRoleMismatch
	}
	body, _ := jsonBody(Object{"auth_appid": "webview_gacha", "game_biz": r.GameBiz, "game_uid": uid, "region": r.Region})
	d, _, e := c.call(ctx, "Genshin genAuthKey", "POST", c.binding+"/binding/api/genAuthKey", nil, body, h)
	if e != nil {
		return nil, e
	}
	if number(d["authkey_ver"]) != 1 || number(d["sign_type"]) != 2 || !nonempty(d["authkey"]) {
		return nil, ErrInvalidResponse
	}
	// PathUnescape, unlike QueryUnescape, preserves literal Base64 '+'.
	key, e := url.PathUnescape(text(d["authkey"]))
	if e != nil {
		return nil, ErrInvalidResponse
	}
	q := url.Values{"authkey": {key}, "authkey_ver": {"1"}, "sign_type": {"2"}, "auth_appid": {"webview_gacha"}, "region": {r.Region}, "lang": {"zh-cn"}, "game_biz": {r.GameBiz}, "gacha_type": {"301"}, "size": {"20"}, "page": {"1"}, "end_id": {"0"}}
	return q, nil
}

func (c *Client) VerifyGenshinAccess(ctx context.Context, s *Session, r Role) (Access, error) {
	q, e := c.genshinAuthParameters(ctx, s, r)
	if e != nil {
		return Access{}, e
	}
	d, _, e := c.call(ctx, "Genshin record verification", "GET", c.genshin, q, nil, nil)
	if e != nil {
		return Access{}, e
	}
	rows, ok := d["list"].([]any)
	if !ok {
		return Access{}, ErrInvalidResponse
	}
	for _, v := range rows {
		if text(object(v)["uid"]) != r.GameUID {
			return Access{}, ErrRoleMismatch
		}
	}
	return Access{Count: len(rows), GameBiz: r.GameBiz, Pool: 301}, nil
}
