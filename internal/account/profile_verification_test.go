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

// A proof is scoped to the exact profile endpoint, body and selected account role.
func TestProfileVerificationBoundToOriginalQuery(t *testing.T) {
	for _, biz := range []string{"hk4e_cn", "hkrpg_cn"} {
		t.Run(biz, func(t *testing.T) {
			proofCalls := 0
			calls := 0
			r := testRole(biz)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				switch {
				case strings.Contains(q.URL.Path, "createVerification") || strings.Contains(q.URL.Path, "createGeetest"):
					respond(w, Object{"v4": Object{"captcha_id": "manual-captcha", "risk_type": "slide"}})
					return
				case strings.Contains(q.URL.Path, "verifyVerification") || strings.Contains(q.URL.Path, "verifyGeetest"):
					respond(w, Object{"challenge": "profile-proof"})
					return
				}
				calls++
				if q.Header.Get("x-rpc-challenge") == "profile-proof" {
					proofCalls++
					respond(w, profileFixture(biz, true))
					return
				}
				w.Header().Set("x-trace-id", "profile-trace")
				json.NewEncoder(w).Encode(Object{"retcode": 1034})
			}))
			defer srv.Close()
			c := NewClient()
			c.recordHost = srv.URL
			endpoint, method, p := "character/detail", "POST", Object{"character_ids": []int64{1001}}
			if biz == "hkrpg_cn" {
				endpoint, method, p = "avatar/info", "GET", Object{"need_wiki": true}
			}
			_, err := c.recordQuery(context.Background(), "test-cookie", r, endpoint, method, p, false)
			var gate *VerificationRequired
			if !errors.As(err, &gate) {
				t.Fatal(err)
			}
			challenge, err := c.CreateVerification(context.Background(), gate)
			noError(t, err)
			verified, err := c.CompleteVerification(context.Background(), challenge, VerificationAnswer{"manual-lot", "manual-output", "manual-pass", "manual-time"})
			noError(t, err)
			_, err = c.recordQuery(verified, "test-cookie", r, endpoint, method, p, false)
			noError(t, err)
			_, err = c.recordQuery(verified, "test-cookie", r, "index", "GET", nil, false)
			require(t, errors.As(err, &gate), "proof leaked to overview")
			if biz == "hk4e_cn" {
				_, err = c.recordQuery(verified, "test-cookie", r, endpoint, method, Object{"character_ids": []int64{1002}}, false)
				require(t, errors.As(err, &gate), "proof leaked to different character payload")
			}
			require(t, proofCalls == 1 && calls >= 3, "unexpected profile retry")
		})
	}
}
