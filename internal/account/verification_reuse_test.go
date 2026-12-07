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

func TestVerifiedRecordContextReuseAndIsolation(t *testing.T) {
	for _, biz := range []string{"hk4e_cn", "hkrpg_cn"} {
		t.Run(biz, func(t *testing.T) {
			expectedProof := false
			queries := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "verifyVerification") || strings.Contains(r.URL.Path, "verifyGeetest") {
					_ = json.NewEncoder(w).Encode(map[string]any{"retcode": 0, "data": map[string]any{"challenge": "official-proof"}})
					return
				}
				queries++
				got := r.Header.Get("x-rpc-challenge")
				if (got == "official-proof") != expectedProof {
					t.Errorf("query %d proof attached=%v, expected=%v", queries, got != "", expectedProof)
				}
				if got != "" {
					_ = json.NewEncoder(w).Encode(map[string]any{"retcode": 0, "data": map[string]any{}})
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"retcode": 1034, "message": "verification required", "data": map[string]any{}})
			}))
			defer srv.Close()
			c := NewClient()
			c.recordHost = srv.URL
			role := Role{GameBiz: biz, GameUID: "100", Region: "prod_gf_cn"}
			_, err := c.recordQuery(context.Background(), "cookie-a", role, "index", "GET", nil, false)
			var gate *VerificationRequired
			if !errors.As(err, &gate) {
				t.Fatalf("expected gate, got %v", err)
			}
			popup, cancelPopup := context.WithCancel(context.Background())
			verified, err := c.CompleteVerification(popup, &Verification{request: gate, expires: time.Now().Add(time.Minute)}, VerificationAnswer{"lot", "output", "pass", "time"})
			if err != nil {
				t.Fatal(err)
			}
			batch := WithVerifiedRecordContext(context.Background(), verified)
			cancelPopup()
			if batch.Err() != nil {
				t.Fatal("popup cancellation leaked to batch")
			}
			expectedProof = true
			if _, err = c.recordQuery(batch, "cookie-a", role, "character", "POST", map[string]any{"avatar_id": 1001}, false); err != nil {
				t.Fatal(err)
			}
			if _, err = c.recordQuery(batch, "cookie-a", role, "dailyNote", "GET", nil, false); err != nil {
				t.Fatal(err)
			}
			// The unpromoted proof still targets the original endpoint only.
			expectedProof = false
			_, _ = c.recordQuery(verified, "cookie-a", role, "other", "GET", nil, false)
			cases := []struct {
				name, cookie string
				role         Role
			}{
				{"other account", "cookie-b", role},
				{"other uid", "cookie-a", Role{GameBiz: biz, GameUID: "101", Region: role.Region}},
				{"other region", "cookie-a", Role{GameBiz: biz, GameUID: role.GameUID, Region: "other"}},
				{"other game", "cookie-a", Role{GameBiz: "nap_cn", GameUID: role.GameUID, Region: role.Region}},
			}
			for _, tt := range cases {
				t.Run(tt.name, func(t *testing.T) {
					_, err := c.recordQuery(batch, tt.cookie, tt.role, "index", "GET", nil, false)
					var e *VerificationRequired
					if !errors.As(err, &e) {
						t.Fatalf("proof escaped scope: %v", err)
					}
				})
			}
			c.recordHost = srv.URL + "/different-service"
			_, err = c.recordQuery(batch, "cookie-a", role, "index", "GET", nil, false)
			if !errors.As(err, &gate) {
				t.Fatalf("proof escaped service: %v", err)
			}
			c.recordHost = srv.URL
			proof := batch.Value(verificationContextKey{}).(verificationProof)
			originalExpiry := proof.expires
			copied := WithVerifiedRecordContext(context.Background(), batch).Value(verificationContextKey{}).(verificationProof)
			if !copied.expires.Equal(originalExpiry) {
				t.Fatal("copy extended expiry")
			}
			proof.expires = time.Now().Add(-time.Second)
			expired := context.WithValue(context.Background(), verificationContextKey{}, proof)
			_, err = c.recordQuery(expired, "cookie-a", role, "index", "GET", nil, false)
			if !errors.As(err, &gate) {
				t.Fatalf("expired proof accepted: %v", err)
			}
			if WithVerifiedRecordContext(context.Background(), expired).Value(verificationContextKey{}) != nil {
				t.Fatal("expired proof retained")
			}
			if WithVerifiedRecordContext(context.Background(), nil).Value(verificationContextKey{}) != nil {
				t.Fatal("nil proof retained")
			}
			parent, cancel := context.WithCancel(context.Background())
			attached := WithVerifiedRecordContext(parent, batch)
			cancel()
			if attached.Err() != context.Canceled {
				t.Fatal("application cancellation lost")
			}
		})
	}
}
