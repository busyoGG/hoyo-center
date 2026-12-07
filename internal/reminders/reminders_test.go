package reminders

import (
	"github.com/busyoGG/hoyo-center/internal/account"
	"path/filepath"
	"testing"
	"time"
)

func pointer(n int64) *int64 { return &n }
func TestBuildAndIsolation(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.Local)
	r := account.Role{GameBiz: "hkrpg_cn", Region: "cn", GameUID: "100"}
	calendar := &account.Chronicle{AccountID: "a", Role: r, Section: "calendar", Updated: now.Unix(), Items: []account.CalendarItem{
		{ID: "1", Kind: "event", Title: "较晚活动", End: now.Add(2 * time.Hour).Unix()},
		{ID: "2", Kind: "banner", Title: "卡池", End: now.Add(time.Hour).Unix()},
		{ID: "3", Kind: "challenge", Title: "挑战", End: now.Add(3 * time.Hour).Unix()},
		{ID: "4", Kind: "event", Title: "已结束", End: now.Add(-time.Minute).Unix()},
		{ID: "5", Kind: "event", Title: "未开始", Start: now.Add(time.Hour).Unix(), End: now.Add(5 * time.Hour).Unix()},
		{ID: "6", Kind: "event", Title: "未知截止"},
	}}
	notes := &account.Chronicle{AccountID: "a", Role: r, Section: "notes", Updated: now.Unix(), Notes: []account.NoteEntry{{Label: "开拓力", Value: "290 / 300", Current: pointer(290), Max: pointer(300), RecoverySeconds: pointer(600)}, {Label: "每日训练", Value: "0 / 500"}}}
	items := Build("hkrpg", "a", r, calendar, notes, now)
	if len(items) != 4 || items[0].Kind != "note" || items[1].Title != "卡池" {
		t.Fatal(items)
	}
	if len(Build("hkrpg", "other", r, calendar, notes, now)) != 0 {
		t.Fatal("account leak")
	}
	r.GameUID = "other"
	if len(Build("hkrpg", "a", r, calendar, notes, now)) != 0 {
		t.Fatal("role leak")
	}
}
func TestDueQuietStaleDedupAndPersistence(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.Local)
	s := Defaults()
	it := Item{ID: "one", Kind: "event", End: now.Add(time.Hour).Unix()}
	if s.Due(it, now) {
		t.Fatal("notifications must default off")
	}
	s.Desktop = true
	if !s.Due(it, now) {
		t.Fatal("due event not scheduled")
	}
	s.Events = false
	if s.Due(it, now) {
		t.Fatal("disabled category")
	}
	s.Events = true
	it.Stale = true
	if s.Due(it, now) {
		t.Fatal("stale snapshot notified")
	}
	it.Stale = false
	s.Sent[it.ID] = now.Unix()
	if s.Due(it, now) {
		t.Fatal("duplicate")
	}
	path := filepath.Join(t.TempDir(), "config", "reminders.json")
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(path)
	if err != nil || reloaded.Due(it, now) {
		t.Fatal("sent history not persisted", err)
	}
	for _, hour := range []int{22, 23, 0, 7} {
		if !s.InQuiet(time.Date(2026, 12, 7, hour, 0, 0, 0, time.Local)) {
			t.Fatal(hour)
		}
	}
	for _, hour := range []int{8, 12, 21} {
		if s.InQuiet(time.Date(2026, 12, 7, hour, 0, 0, 0, time.Local)) {
			t.Fatal(hour)
		}
	}
	s.QuietStart = 9
	s.QuietEnd = 17
	if !s.InQuiet(now) {
		t.Fatal("daytime quiet")
	}
}
func TestFreshnessAndNoInferredCompletion(t *testing.T) {
	now := time.Now()
	r := account.Role{GameBiz: "hk4e_cn", Region: "cn", GameUID: "1"}
	snap := &account.Chronicle{AccountID: "a", Role: r, Section: "notes", Updated: now.Add(-16 * time.Minute).Unix(), Notes: []account.NoteEntry{{Label: "树脂", RecoverySeconds: pointer(20 * 60)}}}
	items := Build("hk4e", "a", r, nil, snap, now)
	if len(items) != 1 || !items[0].Stale {
		t.Fatal(items)
	}
	snap.Updated = now.Add(-21 * time.Minute).Unix()
	if len(Build("hk4e", "a", r, nil, snap, now)) != 0 {
		t.Fatal("expired estimate treated as completion")
	}
	snap.Updated = now.Unix()
	snap.Notes[0].Current = pointer(200)
	snap.Notes[0].Max = pointer(200)
	if len(Build("hk4e", "a", r, nil, snap, now)) != 0 {
		t.Fatal("full energy creates false schedule")
	}
}
