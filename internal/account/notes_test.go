package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestNotesExplicitFields(t *testing.T) {
	for _, tc := range []struct {
		biz          string
		data         Object
		label, value string
	}{
		{"hk4e_cn", Object{"current_resin": json.Number("0"), "max_resin": 200}, "原粹树脂", "0 / 200"},
		{"hkrpg_cn", Object{"current_stamina": 120, "max_stamina": 300}, "开拓力", "120 / 300"},
		{"nap_cn", Object{"energy": Object{"progress": Object{"current": 60, "max": 240}, "restore": 10800}}, "电量", "60 / 240"},
	} {
		notes, err := parseNotes(tc.biz, tc.data)
		noError(t, err)
		require(t, len(notes) == 1 && notes[0].Label == tc.label && notes[0].Value == tc.value, "incorrect or invented note")
	}
	_, err := parseNotes("hkrpg_cn", Object{"current_stamina": -1})
	require(t, errors.Is(err, ErrSnapshot), "invalid note accepted")
	_, err = parseNotes("hk4e_cn", Object{})
	require(t, errors.Is(err, ErrSnapshot), "missing fields became zero")
}
func TestNotesReadOnlyEndpointAndGate(t *testing.T) {
	for _, biz := range []string{"hk4e_cn", "hkrpg_cn", "nap_cn"} {
		t.Run(biz, func(t *testing.T) {
			gated := false
			requests := 0
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/binding/api/getUserGameRolesByStoken":
					respond(w, roleData(biz))
					return
				case "/account/ma-cn-session/app/exchange":
					respond(w, Object{"token": Object{"token_type": 4, "token": "web-secret"}, "user_info": Object{"aid": "123", "mid": "mid123"}})
					return
				}
				requests++
				if r.Method != "GET" {
					t.Fatal("notes must be read-only GET")
				}
				endpoint := "note"
				if biz == "hk4e_cn" {
					endpoint = "dailyNote"
				}
				if !strings.HasSuffix(r.URL.Path, "/"+endpoint) {
					t.Fatal("unexpected endpoint", r.URL.Path)
				}
				if gated {
					_ = json.NewEncoder(w).Encode(Object{"retcode": 1034, "data": nil})
					return
				}
				d := Object{"current_stamina": 100, "max_stamina": 300}
				if biz == "hk4e_cn" {
					d = Object{"current_resin": 100, "max_resin": 200}
				}
				if biz == "nap_cn" {
					d = Object{"energy": Object{"progress": Object{"current": 100, "max": 240}}}
				}
				respond(w, d)
			})
			c.recordHost = c.passport
			snap, err := c.FetchChronicle(context.Background(), nil, testSession(), testRole(biz), "notes", false)
			noError(t, err)
			require(t, snap.Section == "notes" && len(snap.Notes) == 1, "missing notes")
			store := ChronicleStore{Root: t.TempDir()}
			noError(t, store.Save(snap))
			_, err = store.Load("456", snap.Role, "notes", false)
			require(t, errors.Is(err, ErrNotFound), "cross-account notes")
			gated = true
			before := requests
			_, err = c.FetchChronicle(context.Background(), nil, testSession(), testRole(biz), "notes", false)
			var api *APIError
			require(t, errors.As(err, &api) && api.Code == 1034 && requests == before+1, "gate retried or hidden")
		})
	}
}
func TestCalendarRewardFields(t *testing.T) {
	items, err := parseCalendar("hkrpg_cn", Object{"act_list": []any{Object{"name": "活动", "reward_list": []any{Object{"name": "星琼", "num": 480}, Object{"name": "信用点"}}}}})
	noError(t, err)
	require(t, items[0].Entities[0].Quantity == "480" && items[0].Entities[1].Quantity == "", "reward count invented or lost")
	items, err = parseCalendar("nap_cn", Object{"activity_list": []any{Object{"name": "活动", "monochrome_cnt": 500, "monochrome_got_cnt": 100}}})
	noError(t, err)
	require(t, items[0].RewardTotal != nil && *items[0].RewardTotal == 500 && *items[0].RewardObtained == 100, "activity reward progress lost")
}
