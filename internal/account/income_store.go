package account

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

type IncomeStore struct{ Root string }

func (s *SnapshotStore) Incomes() IncomeStore { return IncomeStore{Root: s.root} }
func (s IncomeStore) path(aid string, r Role, month string) (string, error) {
	if s.Root == "" || !digits.MatchString(aid) || !validRole(r) || (r.GameBiz != "hk4e_cn" && r.GameBiz != "hkrpg_cn") {
		return "", ErrRoleMismatch
	}
	if _, e := time.Parse("2006-01", month); e != nil {
		return "", ErrSnapshot
	}
	return filepath.Join(s.Root, "accounts", aid, "income", r.GameBiz, r.Region+"-"+r.GameUID, month+".json"), nil
}
func validIncome(v *IncomeSnapshot, aid string, r Role, month string) bool {
	if v == nil || v.Version != 1 || v.AccountID != aid || !sameRole(v.Role, r) || v.Month != month || v.Queried <= 0 || len(v.Amounts) == 0 || len(v.Amounts) > 2 {
		return false
	}
	seen := map[string]bool{}
	for _, m := range v.Available {
		if _, e := time.Parse("2006-01", m); e != nil {
			return false
		}
	}
	for _, a := range v.Amounts {
		if a.Amount < 0 || a.Name == "" || seen[a.Key] {
			return false
		}
		seen[a.Key] = true
		if r.GameBiz == "hk4e_cn" && a.Key != "primogems" && a.Key != "mora" || r.GameBiz == "hkrpg_cn" && a.Key != "hcoin" && a.Key != "rails_pass" {
			return false
		}
		for _, c := range a.Categories {
			if c.Name == "" || c.Amount < 0 {
				return false
			}
		}
	}
	return true
}
func (s IncomeStore) Save(v *IncomeSnapshot) error {
	if v == nil || !validIncome(v, v.AccountID, v.Role, v.Month) {
		return ErrSnapshot
	}
	p, e := s.path(v.AccountID, v.Role, v.Month)
	if e != nil {
		return e
	}
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(p), ".income-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), p)
}
func (s IncomeStore) Load(aid string, r Role, month string) (*IncomeSnapshot, error) {
	p, e := s.path(aid, r, month)
	if e != nil {
		return nil, e
	}
	info, e := os.Lstat(p)
	if errors.Is(e, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if e != nil {
		return nil, e
	}
	if !info.Mode().IsRegular() || info.Size() > 1024*1024 {
		return nil, ErrSnapshot
	}
	b, e := os.ReadFile(p)
	if e != nil {
		return nil, e
	}
	var v IncomeSnapshot
	if decode(b, &v) != nil || !validIncome(&v, aid, r, month) {
		return nil, ErrSnapshot
	}
	return &v, nil
}
