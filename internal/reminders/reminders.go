// Package reminders derives local reminders from official read-only snapshots.
package reminders

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
)

type Settings struct {
	Desktop    bool
	Events     bool
	Banners    bool
	Challenges bool
	Notes      bool
	Broadcasts bool
	LeadHours  int
	Quiet      bool
	QuietStart int
	QuietEnd   int
	Sent       map[string]int64
}

func Defaults() Settings {
	return Settings{Events: true, Banners: true, Challenges: true, Notes: true, Broadcasts: true, LeadHours: 24, Quiet: true, QuietStart: 22, QuietEnd: 8, Sent: map[string]int64{}}
}
func Load(path string) (Settings, error) {
	s := Defaults()
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return s, nil
	}
	if e != nil {
		return s, e
	}
	if e = json.Unmarshal(b, &s); e != nil {
		return Defaults(), e
	}
	if s.LeadHours != 1 && s.LeadHours != 6 && s.LeadHours != 24 && s.LeadHours != 72 {
		s.LeadHours = 24
	}
	if s.QuietStart < 0 || s.QuietStart > 23 {
		s.QuietStart = 22
	}
	if s.QuietEnd < 0 || s.QuietEnd > 23 {
		s.QuietEnd = 8
	}
	if s.Sent == nil {
		s.Sent = map[string]int64{}
	}
	return s, nil
}
func Save(path string, s Settings) error {
	b, e := json.MarshalIndent(s, "", "  ")
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".reminders-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func (s Settings) InQuiet(now time.Time) bool {
	if !s.Quiet {
		return false
	}
	h := now.Hour()
	if s.QuietStart == s.QuietEnd {
		return true
	}
	if s.QuietStart < s.QuietEnd {
		return h >= s.QuietStart && h < s.QuietEnd
	}
	return h >= s.QuietStart || h < s.QuietEnd
}
func (s Settings) Enabled(kind string) bool {
	switch kind {
	case "broadcast":
		return s.Broadcasts
	case "banner":
		return s.Banners
	case "event":
		return s.Events
	case "challenge":
		return s.Challenges
	case "note":
		return s.Notes
	}
	return false
}

type Item struct {
	ID, Code, Kind, Title, Detail string
	End, Updated                  int64
	Stale                         bool
}

func key(parts ...any) string {
	sum := sha256.Sum256([]byte(fmt.Sprint(parts...)))
	return hex.EncodeToString(sum[:])
}
func valid(snap *account.Chronicle, aid string, r account.Role, section string) bool {
	return snap != nil && snap.AccountID == aid && aid != "" && snap.Role.GameUID == r.GameUID && snap.Role.Region == r.Region && snap.Role.GameBiz == r.GameBiz && snap.Section == section
}
func stale(updated int64, now time.Time, age time.Duration) bool {
	return updated <= 0 || updated > now.Unix()+60 || now.Unix()-updated > int64(age.Seconds())
}

// Build rejects snapshots belonging to any other account or role. Predictions
// remain estimates: no extrapolated inventory or inferred reward claims.
func Build(code, aid string, r account.Role, calendar, notes *account.Chronicle, now time.Time) []Item {
	out := []Item{}
	seen := map[string]bool{}
	if valid(calendar, aid, r, "calendar") {
		for _, it := range calendar.Items {
			if it.End <= now.Unix() || (it.Start > 0 && it.Start > now.Unix()) {
				continue
			}
			if it.Kind != "banner" && it.Kind != "event" && it.Kind != "challenge" {
				continue
			}
			id := key(aid, "/", r.GameBiz, "/", r.Region, "/", r.GameUID, "/", it.Kind, "/", it.ID, "/", it.Title, "/", it.End)
			if seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, Item{ID: id, Code: code, Kind: it.Kind, Title: it.Title, Detail: "官方日历截止时间", End: it.End, Updated: calendar.Updated, Stale: stale(calendar.Updated, now, 24*time.Hour)})
		}
	}
	if valid(notes, aid, r, "notes") {
		for _, it := range notes.Notes {
			if it.Deadline > now.Unix() {
				id := key(aid, "/", r.GameBiz, "/", r.Region, "/", r.GameUID, "/challenge/", it.Label, "/", it.Deadline)
				out = append(out, Item{ID: id, Code: code, Kind: "challenge", Title: it.Label + "本期截止", Detail: "官方便笺截止时间 · " + it.Value, End: it.Deadline, Updated: notes.Updated, Stale: stale(notes.Updated, now, 15*time.Minute)})
			}
			if it.RecoverySeconds == nil || *it.RecoverySeconds <= 0 {
				continue
			}
			// Only counters with explicit official recovery times are eligible.
			if it.Current != nil && it.Max != nil && *it.Current >= *it.Max {
				continue
			}
			end := notes.Updated + *it.RecoverySeconds
			// Expired estimates cannot prove completion after spending energy in-game.
			if end <= now.Unix() {
				continue
			}
			id := key(aid, "/", r.GameBiz, "/", r.Region, "/", r.GameUID, "/note/", it.Label, "/", end/60)
			out = append(out, Item{ID: id, Code: code, Kind: "note", Title: it.Label + "预计完成", Detail: "官方便笺估算 · " + it.Value, End: end, Updated: notes.Updated, Stale: stale(notes.Updated, now, 15*time.Minute)})
		}
	}
	Sort(out)
	return out
}
func Sort(items []Item) {
	sort.SliceStable(items, func(i, j int) bool { return items[i].End < items[j].End })
}
func (s Settings) Due(it Item, now time.Time) bool {
	if !s.Desktop || s.InQuiet(now) || !s.Enabled(it.Kind) || it.Stale || it.End <= now.Unix() {
		return false
	}
	lead := int64(s.LeadHours) * 3600
	if it.Kind == "note" || it.Kind == "broadcast" {
		lead = 15 * 60
	}
	if it.End-now.Unix() > lead {
		return false
	}
	_, sent := s.Sent[it.ID]
	return !sent
}
