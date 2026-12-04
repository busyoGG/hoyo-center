package launch

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Stamp struct {
	UTC  int64 `json:"utc"`
	Mono int64 `json:"mono"`
	Boot int64 `json:"boot"`
}
type Segment struct {
	Day           string
	Start         int64
	End           int64
	DurationMS    int64
	OffsetSeconds int
}
type Record struct {
	ID         string
	Profile    string
	Start      int64
	End        int64
	DurationMS int64
	Status     string
	Partial    bool
	Active     bool
	Segments   []Segment
}
type Summary struct {
	TotalMS int64
	Days    map[string]int64
	Records []Record
}
type History struct{ Path string }

func (m *Manager) Playtime(code string) (Summary, error) {
	if e := validGame(code); e != nil {
		return Summary{}, e
	}
	return (History{filepath.Join(m.paths.State, "playtime.sqlite3")}).Summary(code)
}

var schema = []string{"PRAGMA journal_mode=WAL", `CREATE TABLE IF NOT EXISTS sessions(id TEXT PRIMARY KEY, game TEXT NOT NULL, profile TEXT NOT NULL, started INTEGER NOT NULL, ended INTEGER NOT NULL, duration INTEGER NOT NULL DEFAULT 0, status TEXT NOT NULL DEFAULT 'running', partial INTEGER NOT NULL, pid INTEGER NOT NULL, identity TEXT NOT NULL, boot TEXT NOT NULL, mono INTEGER NOT NULL, paused INTEGER NOT NULL DEFAULT 0)`, `CREATE TABLE IF NOT EXISTS segments(session TEXT NOT NULL, day TEXT NOT NULL, started INTEGER NOT NULL, ended INTEGER NOT NULL, duration INTEGER NOT NULL, offset_seconds INTEGER NOT NULL)`, `CREATE INDEX IF NOT EXISTS history_game ON sessions(game)`, `CREATE INDEX IF NOT EXISTS history_session ON segments(session)`}

func (h History) connect() (*database, error) {
	if e := privateDir(filepath.Dir(h.Path)); e != nil {
		return nil, e
	}
	db, e := openDB(h.Path, false)
	if e != nil {
		return nil, e
	}
	for _, sql := range schema {
		if e = db.exec(sql); e != nil {
			db.close()
			return nil, e
		}
	}
	_ = os.Chmod(h.Path, 0600)
	return db, nil
}
func bootID() string { b, _ := os.ReadFile("/proc/sys/kernel/random/boot_id"); return string(b) }
func processIdentity(pid int) string {
	b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	s := string(b)
	i := strings.LastIndex(s, ") ")
	if i < 0 {
		return ""
	}
	f := strings.Fields(s[i+2:])
	if len(f) < 20 {
		return ""
	}
	return f[19]
}
func (h History) start(s Session, t Stamp, partial bool) error {
	db, e := h.connect()
	if e != nil {
		return e
	}
	defer db.close()
	return db.exec(`INSERT OR IGNORE INTO sessions(id,game,profile,started,ended,partial,pid,identity,boot,mono) VALUES(?,?,?,?,?,?,?,?,?,?)`, s.ID, s.Game, s.ProfileName, t.UTC, t.UTC, partial, os.Getpid(), processIdentity(os.Getpid()), bootID(), t.Mono)
}
func (h History) append(id string, from, to Stamp, partial bool) error {
	ms := max(int64(0), to.Mono-from.Mono)
	unstable := abs(to.UTC-from.UTC-ms) > 1500 || abs(to.Boot-from.Boot-ms) > 1000
	end := to.UTC
	if unstable {
		end = from.UTC + ms
	}
	db, e := h.connect()
	if e != nil {
		return e
	}
	defer db.close()
	if e = db.exec("BEGIN IMMEDIATE"); e != nil {
		return e
	}
	defer db.exec("ROLLBACK")
	if e = db.exec(`UPDATE sessions SET duration=duration+?,ended=?,mono=?,partial=partial OR ? WHERE id=? AND status='running' AND mono=?`, ms, to.UTC, to.Mono, partial || unstable, id, from.Mono); e != nil {
		return e
	}
	if db.changes() != 0 {
		for _, s := range SplitLocal(from.UTC, end, ms, time.Local) {
			if e = db.exec(`INSERT INTO segments VALUES(?,?,?,?,?,?)`, id, s.Day, s.Start, s.End, s.DurationMS, s.OffsetSeconds); e != nil {
				return e
			}
		}
	}
	return db.exec("COMMIT")
}
func (h History) finish(id, reason string, partial bool) error {
	db, e := h.connect()
	if e != nil {
		return e
	}
	defer db.close()
	return db.exec(`UPDATE sessions SET status=?,partial=partial OR ? WHERE id=? AND status='running'`, reason, partial, id)
}
func (h History) pause(id string, t Stamp, paused bool) error {
	db, e := h.connect()
	if e != nil {
		return e
	}
	defer db.close()
	return db.exec(`UPDATE sessions SET ended=?,mono=?,paused=? WHERE id=? AND status='running'`, t.UTC, t.Mono, paused, id)
}
func number(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }
func (h History) Summary(game string) (Summary, error) {
	out := Summary{Days: map[string]int64{}, Records: []Record{}}
	db, e := h.connect()
	if e != nil {
		return out, e
	}
	defer db.close()
	if e = db.exec("BEGIN DEFERRED"); e != nil {
		return out, e
	}
	defer db.exec("ROLLBACK")
	rows, e := db.query(`SELECT id,profile,started,ended,duration,status,partial,pid,identity,boot,mono,paused FROM sessions WHERE game=? ORDER BY started DESC`, game)
	if e != nil {
		return out, e
	}
	now := clockStamp()
	orphans := []string{}
	for _, row := range rows {
		r := Record{ID: row[0], Profile: row[1], Start: number(row[2]), End: number(row[3]), DurationMS: number(row[4]), Status: row[5], Partial: number(row[6]) != 0, Active: row[5] == "running", Segments: []Segment{}}
		if r.Active && (row[9] != bootID() || row[8] == "" || row[8] != processIdentity(int(number(row[7])))) {
			r.Status = "incomplete"
			r.Partial = true
			r.Active = false
			orphans = append(orphans, r.ID)
		}
		segs, e := db.query(`SELECT day,started,ended,duration,offset_seconds FROM segments WHERE session=? ORDER BY started`, r.ID)
		if e != nil {
			return out, e
		}
		for _, s := range segs {
			r.Segments = append(r.Segments, Segment{s[0], number(s[1]), number(s[2]), number(s[3]), int(number(s[4]))})
		}
		if r.Active && number(row[11]) == 0 {
			delta := min(max(now.Mono-number(row[10]), 0), 15000)
			r.Partial = r.Partial || abs(now.UTC-r.End-delta) > 1500
			r.Segments = append(r.Segments, SplitLocal(r.End, r.End+delta, delta, time.Local)...)
			r.DurationMS += delta
			r.End = now.UTC
		}
		for _, s := range r.Segments {
			out.Days[s.Day] += s.DurationMS
		}
		out.TotalMS += r.DurationMS
		out.Records = append(out.Records, r)
	}
	if e = db.exec("COMMIT"); e != nil {
		return out, e
	}
	for _, id := range orphans {
		if e = db.exec(`UPDATE sessions SET status='incomplete',partial=1 WHERE id=? AND status='running'`, id); e != nil {
			return out, e
		}
	}
	return out, nil
}
func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// SplitLocal uses real calendar boundaries, including DST and skipped midnights.
func SplitLocal(start, end, duration int64, loc *time.Location) []Segment {
	out := []Segment{}
	allocated := int64(0)
	for cursor := start; cursor < end; {
		local := time.UnixMilli(cursor).In(loc)
		day := local.Format("2006-01-02")
		y, m, d := local.Date()
		boundary := time.Date(y, m, d+1, 0, 0, 0, 0, loc).UnixMilli()
		if boundary <= cursor || time.UnixMilli(boundary).In(loc).Format("2006-01-02") <= day {
			lo, hi := cursor+1, cursor+48*3600000
			for lo < hi {
				mid := lo + (hi-lo)/2
				if time.UnixMilli(mid).In(loc).Format("2006-01-02") <= day {
					lo = mid + 1
				} else {
					hi = mid
				}
			}
			boundary = lo
		}
		stop := min(end, boundary)
		ms := duration - allocated
		if stop != end {
			ms = int64(float64(stop-cursor) * float64(duration) / float64(end-start))
		}
		_, offset := local.Zone()
		out = append(out, Segment{day, cursor, stop, ms, offset})
		allocated += ms
		cursor = stop
	}
	return out
}
func FormatTime(ms int64) string {
	if ms <= 0 {
		return "0 小时 0 分钟"
	}
	if ms < 60000 {
		return "不足 1 分钟"
	}
	return fmt.Sprintf("%d 小时 %d 分钟", ms/3600000, ms/60000%60)
}
func DateLabel(ms int64, offset int) string {
	return time.UnixMilli(ms).In(time.FixedZone("", offset)).Format("01-02 15:04:05 -07:00")
}
func Today() time.Time {
	t := time.Now()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}
func MonthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
}
func ShiftMonth(t time.Time, n int) time.Time { return MonthStart(t).AddDate(0, n, 0) }
func MonthDays(t time.Time) []*time.Time {
	first := MonthStart(t)
	days := make([]*time.Time, (int(first.Weekday())+6)%7)
	for d := first; d.Before(ShiftMonth(first, 1)); d = d.AddDate(0, 0, 1) {
		v := d
		days = append(days, &v)
	}
	for len(days)%7 != 0 {
		days = append(days, nil)
	}
	return days
}
func MonthLabel(t time.Time) string { return t.Format("2006 年 01 月") }
func MonthKey(t time.Time) string   { return t.Format("2006-01") }

type recording struct {
	history                        History
	session                        Session
	checkpoint, last               *Stamp
	partial, failed, ended, paused bool
}

func newRecording(s Session, snap Snapshot, dir string) *recording {
	return &recording{history: History{filepath.Join(filepath.Dir(filepath.Dir(dir)), "playtime.sqlite3")}, session: s, partial: snap.Profile.Method.Kind == "script"}
}
func (r *recording) report(e error) {
	if e != nil {
		fmt.Fprintln(os.Stderr, "游玩统计不可用：", e)
		r.failed = true
	}
}
func (r *recording) tick(dir string, force bool, t Stamp) {
	if r.ended || r.paused {
		return
	}
	if r.checkpoint == nil {
		var start Stamp
		if readJSON(filepath.Join(dir, "game-started.json"), &start) != nil {
			return
		}
		r.report(r.history.start(r.session, start, r.partial))
		r.checkpoint = &start
		v := start
		r.last = &v
	}
	if t.Mono < r.checkpoint.Mono {
		return
	}
	gap := (t.Boot - r.last.Boot) - (t.Mono - r.last.Mono)
	if abs(gap) > 1000 {
		r.partial = true
	}
	r.last = &t
	if force || t.Mono-r.checkpoint.Mono >= 15000 || abs(gap) > 1000 {
		r.report(r.history.append(r.session.ID, *r.checkpoint, t, r.partial || r.failed))
		r.checkpoint = &t
	}
}
func (r *recording) suspend(dir string, sleeping bool, t Stamp) {
	if r.ended || (r.checkpoint != nil && t.Mono < r.checkpoint.Mono) {
		return
	}
	if r.checkpoint == nil {
		r.tick(dir, false, t)
	}
	if r.checkpoint != nil && t.Mono < r.checkpoint.Mono {
		return
	}
	if sleeping && r.checkpoint != nil {
		r.report(r.history.append(r.session.ID, *r.checkpoint, t, r.partial || r.failed))
	}
	r.paused = sleeping
	if r.checkpoint != nil {
		r.checkpoint = &t
		r.last = &t
		r.report(r.history.pause(r.session.ID, t, sleeping))
	}
}
func (r *recording) finish(dir, reason string, incomplete bool) {
	if r.ended {
		return
	}
	if incomplete {
		r.partial = true
	} else {
		r.tick(dir, true, clockStamp())
	}
	if r.checkpoint != nil {
		r.report(r.history.finish(r.session.ID, reason, r.partial || r.failed))
	}
	r.ended = true
}

type sleepEvent struct {
	sleeping bool
	stamp    Stamp
}

func scanSleep(ctx context.Context, reader io.Reader, ch chan<- sleepEvent) {
	s := bufio.NewScanner(reader)
	for s.Scan() {
		l := strings.TrimSpace(s.Text())
		if l == "boolean true" || l == "boolean false" {
			select {
			case ch <- sleepEvent{l == "boolean true", clockStamp()}:
			case <-ctx.Done():
				return
			}
		}
	}
}
