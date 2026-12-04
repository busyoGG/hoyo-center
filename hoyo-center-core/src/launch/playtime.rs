//! Independent playtime history. No game or Prefix writes.
#[cfg(test)]
#[path = "playtime_tests.rs"]
mod tests;
use super::{LaunchMethod, LaunchSession, LaunchSnapshot, store::state_dir};
use anyhow::Result;
use chrono::{Datelike, Duration, Local, NaiveDate, TimeZone};
use rusqlite::{Connection, params};
use serde::{Deserialize, Serialize};
use std::{
    path::{Path, PathBuf},
    time::Duration as StdDuration,
};

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Stamp {
    pub utc: i64,
    pub mono: i64,
    pub boot: i64,
}
impl Stamp {
    pub fn now() -> Self {
        fn clock(id: libc::clockid_t) -> i64 {
            let mut t = libc::timespec {
                tv_sec: 0,
                tv_nsec: 0,
            };
            unsafe { libc::clock_gettime(id, &mut t) };
            t.tv_sec * 1000 + t.tv_nsec / 1_000_000
        }
        Self {
            utc: chrono::Utc::now().timestamp_millis(),
            mono: clock(libc::CLOCK_MONOTONIC),
            boot: clock(libc::CLOCK_BOOTTIME),
        }
    }
}
fn boot_id() -> String {
    std::fs::read_to_string("/proc/sys/kernel/random/boot_id").unwrap_or_default()
}
fn process_identity(pid: u32) -> String {
    std::fs::read_to_string(format!("/proc/{pid}/stat"))
        .ok()
        .and_then(|s| {
            s.rsplit_once(") ")
                .map(|(_, tail)| tail.split_whitespace().nth(19).unwrap_or("").to_owned())
        })
        .unwrap_or_default()
}
#[derive(Clone)]
pub struct History {
    path: PathBuf,
}
#[derive(Clone, Debug, Default)]
pub struct Summary {
    pub total_ms: i64,
    pub days: std::collections::BTreeMap<String, i64>,
    pub records: Vec<Record>,
}
#[derive(Clone, Debug)]
pub struct Record {
    pub id: String,
    pub profile: String,
    pub start: i64,
    pub end: i64,
    pub duration_ms: i64,
    pub status: String,
    pub partial: bool,
    pub active: bool,
    pub segments: Vec<Segment>,
}
#[derive(Clone, Debug)]
pub struct Segment {
    pub day: String,
    pub start: i64,
    pub end: i64,
    pub duration_ms: i64,
    pub offset_seconds: i32,
}
impl Default for History {
    fn default() -> Self {
        Self::at(state_dir().join("playtime.sqlite3"))
    }
}
impl History {
    pub fn at(path: PathBuf) -> Self {
        Self { path }
    }
    fn connect(&self) -> Result<Connection> {
        if let Some(parent) = self.path.parent() {
            std::fs::create_dir_all(parent)?;
        }
        let db = Connection::open(&self.path)?;
        db.busy_timeout(StdDuration::from_secs(2))?;
        db.execute_batch("PRAGMA journal_mode=WAL;
CREATE TABLE IF NOT EXISTS sessions(id TEXT PRIMARY KEY, game TEXT NOT NULL, profile TEXT NOT NULL, started INTEGER NOT NULL, ended INTEGER NOT NULL, duration INTEGER NOT NULL DEFAULT 0, status TEXT NOT NULL DEFAULT 'running', partial INTEGER NOT NULL, pid INTEGER NOT NULL, identity TEXT NOT NULL, boot TEXT NOT NULL, mono INTEGER NOT NULL, paused INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS segments(session TEXT NOT NULL, day TEXT NOT NULL, started INTEGER NOT NULL, ended INTEGER NOT NULL, duration INTEGER NOT NULL, offset_seconds INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS history_game ON sessions(game);
CREATE INDEX IF NOT EXISTS history_session ON segments(session);")?;
        Ok(db)
    }
    fn start(&self, s: &LaunchSession, stamp: &Stamp, partial: bool) -> Result<()> {
        let pid = std::process::id();
        self.connect()?.execute("INSERT OR IGNORE INTO sessions(id,game,profile,started,ended,partial,pid,identity,boot,mono) VALUES(?,?,?,?,?,?,?,?,?,?)", params![s.id,s.game,s.profile_name,stamp.utc,stamp.utc,partial,pid,process_identity(pid),boot_id(),stamp.mono])?;
        Ok(())
    }
    fn append(&self, id: &str, from: &Stamp, to: &Stamp, partial: bool) -> Result<()> {
        let ms = (to.mono - from.mono).max(0);
        let unstable =
            (to.utc - from.utc - ms).abs() > 1500 || (to.boot - from.boot - ms).abs() > 1000;
        let end = if unstable { from.utc + ms } else { to.utc };
        let mut db = self.connect()?;
        let tx = db.transaction()?;
        // Only the owner writes; the monotonic checkpoint makes repeat flushes idempotent.
        let changed = tx.execute("UPDATE sessions SET duration=duration+?,ended=?,mono=?,partial=partial OR ? WHERE id=? AND status='running' AND mono=?",params![ms,to.utc,to.mono,partial || unstable,id,from.mono])?;
        if changed != 0 {
            for seg in split_local(from.utc, end, ms) {
                let offset = Local
                    .timestamp_millis_opt(seg.start)
                    .single()
                    .map(|t| t.offset().local_minus_utc())
                    .unwrap_or(0);
                tx.execute(
                    "INSERT INTO segments VALUES(?,?,?,?,?,?)",
                    params![id, seg.day, seg.start, seg.end, seg.duration_ms, offset],
                )?;
            }
        }
        tx.commit()?;
        Ok(())
    }
    fn finish(&self, id: &str, reason: &str, partial: bool) -> Result<()> {
        self.connect()?.execute(
            "UPDATE sessions SET status=?,partial=partial OR ? WHERE id=? AND status='running'",
            params![reason, partial, id],
        )?;
        Ok(())
    }
    pub fn summary(&self, game: &str) -> Result<Summary> {
        let db = self.connect()?;
        db.execute_batch("BEGIN DEFERRED")?;
        let mut orphaned = Vec::new();
        let mut query = db.prepare("SELECT id,profile,started,ended,duration,status,partial,pid,identity,boot,mono,paused FROM sessions WHERE game=? ORDER BY started DESC")?;
        let now = Stamp::now();
        let mut out = Summary::default();
        for row in query.query_map([game], |r| {
            Ok((
                r.get::<_, String>(0)?,
                r.get::<_, String>(1)?,
                r.get::<_, i64>(2)?,
                r.get::<_, i64>(3)?,
                r.get::<_, i64>(4)?,
                r.get::<_, String>(5)?,
                r.get::<_, bool>(6)?,
                r.get::<_, u32>(7)?,
                r.get::<_, String>(8)?,
                r.get::<_, String>(9)?,
                r.get::<_, i64>(10)?,
                r.get::<_, bool>(11)?,
            ))
        })? {
            let (
                id,
                profile,
                start,
                mut end,
                mut duration_ms,
                mut status,
                mut partial,
                pid,
                identity,
                boot,
                mono,
                paused,
            ) = row?;
            let mut active = status == "running";
            if active
                && (boot != boot_id() || identity.is_empty() || process_identity(pid) != identity)
            {
                status = "incomplete".into();
                partial = true;
                active = false;
                orphaned.push(id.clone());
            }
            let mut segq = db.prepare(
                "SELECT day,started,ended,duration,offset_seconds FROM segments WHERE session=? ORDER BY started",
            )?;
            let mut segments = segq
                .query_map([&id], |r| {
                    Ok(Segment {
                        day: r.get(0)?,
                        start: r.get(1)?,
                        end: r.get(2)?,
                        duration_ms: r.get(3)?,
                        offset_seconds: r.get(4)?,
                    })
                })?
                .collect::<rusqlite::Result<Vec<_>>>()?;
            // Live projection is read-only and bounded by the persistence interval.
            if active && !paused {
                let delta = (now.mono - mono).clamp(0, 15_000);
                let unstable = (now.utc - end - delta).abs() > 1500;
                partial |= unstable;
                segments.extend(split_local(end, end + delta, delta));
                duration_ms += delta;
                end = now.utc;
            }
            for seg in &segments {
                *out.days.entry(seg.day.clone()).or_default() += seg.duration_ms;
            }
            out.total_ms += duration_ms;
            out.records.push(Record {
                id,
                profile,
                start,
                end,
                duration_ms,
                status,
                partial,
                active,
                segments,
            });
        }
        drop(query);
        db.execute_batch("COMMIT")?;
        for id in orphaned {
            db.execute(
                "UPDATE sessions SET status='incomplete',partial=1 WHERE id=? AND status='running'",
                [id],
            )?;
        }
        Ok(out)
    }
}
// Split at real local calendar boundaries (not assumed 24-hour days).
fn split_local(start: i64, end: i64, duration: i64) -> Vec<Segment> {
    let mut out = vec![];
    let mut cursor = start;
    let mut allocated = 0;
    while cursor < end {
        let Some(local) = Local.timestamp_millis_opt(cursor).single() else {
            break;
        };
        let day = local.date_naive();
        let next = day.succ_opt().and_then(|d| {
            Local
                .from_local_datetime(&d.and_hms_opt(0, 0, 0)?)
                .earliest()
        });
        // Some zones skip midnight: find the next date using a bounded binary search.
        let boundary = next
            .map(|t| t.timestamp_millis())
            .filter(|t| *t > cursor)
            .unwrap_or_else(|| {
                let (mut lo, mut hi) = (cursor + 1, cursor + 48 * 3600 * 1000);
                while lo < hi {
                    let mid = lo + (hi - lo) / 2;
                    if Local
                        .timestamp_millis_opt(mid)
                        .single()
                        .is_some_and(|t| t.date_naive() <= day)
                    {
                        lo = mid + 1;
                    } else {
                        hi = mid;
                    }
                }
                lo
            });
        let stop = end.min(boundary);
        let ms = if stop == end {
            duration - allocated
        } else {
            ((stop - cursor) as i128 * duration as i128 / (end - start) as i128) as i64
        };
        out.push(Segment {
            day: day.to_string(),
            start: cursor,
            end: stop,
            duration_ms: ms,
            offset_seconds: local.offset().local_minus_utc(),
        });
        allocated += ms;
        cursor = stop;
    }
    out
}
pub fn today() -> NaiveDate {
    Local::now().date_naive()
}
pub fn month_start(date: NaiveDate) -> NaiveDate {
    NaiveDate::from_ymd_opt(date.year(), date.month(), 1).unwrap()
}
pub fn shift_month(date: NaiveDate, step: i32) -> NaiveDate {
    let n = date.year() * 12 + date.month0() as i32 + step;
    NaiveDate::from_ymd_opt(n.div_euclid(12), n.rem_euclid(12) as u32 + 1, 1).unwrap()
}
pub fn month_days(date: NaiveDate) -> Vec<Option<NaiveDate>> {
    let first = month_start(date);
    let next = shift_month(first, 1);
    let mut days = vec![None; first.weekday().num_days_from_monday() as usize];
    let mut d = first;
    while d < next {
        days.push(Some(d));
        d += Duration::days(1);
    }
    while !days.len().is_multiple_of(7) {
        days.push(None);
    }
    days
}
pub fn format_time(ms: i64) -> String {
    if ms <= 0 {
        "0 小时 0 分钟".into()
    } else if ms < 60_000 {
        "不足 1 分钟".into()
    } else {
        format!("{} 小时 {} 分钟", ms / 3_600_000, (ms / 60_000) % 60)
    }
}
pub fn date_label(ms: i64, offset: i32) -> String {
    chrono::FixedOffset::east_opt(offset)
        .unwrap_or_else(|| chrono::FixedOffset::east_opt(0).unwrap())
        .timestamp_millis_opt(ms)
        .single()
        .map(|d| d.format("%m-%d %H:%M:%S %:z").to_string())
        .unwrap_or_default()
}
pub fn day_number(date: NaiveDate) -> u32 {
    date.day()
}
pub fn month_label(date: NaiveDate) -> String {
    date.format("%Y 年 %m 月").to_string()
}
pub fn month_key(date: NaiveDate) -> String {
    date.format("%Y-%m").to_string()
}

pub struct Recording {
    history: History,
    session: LaunchSession,
    checkpoint: Option<Stamp>,
    last: Option<Stamp>,
    partial: bool,
    failed: bool,
    ended: bool,
    paused: bool,
}
impl Recording {
    pub fn new(session: &LaunchSession, snapshot: &LaunchSnapshot, dir: &Path) -> Self {
        Self {
            history: History::at(
                dir.parent()
                    .unwrap()
                    .parent()
                    .unwrap()
                    .join("playtime.sqlite3"),
            ),
            session: session.clone(),
            checkpoint: None,
            last: None,
            partial: matches!(snapshot.profile.method, LaunchMethod::Script { .. }),
            failed: false,
            ended: false,
            paused: false,
        }
    }
    fn report(&mut self, r: Result<()>) {
        if let Err(e) = r {
            eprintln!("游玩统计不可用：{e:#}");
            self.failed = true;
        }
    }
    pub fn tick(&mut self, dir: &Path, force: bool) {
        self.tick_at(dir, force, Stamp::now());
    }
    fn tick_at(&mut self, dir: &Path, force: bool, now: Stamp) {
        if self.ended || self.paused {
            return;
        }
        if self.checkpoint.is_none() {
            let Ok(bytes) = std::fs::read(dir.join("game-started.json")) else {
                return;
            };
            let Ok(start) = serde_json::from_slice::<Stamp>(&bytes) else {
                return;
            };
            let r = self.history.start(&self.session, &start, self.partial);
            self.report(r);
            self.checkpoint = Some(start.clone());
            self.last = Some(start);
        }
        if now.mono < self.checkpoint.as_ref().unwrap().mono {
            return;
        }
        let last = self.last.as_ref().unwrap();
        let gap = (now.boot - last.boot) - (now.mono - last.mono);
        // A missed suspend event still excludes suspended time, with explicit uncertainty.
        if gap.abs() > 1000 {
            self.partial = true;
        }
        self.last = Some(now.clone());
        let from = self.checkpoint.as_ref().unwrap();
        if force || now.mono - from.mono >= 15_000 || gap.abs() > 1000 {
            let r = self
                .history
                .append(&self.session.id, from, &now, self.partial || self.failed);
            self.report(r);
            self.checkpoint = Some(now);
        }
    }
    pub fn suspend(&mut self, dir: &Path, sleeping: bool, stamp: Stamp) {
        if self.ended
            || self
                .checkpoint
                .as_ref()
                .is_some_and(|p| stamp.mono < p.mono)
        {
            return;
        }
        if self.checkpoint.is_none() {
            self.tick_at(dir, false, stamp.clone());
        }
        if self
            .checkpoint
            .as_ref()
            .is_some_and(|p| stamp.mono < p.mono)
        {
            return;
        }
        if sleeping
            && let Some(from) = &self.checkpoint
            && stamp.mono >= from.mono
        {
            let r =
                self.history
                    .append(&self.session.id, from, &stamp, self.partial || self.failed);
            self.report(r);
        }
        self.paused = sleeping;
        if self.checkpoint.is_some() {
            self.checkpoint = Some(stamp.clone());
            self.last = Some(stamp.clone());
            let r = self.history.connect().and_then(|db| {
                db.execute(
                    "UPDATE sessions SET ended=?,mono=?,paused=? WHERE id=? AND status='running'",
                    params![stamp.utc, stamp.mono, sleeping, self.session.id],
                )?;
                Ok(())
            });
            self.report(r);
        }
    }
    pub fn finish(&mut self, dir: &Path, reason: &str, incomplete: bool) {
        if self.ended {
            return;
        }
        if incomplete {
            // Do not extrapolate an unobservable tail after losing the controller.
            self.partial = true;
        } else {
            self.tick(dir, true);
        }
        if self.checkpoint.is_some() {
            let r = self
                .history
                .finish(&self.session.id, reason, self.partial || self.failed);
            self.report(r);
        }
        self.ended = true;
    }
}
// Best-effort subscription; unavailable system logind never disables game launch.
pub async fn sleep_events() -> tokio::sync::mpsc::UnboundedReceiver<(bool, Stamp)> {
    let (tx, rx) = tokio::sync::mpsc::unbounded_channel();
    tokio::spawn(async move {
        use futures_util::StreamExt;
        let Ok(conn) = zbus::Connection::system().await else {
            return;
        };
        let Ok(proxy) = zbus::Proxy::new(
            &conn,
            "org.freedesktop.login1",
            "/org/freedesktop/login1",
            "org.freedesktop.login1.Manager",
        )
        .await
        else {
            return;
        };
        let Ok(mut signals) = proxy.receive_signal("PrepareForSleep").await else {
            return;
        };
        while let Some(msg) = signals.next().await {
            if let Ok((sleeping,)) = msg.body().deserialize::<(bool,)>()
                && tx.send((sleeping, Stamp::now())).is_err()
            {
                break;
            }
        }
    });
    rx
}
