package account

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenshinSyncPaginationMergeAndFailure(t *testing.T) {
	wrong, fail, newer := false, false, false
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/binding/api/getUserGameRolesByStoken":
			respond(w, roleData("hk4e_cn"))
		case "/binding/api/genAuthKey":
			respond(w, Object{"authkey": "ephemeral+secret", "authkey_ver": 1, "sign_type": 2})
		case "/genshin":
			q := r.URL.Query()
			require(t, q.Get("authkey") == "ephemeral+secret", "authkey encoding")
			if fail {
				http.Error(w, "do not persist ephemeral+secret", 500)
				return
			}
			if q.Get("gacha_type") != "301" {
				respond(w, Object{"list": []any{}})
				return
			}
			if newer {
				rows := []any{}
				if q.Get("page") == "1" {
					rows = append(rows, Object{"id": "90071992547409931236", "uid": "100", "gacha_type": "301", "rank_type": "4", "name": "新增角色"})
				}
				respond(w, Object{"list": rows})
				return
			}
			uid := "100"
			if wrong {
				uid = "999"
			}
			id := "90071992547409931235"
			kind := "400"
			if q.Get("page") == "2" {
				require(t, q.Get("end_id") == id, "pagination cursor")
				id = "90071992547409931234"
				kind = "301"
			} else if q.Get("page") != "1" {
				respond(w, Object{"list": []any{}})
				return
			}
			respond(w, Object{"list": []any{Object{"id": id, "uid": uid, "gacha_type": kind, "rank_type": "5", "name": "离线角色", "time": "2026-12-04 14:00:00", "authkey": "must-not-persist"}}})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	root := t.TempDir()
	store := NewSnapshotStore(root)
	ctx := context.Background()
	snap, err := c.SyncGenshin(ctx, testSession(), testRole("hk4e_cn"), store)
	noError(t, err)
	require(t, len(snap.GenshinPools) == 5 && len(snap.GenshinPools[0].Records) == 2, "all pools or pages missing")
	require(t, text(snap.GenshinPools[0].Records[0]["id"]) == "90071992547409931234", "record IDs lost precision or sort")
	snap, err = c.SyncGenshin(ctx, testSession(), testRole("hk4e_cn"), store)
	noError(t, err)
	require(t, len(snap.GenshinPools[0].Records) == 2, "repeat sync duplicated records")
	path := filepath.Join(root, "accounts", "123", "genshin", "prod_gf_cn-100.json")
	before, err := os.ReadFile(path)
	noError(t, err)
	require(t, !strings.Contains(string(before), "authkey") && !strings.Contains(string(before), "secret"), "credential reached disk")
	fail = true
	_, err = c.SyncGenshin(ctx, testSession(), testRole("hk4e_cn"), store)
	require(t, err != nil, "failed page accepted")
	after, _ := os.ReadFile(path)
	require(t, string(before) == string(after), "failed sync replaced history")
	fail = false
	wrong = true
	_, err = c.SyncGenshin(ctx, testSession(), testRole("hk4e_cn"), store)
	require(t, errors.Is(err, ErrRoleMismatch), "wrong UID accepted")
	wrong = false
	newer = true
	merged, mergeErr := c.SyncGenshin(ctx, testSession(), testRole("hk4e_cn"), store)
	noError(t, mergeErr)
	require(t, len(merged.GenshinPools[0].Records) == 3, "new sync erased older records")
	loaded, err := store.Load("123", "genshin", testRole("hk4e_cn"))
	noError(t, err)
	require(t, len(loaded.GenshinPools[0].Records) == 3, "saved pulls not readable")
}
