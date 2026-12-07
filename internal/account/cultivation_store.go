package account

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type CultivationStore struct{ Root string }

func (s *SnapshotStore) Cultivations() CultivationStore { return CultivationStore{Root: s.root} }
func (s CultivationStore) path(aid string, r Role) (string, error) {
	if s.Root == "" || !digits.MatchString(aid) || !validRole(r) || !CultivationSupported(r.GameBiz) {
		return "", ErrRoleMismatch
	}
	return filepath.Join(s.Root, "cultivation", aid, r.GameBiz, r.Region+"-"+r.GameUID+".json"), nil
}
func validCultivationBook(b *CultivationBook) bool {
	if b == nil || b.Version != 1 || !digits.MatchString(b.AccountID) || !validRole(b.Role) || !CultivationSupported(b.Role.GameBiz) || len(b.Plans) > 250 {
		return false
	}
	seen := map[string]bool{}
	for _, p := range b.Plans {
		if seen[p.Source.CharacterID] || validateCultivationTarget(p.Source, p.Target) != nil || p.Calculated <= 0 || len(p.Materials) > 500 {
			return false
		}
		seen[p.Source.CharacterID] = true
		ids := map[string]bool{}
		for _, m := range p.Materials {
			if !digits.MatchString(m.ID) || ids[m.ID] || m.Name == "" || m.Required < 0 || m.Required > 1<<60 || m.Owned != nil && *m.Owned < 0 || b.Role.GameBiz == "hk4e_cn" && m.Owned != nil {
				return false
			}
			ids[m.ID] = true
		}
	}
	return true
}
func (s CultivationStore) Save(b *CultivationBook) error {
	if !validCultivationBook(b) {
		return ErrSnapshot
	}
	p, e := s.path(b.AccountID, b.Role)
	if e != nil {
		return e
	}
	data, e := json.Marshal(b)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(p), ".cultivation-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(data); e != nil {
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
func (s CultivationStore) Load(aid string, r Role) (*CultivationBook, error) {
	p, e := s.path(aid, r)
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
	if !info.Mode().IsRegular() || info.Size() > 8*1024*1024 {
		return nil, ErrSnapshot
	}
	data, e := os.ReadFile(p)
	if e != nil {
		return nil, e
	}
	var b CultivationBook
	if decode(data, &b) != nil || !validCultivationBook(&b) || b.AccountID != aid || !sameRole(b.Role, r) {
		return nil, ErrSnapshot
	}
	return &b, nil
}
func ValidateCultivationBackup(path string, data []byte) error {
	parts := strings.Split(path, "/")
	if len(parts) != 5 || parts[0] != "state" || parts[1] != "cultivation" {
		return ErrSnapshot
	}
	var b CultivationBook
	if decode(data, &b) != nil || !validCultivationBook(&b) || b.AccountID != parts[2] || b.Role.GameBiz != parts[3] || parts[4] != b.Role.Region+"-"+b.Role.GameUID+".json" {
		return ErrSnapshot
	}
	return nil
}

// Aggregate sums requirements, but never sums account inventory once per plan.
func AggregateCultivation(plans []CultivationPlan) ([]CultivationMaterial, error) {
	out := []CultivationMaterial{}
	index := map[string]int{}
	for _, p := range plans {
		for _, m := range p.Materials {
			if m.Required < 0 {
				return nil, ErrSnapshot
			}
			if i, ok := index[m.ID]; ok {
				if m.Required > 1<<60-out[i].Required {
					return nil, fmt.Errorf("材料需求超出范围")
				}
				out[i].Required += m.Required
				out[i].Owned = nil
			} else {
				index[m.ID] = len(out)
				m.Owned = nil
				out = append(out, m)
			}
		}
	}
	return out, nil
}
