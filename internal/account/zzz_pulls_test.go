package account

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestZZZPullsSyncExportAndSeparateStatistics(t *testing.T) {
	role := testRole("nap_cn")
	store := NewSnapshotStore(t.TempDir())
	official := &Snapshot{Version: 1, AccountID: "123", Game: "zzz", Kind: ZZZStatistics, Role: role, Updated: 1234, Index: Object{"total_gacha_count": 999}, Pools: []Object{{"gacha_type": 2, "version": "3.4", "cur_records": []any{Object{"item_id": "1001", "count": 75, "is_up": true}}}}}
	_, e := store.MergeSave(official)
	noError(t, e)
	// An older UIGF draw must survive syncs, even if no longer server-visible.
	old := uigfFixture(t, "nap", role.GameUID, "2", "4")
	old = []byte(strings.ReplaceAll(string(old), "9007199254740993123", "100"))
	_, _, e = store.ImportUIGF(old, "123", role)
	noError(t, e)
	fail := false
	totalRequests := 0
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/binding/api/getUserGameRolesByStoken":
			respond(w, roleData("nap_cn"))
		case "/binding/api/genAuthKey":
			verifyDS1(t, r)
			var b Object
			_ = json.NewDecoder(r.Body).Decode(&b)
			require(t, b["game_biz"] == "nap_cn" && b["auth_appid"] == "webview_gacha", "wrong key request")
			respond(w, Object{"authkey": "literal+key/secret=", "authkey_ver": 1, "sign_type": 2})
		case "/zzz-pulls":
			totalRequests++
			q := r.URL.Query()
			require(t, r.Header.Get("Cookie") == "" && r.Header.Get("DS") == "", "SToken leaked to pull endpoint")
			require(t, q.Get("authkey") == "literal+key/secret=" && q.Get("gacha_type") == "" && q.Get("game_biz") == "nap_cn", "wrong encoded parameters")
			kind := q.Get("real_gacha_type")
			page := q.Get("page")
			if fail && kind == "3" {
				_ = json.NewEncoder(w).Encode(Object{"retcode": -100})
				return
			}
			row := func(id, rank string) Object {
				return Object{"uid": role.GameUID, "id": id, "item_id": "1001", "name": "模拟物品", "gacha_type": kind, "rank_type": rank, "time": "2026-12-01 12:00:00", "count": "1"}
			}
			rows := []any{}
			if kind == "2" {
				switch page {
				case "1":
					require(t, q.Get("end_id") == "0", "wrong initial cursor")
					rows = []any{row("203", "2"), row("202", "4")}
				case "2":
					require(t, q.Get("end_id") == "202", "wrong next cursor")
					rows = []any{row("201", "3")}
				case "3":
					require(t, q.Get("end_id") == "201", "wrong final cursor")
				}
			}
			if kind != "2" && page == "1" {
				rows = []any{row(kind+"01", "2")}
			}
			respond(w, Object{"list": rows, "region_time_zone": 8})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	c.zzzPulls = c.binding + "/zzz-pulls"
	for i := 0; i < 2; i++ {
		last := 0
		snap, e := c.SyncZZZPulls(context.Background(), testSession(), role, store, func(n int) { require(t, n > last, "progress regressed"); last = n })
		noError(t, e)
		require(t, last == 6 && len(snap.IndividualPulls()) == 7, "older import lost or duplicate rows accumulated")
		require(t, snap.Updated == 1234 && text(snap.Index["total_gacha_count"]) == "999" && len(snap.Pools) == 1, "official statistics changed")
		require(t, snap.PullsUpdated > 0, "missing independent pull sync time")
		exported, e := snap.ExportUIGF()
		noError(t, e)
		parsed, e := ParseUIGF(exported, "123", role)
		noError(t, e)
		require(t, len(parsed.IndividualPulls()) == 7, "sync export incomplete")
		// A later official aggregate sync must retain raw records without counting them.
		merged, e := store.MergeSave(official)
		noError(t, e)
		require(t, len(merged.IndividualPulls()) == 7 && len(merged.Pools) == 1, "official sync changed raw records")
	}
	path, e := store.path("123", "zzz", role)
	noError(t, e)
	before, e := os.ReadFile(path)
	noError(t, e)
	fail = true
	_, e = c.SyncZZZPulls(context.Background(), testSession(), role, store, nil)
	require(t, e != nil, "failed page accepted")
	after, e := os.ReadFile(path)
	noError(t, e)
	require(t, string(before) == string(after), "failed sync partially saved")
	require(t, totalRequests > 10, "pagination not exercised")
}
