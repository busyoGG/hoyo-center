package account

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChronicleRoleRegionDisplayName(t *testing.T) {
	r := testRole("hk4e_cn")
	r.RegionName = "天空岛"
	for _, tc := range []struct {
		name string
		role Object
		bad  bool
	}{
		{"server-code", Object{"uid": r.GameUID, "region": r.Region}, false},
		{"bound-display-name", Object{"uid": r.GameUID, "region": r.RegionName}, false},
		{"wrong-uid-with-display-name", Object{"uid": "999999999", "region": r.RegionName}, true},
		{"wrong-role-id", Object{"role_id": "999999999", "region": r.RegionName}, true},
		{"wrong-server", Object{"server": "prod_qd_cn", "region": r.RegionName}, true},
		{"wrong-region", Object{"region": "prod_qd_cn"}, true},
		{"wrong-display-name", Object{"region": "世界树"}, true},
		{"wrong-game", Object{"game_biz": "hkrpg_cn", "region": r.RegionName}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := Object{"role": tc.role, "stats": Object{"active_day_number": 123}}
			original := text(tc.role["region"])
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				if q.URL.Query().Get("role_id") != r.GameUID || q.URL.Query().Get("server") != r.Region {
					t.Error("wrong request identity")
				}
				respond(w, d)
			}))
			defer srv.Close()
			c := NewClient()
			c.recordHost = srv.URL
			_, err := c.recordQuery(context.Background(), "test-cookie", r, "index", "GET", nil, false)
			if tc.bad {
				if !errors.Is(err, ErrRoleMismatch) {
					t.Fatal(err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if text(tc.role["region"]) != original {
				t.Fatal("response mutated")
			}
		})
	}
	// The compatibility is confined to role.region, not arbitrary nested fields.
	for _, d := range []Object{
		{"region": r.RegionName},
		{"role": Object{"region": r.RegionName}, "nested": Object{"uid": "999999999"}},
	} {
		if !errors.Is(validateChronicleIdentity(d, r), ErrRoleMismatch) {
			t.Fatal("unrelated mismatch accepted")
		}
	}
	r.RegionName = ""
	if !errors.Is(validateChronicleIdentity(Object{"role": Object{"region": "天空岛"}}, r), ErrRoleMismatch) {
		t.Fatal("unbound name accepted")
	}
}
