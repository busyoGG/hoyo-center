package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestVerificationBH3v3 tests the BH3 (bh3_cn, 崩坏3) geetest v3 verification flow.
// BH3 uses card/wapi endpoints (like Genshin, ZZZ, and HYG) but returns v3 format (challenge+gt)
// instead of v4 format (captcha_id+risk_type).
func TestVerificationBH3v3(t *testing.T) {
	r := Role{GameBiz: "bh3_cn", GameUID: "100", Region: "prod_gf_cn"}
	calls, verified := 0, false
	var capturedAnswer Object
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		path := req.URL.Path
		if strings.Contains(path, "createVerification") {
			require(t, req.Header.Get("x-rpc-challenge_trace") == "trace-test", "missing challenge trace")
			require(t, req.Header.Get("Cookie") == "test-cookie", "missing cookie")
			require(t, req.Header.Get("x-rpc-challenge_game") == "1", "wrong game code")
			require(t, req.URL.Query().Get("is_high") == "true", "not high risk challenge")
			// BH3 returns v3 format: challenge + gt (not v4 captcha_id)
			json.NewEncoder(w).Encode(Object{"retcode": 0, "data": Object{
				"challenge": "test-challenge-bh3",
				"gt": "test-gt-bh3",
				"new_captcha": 1,
				"success": 1,
			}})
			return
		}
		if strings.Contains(path, "verifyVerification") {
			b := Object{}
			if err := json.NewDecoder(req.Body).Decode(&b); err != nil {
				t.Fatal(err)
			}
			capturedAnswer = b
			// BH3 v3 answer format: {validate: {...}, challenge: "..."}
			v := object(b["validate"])
			require(t, first(v, "pass_token") == "pass", "answer lost")
			require(t, first(b, "challenge") == "test-challenge-bh3", "challenge lost")
			verified = true
			json.NewEncoder(w).Encode(Object{"retcode": 0, "data": Object{"challenge": "proof"}})
			return
		}
		calls++
		if req.Header.Get("x-rpc-challenge") == "proof" {
			require(t, verified, "proof before verify")
			json.NewEncoder(w).Encode(Object{"retcode": 0, "data": Object{"current_resin": 1}})
			return
		}
		w.Header().Set("x-trace-id", "trace-test")
		json.NewEncoder(w).Encode(Object{"retcode": 10035, "data": Object{}})
	}))
	defer server.Close()
	c := NewClient()
	c.recordHost = server.URL
	_, err := c.recordQuery(context.Background(), "test-cookie", r, "note", "GET", nil, false)
	var gate *VerificationRequired
	require(t, errors.As(err, &gate), "missing typed verification error")
	require(t, gate.game == "1", "wrong game code in gate")
	require(t, !strings.Contains(gate.Error(), "test-cookie") && !strings.Contains(gate.Error(), server.URL), "secret in error")
	v, err := c.CreateVerification(context.Background(), gate)
	if err != nil {
		t.Fatal(err)
	}
	// Verify v3 fields are populated
	require(t, v.Challenge == "test-challenge-bh3", "challenge not set")
	require(t, v.GT == "test-gt-bh3", "gt not set")
	require(t, v.CaptchaID == "", "v4 captcha_id should be empty for v3")
	ctx, err := c.CompleteVerification(context.Background(), v, VerificationAnswer{"lot", "output", "pass", "time"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.recordQuery(ctx, "test-cookie", r, "note", "GET", nil, false); err != nil {
		t.Fatal(err)
	}
	// Verify the answer format sent to the server
	require(t, capturedAnswer["validate"] != nil, "validate field missing")
	require(t, capturedAnswer["challenge"] == "test-challenge-bh3", "challenge field missing")
	require(t, capturedAnswer["v4"] == nil, "v4 field should not be present for v3")
}
