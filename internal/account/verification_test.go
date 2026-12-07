package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestVerificationRetryScope(t *testing.T) {
	for _, biz := range []string{"hk4e_cn", "hkrpg_cn"} {
		t.Run(biz, func(t *testing.T) {
			r := Role{GameBiz: biz, GameUID: "100", Region: "prod_gf_cn"}
			calls, verified := 0, false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				path := req.URL.Path
				if strings.Contains(path, "createVerification") || strings.Contains(path, "createGeetest") {
					require(t, req.Header.Get("x-rpc-challenge_trace") == "trace-test", "missing challenge trace")
					require(t, req.Header.Get("Cookie") == "test-cookie", "missing cookie")
					require(t, req.URL.Query().Get("is_high") == "true", "not high risk challenge")
					json.NewEncoder(w).Encode(Object{"retcode": 0, "data": Object{"v4": Object{"captcha_id": "test-id", "risk_type": "slide"}}})
					return
				}
				if strings.Contains(path, "verifyVerification") || strings.Contains(path, "verifyGeetest") {
					b := Object{}
					if err := json.NewDecoder(req.Body).Decode(&b); err != nil {
						t.Fatal(err)
					}
					v := object(b["v4"])
					require(t, first(v, "pass_token") == "pass", "answer lost")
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
			require(t, !strings.Contains(gate.Error(), "test-cookie") && !strings.Contains(gate.Error(), server.URL), "secret in error")
			v, err := c.CreateVerification(context.Background(), gate)
			if err != nil {
				t.Fatal(err)
			}
			ctx, err := c.CompleteVerification(context.Background(), v, VerificationAnswer{"lot", "output", "pass", "time"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = c.recordQuery(ctx, "test-cookie", r, "note", "GET", nil, false); err != nil {
				t.Fatal(err)
			}
			r.GameUID = "200"
			_, err = c.recordQuery(ctx, "test-cookie", r, "note", "GET", nil, false)
			require(t, errors.As(err, &gate), "proof leaked to different role")
			r.GameUID = "100"
			_, err = c.recordQuery(ctx, "test-cookie", r, "other", "GET", nil, false)
			require(t, errors.As(err, &gate), "proof leaked to different endpoint")
			require(t, calls == 4, "unexpected auto retries")
			v.expires = time.Now().Add(-time.Second)
			_, err = c.CompleteVerification(ctx, v, VerificationAnswer{"lot", "output", "pass", "time"})
			require(t, err != nil, "expired verification accepted")
		})
	}

}
