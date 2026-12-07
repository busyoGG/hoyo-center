package account

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIncomeParsingAndIsolation(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	r := Role{GameBiz: "hk4e_cn", GameUID: "100000001", Region: "cn_gf01"}
	d := Object{"data_month": 12, "optional_month": []any{10, 11, 12}, "month_data": Object{"current_primogems": 0, "group_by": []any{Object{"action": "每日活跃", "num": 0}}}}
	v, e := parseIncome("123", r, "2026-12", d, now)
	noError(t, e)
	require(t, len(v.Amounts) == 1 && v.Amounts[0].Amount == 0, "missing mora became zero")
	require(t, len(v.Available) == 3, "months")
	store := IncomeStore{Root: t.TempDir()}
	noError(t, store.Save(v))
	got, e := store.Load("123", r, "2026-12")
	noError(t, e)
	require(t, got.Amounts[0].Amount == 0, "zero lost")
	_, e = store.Load("124", r, "2026-12")
	require(t, e == ErrNotFound, "account isolated")
	r.GameUID = "200000001"
	_, e = store.Load("123", r, "2026-12")
	require(t, e == ErrNotFound, "role isolated")
	_, e = store.Load("123", r, "../../x")
	require(t, e != nil, "traversal")
	d["data_month"] = 11
	_, e = parseIncome("123", r, "2026-12", d, now)
	require(t, e != nil, "month mismatch accepted")
	m, e := incomeMonth("12", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	noError(t, e)
	require(t, m == "2026-12", "year rollover")
}
func TestIncomeOfficialShapeAcceptance(t *testing.T) {
	if os.Getenv("HOYO_INCOME_SCHEMA_CHECK") != "1" {
		t.Skip("local redacted shape")
	}
	for _, biz := range []string{"hk4e_cn", "hkrpg_cn"} {
		b, e := os.ReadFile("/tmp/hoyo-income-" + biz + "-redacted.json")
		noError(t, e)
		d := Object{}
		noError(t, decode(b, &d))
		r := Role{GameBiz: biz, GameUID: "100000001", Region: "cn_gf01"}
		now := time.Now().In(time.FixedZone("CN", 8*3600))
		v, e := parseIncome("123", r, now.Format("2006-01"), d, now)
		noError(t, e)
		require(t, len(v.Amounts) == 2 && len(v.Amounts[0].Categories) > 0, "shape")
		store := IncomeStore{Root: t.TempDir()}
		noError(t, store.Save(v))
		_, e = store.Load("123", r, v.Month)
		noError(t, e)
		b, _ = json.Marshal(v)
		require(t, !strings.Contains(string(b), "cookie"), "sensitive field")
		path, _ := store.path("123", r, v.Month)
		info, _ := os.Stat(filepath.Clean(path))
		require(t, info.Mode().Perm() == 0600, "permissions")
	}
}
