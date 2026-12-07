package account

import (
	"encoding/json"
	"strings"
)

// ValidateHistoryBackup accepts only normalized account-scoped gacha snapshots.
func ValidateHistoryBackup(path string, b []byte) error {
	parts := strings.Split(path, "/")
	if len(parts) != 5 {
		return ErrSnapshot
	}
	var snap Snapshot
	if json.Unmarshal(b, &snap) != nil {
		return ErrSnapshot
	}
	game := parts[3]
	aid := parts[2]
	if game == "zzz" && snap.AccountID == "" && snap.Game == "" && snap.Kind == "" {
		snap.AccountID = aid
		snap.Game = game
		snap.Kind = ZZZStatistics
		if snap.Role.GameBiz == "" {
			snap.Role.GameBiz = "nap_cn"
		}
	}
	if snap.AccountID != aid || snap.Game != game || parts[4] != snap.Role.Region+"-"+snap.Role.GameUID+".json" {
		return ErrSnapshot
	}
	_, err := cleanSnapshot(&snap)
	return err
}

// WithSnapshotLock coordinates a local archival read with MergeSave.
func (s *SnapshotStore) WithSnapshotLock(fn func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn()
}
