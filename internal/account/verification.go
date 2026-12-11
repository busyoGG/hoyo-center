package account

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// VerificationRequired retains challenge context only in memory. Error text is redacted.
type VerificationRequired struct {
	*APIError
	cookie, path, trace, game, query, body string
	scope                                  verificationScope
}

func (e *VerificationRequired) Unwrap() error { return e.APIError }

// Verification contains an official challenge, never serialized to disk.
type Verification struct {
	CaptchaID, RiskType string
	Challenge, GT       string // geetest v3 fields (BH3, HYG)
	request             *VerificationRequired
	expires             time.Time
}
type VerificationAnswer struct {
	LotNumber     string `json:"lot_number"`
	CaptchaOutput string `json:"captcha_output"`
	PassToken     string `json:"pass_token"`
	GenTime       string `json:"gen_time"`
}

func (e *VerificationRequired) headers(q url.Values, body []byte) (http.Header, error) {
	h, err := recordHeaders(e.cookie, q, body)
	if err != nil {
		return nil, err
	}
	h.Set("x-rpc-challenge_game", e.game)
	h.Set("x-rpc-challenge_path", e.path)
	h.Set("x-rpc-challenge_trace", e.trace)
	h.Set("x-rpc-gt_version", "v4")
	return h, nil
}
func (c *Client) verificationEndpoint(e *VerificationRequired, verify bool) string {
	if e.game == "1" || e.game == "2" || e.game == "10" {
		host := c.recordHost
		if host == "" {
			host = "https://api-takumi-record.mihoyo.com"
		}
		if verify {
			return host + "/game_record/app/card/wapi/verifyVerification"
		}
		return host + "/game_record/app/card/wapi/createVerification"
	}
	host := "https://api-takumi.mihoyo.com/event"
	if c.recordHost != "" {
		host = c.recordHost
	}
	if verify {
		return host + "/toolcomsrv/risk/verifyGeetest"
	}
	return host + "/toolcomsrv/risk/createGeetest"
}
func (c *Client) CreateVerification(ctx context.Context, e *VerificationRequired) (*Verification, error) {
	if e == nil || e.cookie == "" {
		return nil, ErrCredentials
	}
	q := url.Values{"is_high": {"true"}}
	if e.game == "2" {
		q.Set("captcha_version", "v4")
	} else {
		q.Set("app_key", map[string]string{"6": "hkrpg_game_record", "8": "game_record_zzz"}[e.game])
	}
	h, err := e.headers(q, nil)
	if err != nil {
		return nil, err
	}
	d, _, err := c.call(ctx, "创建官方验证", "GET", c.verificationEndpoint(e, false), q, nil, h)
	if err != nil {
		return nil, err
	}
	if e.game == "1" || e.game == "10" {
		// BH3 and HYG return geetest v3 format (challenge + gt)
		challenge := first(d, "challenge")
		gt := first(d, "gt")
		if challenge == "" || gt == "" {
			return nil, ErrInvalidResponse
		}
		return &Verification{Challenge: challenge, GT: gt, request: e, expires: time.Now().Add(10 * time.Minute)}, nil
	}
	v4 := object(d["v4"])
	id := first(v4, "captcha_id")
	if id == "" {
		return nil, ErrInvalidResponse
	}
	return &Verification{CaptchaID: id, RiskType: first(v4, "risk_type"), request: e, expires: time.Now().Add(10 * time.Minute)}, nil
}

// A proof may be reused only inside this exact record-service/account/role scope.
// A completed proof is persisted to the system keyring (never plaintext files);
// the official service decides validity and rejects stale proofs with the gate.
type verificationScope struct {
	service, cookie, biz, region, uid string
}

type verificationProof struct {
	request   *VerificationRequired
	challenge string
	expires   time.Time
	shared    bool
}
type verificationContextKey struct{}

// WithVerifiedRecordContext copies a short-lived official proof onto a fresh
// parent without carrying the verification popup cancellation into later tasks.
// It never extends the proof lifetime; the service still validates every query.
func WithVerifiedRecordContext(parent, verified context.Context) context.Context {
	if verified == nil {
		return parent
	}
	proof, ok := verified.Value(verificationContextKey{}).(verificationProof)
	if !ok || proof.request == nil || proof.request.scope == (verificationScope{}) || !time.Now().Before(proof.expires) {
		return parent
	}
	proof.shared = true
	return context.WithValue(parent, verificationContextKey{}, proof)
}

// CompleteVerification validates a manually solved challenge with the official service.
// The resulting context initially targets the original query; callers may explicitly
// reuse it for the same record service/account/game/role using WithVerifiedRecordContext.
func (c *Client) CompleteVerification(ctx context.Context, v *Verification, a VerificationAnswer) (context.Context, error) {
	if v == nil || time.Now().After(v.expires) {
		return nil, ErrCredentials
	}
	if a.LotNumber == "" || a.CaptchaOutput == "" || a.PassToken == "" || a.GenTime == "" {
		return nil, ErrInvalidResponse
	}
	e := v.request
	var p Object
	if e.game == "1" || e.game == "10" {
		// BH3 and HYG use v3 answer format
		p = Object{"validate": a, "challenge": v.Challenge}
	} else {
		p = Object{"v4": a}
		if e.game == "2" {
			p["captcha_version"] = "v4"
		} else {
			p["gt_version"] = "v4"
			p["app_key"] = map[string]string{"6": "hkrpg_game_record", "8": "game_record_zzz"}[e.game]
		}
	}
	b, err := jsonBody(p)
	if err != nil {
		return nil, err
	}
	h, err := e.headers(nil, b)
	if err != nil {
		return nil, err
	}
	d, _, err := c.call(ctx, "提交官方验证", "POST", c.verificationEndpoint(e, true), nil, b, h)
	if err != nil {
		return nil, err
	}
	challenge := first(d, "challenge")
	if challenge == "" {
		return nil, ErrInvalidResponse
	}
	proof := verificationProof{request: e, challenge: challenge, expires: time.Now().Add(5 * time.Minute)}
	// Best effort: persist so the next official request can reuse it after a restart.
	_ = c.SaveVerificationProof(proof)
	return context.WithValue(ctx, verificationContextKey{}, proof), nil
}

// verificationProofFor returns the proof to attach for scope: the context proof
// when valid and matching, otherwise the keyring-persisted proof when matching.
// The official service decides validity; a rejected proof returns the 1034 gate.
func (c *Client) verificationProofFor(ctx context.Context, scope verificationScope) (verificationProof, bool) {
	if proof, ok := ctx.Value(verificationContextKey{}).(verificationProof); ok && proof.request != nil && time.Now().Before(proof.expires) && proof.request.scope == scope {
		return proof, true
	}
	return c.persistedVerification(scope)
}
