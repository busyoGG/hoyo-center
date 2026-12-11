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

// TestVerificationZZZv4 tests the ZZZ (nap_cn) geetest v4 verification flow.
// ZZZ uses the toolcomsrv risk endpoints (createGeetest/verifyGeetest) with
// app_key=game_record_zzz and returns v4 format (captcha_id+risk_type), matching
// the official record page. (It previously used card/wapi with v3 challenge+gt.)
func TestVerificationZZZv4(t *testing.T) {
	r := Role{GameBiz: "nap_cn", GameUID: "100", Region: "prod_gf_cn"}
	verified := false
	var capturedAnswer Object
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		path := req.URL.Path
		if strings.Contains(path, "createGeetest") {
			require(t, req.Header.Get("x-rpc-challenge_trace") == "trace-test", "missing challenge trace")
			require(t, req.Header.Get("Cookie") == "test-cookie", "missing cookie")
			require(t, req.Header.Get("x-rpc-challenge_game") == "8", "wrong game code")
			require(t, req.URL.Query().Get("is_high") == "true", "not high risk challenge")
			require(t, req.URL.Query().Get("app_key") == "game_record_zzz", "wrong app_key")
			// ZZZ returns v4 format: captcha_id + risk_type
			json.NewEncoder(w).Encode(Object{"retcode": 0, "data": Object{
				"gt_version": "v4",
				"v4": Object{"captcha_id": "test-captcha-id", "risk_type": "icon|test-risk"},
			}})
			return
		}
		if strings.Contains(path, "verifyGeetest") {
			b := Object{}
			if err := json.NewDecoder(req.Body).Decode(&b); err != nil {
				t.Fatal(err)
			}
			capturedAnswer = b
			// ZZZ v4 answer format: {v4: {...}, gt_version: "v4", app_key: "game_record_zzz"}
			v := object(b["v4"])
			require(t, first(v, "pass_token") == "pass", "answer lost")
			require(t, first(b, "gt_version") == "v4", "gt_version lost")
			require(t, first(b, "app_key") == "game_record_zzz", "app_key lost")
			verified = true
			json.NewEncoder(w).Encode(Object{"retcode": 0, "data": Object{"challenge": "proof"}})
			return
		}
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
	require(t, gate.game == "8", "wrong game code in gate")
	require(t, !strings.Contains(gate.Error(), "test-cookie") && !strings.Contains(gate.Error(), server.URL), "secret in error")
	v, err := c.CreateVerification(context.Background(), gate)
	if err != nil {
		t.Fatal(err)
	}
	// Verify v4 fields are populated
	require(t, v.CaptchaID == "test-captcha-id", "captcha_id not set")
	require(t, v.RiskType == "icon|test-risk", "risk_type not set")
	require(t, v.Challenge == "", "v3 challenge should be empty for v4")
	ctx, err := c.CompleteVerification(context.Background(), v, VerificationAnswer{"lot", "output", "pass", "time"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.recordQuery(ctx, "test-cookie", r, "note", "GET", nil, false); err != nil {
		t.Fatal(err)
	}
	// Verify the answer format sent to the server
	require(t, capturedAnswer["v4"] != nil, "v4 field missing")
	require(t, capturedAnswer["gt_version"] == "v4", "gt_version field missing")
	require(t, capturedAnswer["app_key"] == "game_record_zzz", "app_key field missing")
	require(t, capturedAnswer["validate"] == nil, "validate field should not be present for v4")
}
