package reminders

import (
	"github.com/busyoGG/hoyo-center/internal/account"
	"testing"
	"time"
)

func TestHonkaiNoteAndChallengeReminders(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.Local)
	r := account.Role{GameBiz: "bh3_cn", GameUID: "100", Region: "ios01"}
	notes := &account.Chronicle{AccountID: "101", Role: r, Section: "notes", Updated: now.Unix(), Notes: []account.NoteEntry{{Label: "体力", Value: "100 / 240", Current: pointer(100), Max: pointer(240), RecoverySeconds: pointer(600)}, {Label: "超弦空间", Deadline: now.Add(time.Hour).Unix()}}}
	items := Build("bh3", "101", r, nil, notes, now)
	if len(items) != 2 || items[0].Kind != "note" || items[1].Kind != "challenge" {
		t.Fatal(items)
	}
	settings := Defaults()
	settings.Desktop = true
	settings.Quiet = false
	if !settings.Due(items[1], now) {
		t.Fatal("official challenge deadline not eligible")
	}
	notes.Updated = now.Add(-16 * time.Minute).Unix()
	items = Build("bh3", "101", r, nil, notes, now)
	for _, it := range items {
		if settings.Due(it, now) {
			t.Fatal("stale new-game note notified")
		}
	}
	wrong := r
	wrong.GameUID = "101"
	if len(Build("bh3", "101", wrong, nil, notes, now)) != 0 {
		t.Fatal("new-game role leak")
	}
	if len(Build("hyg", "101", account.Role{GameBiz: "hyg_cn", GameUID: "200", Region: "cn"}, nil, nil, now)) != 0 {
		t.Fatal("invented resident deadline")
	}
}
