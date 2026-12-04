use super::super::{LaunchProfile, LaunchState};
use super::*;
fn session(id: &str) -> LaunchSession {
    LaunchSession {
        id: id.into(),
        game: "nap".into(),
        profile_name: "测试方案".into(),
        state: LaunchState::Running,
        message: String::new(),
        control_unit: String::new(),
        game_unit: String::new(),
        pre_unit: String::new(),
        post_unit: String::new(),
        exit_reason: None,
        exit_code: None,
        created: 0,
        notify_launch: false,
    }
}
fn stamp(utc: i64, mono: i64) -> Stamp {
    Stamp {
        utc,
        mono,
        boot: mono,
    }
}
#[test]
fn persisted_intervals_survive_reopen_and_unknown_never_invents_time() -> Result<()> {
    let dir = tempfile::tempdir()?;
    let path = dir.path().join("playtime.sqlite3");
    let history = History::at(path.clone());
    let start = stamp(1_735_689_600_000, 10);
    history.start(&session("normal"), &start, false)?;
    let end = stamp(start.utc + 90_000, start.mono + 90_000);
    history.append("normal", &start, &end, false)?;
    history.append("normal", &start, &end, false)?; // repeated flush must not count twice
    history.finish("normal", "normal", false)?;
    let orphan = stamp(start.utc + 120_000, 100_000);
    history.start(&session("orphan"), &orphan, true)?;
    history.append(
        "orphan",
        &orphan,
        &stamp(orphan.utc + 30_000, 130_000),
        true,
    )?;
    history.connect()?.execute(
        "UPDATE sessions SET identity='missing-owner' WHERE id='orphan'",
        [],
    )?;
    let s = History::at(path).summary("nap")?;
    assert_eq!(s.total_ms, 120_000);
    assert_eq!(s.days.values().sum::<i64>(), 120_000);
    let orphan = s.records.iter().find(|r| r.id == "orphan").unwrap();
    assert!(!orphan.active && orphan.partial && orphan.status == "incomplete");
    assert_eq!(history.summary("nap")?.total_ms, 120_000);
    assert_eq!(history.summary("hk4e")?.total_ms, 0);
    Ok(())
}
#[test]
fn recording_excludes_sleep_and_cleanup_and_keeps_quick_exit() -> Result<()> {
    let dir = tempfile::tempdir()?;
    let s = session("sleep");
    let snapshot = LaunchSnapshot {
        profile: LaunchProfile {
            id: "p".into(),
            game: "nap".into(),
            name: "test".into(),
            method: LaunchMethod::Script {
                script: dir.path().join("fake"),
            },
        },
        command: super::super::LaunchCommand {
            argv: vec![],
            cwd: dir.path().into(),
            environment: Default::default(),
        },
        dpi_setup: None,
        pre: None,
        post: None,
        wait_for_pre: false,
    };
    let mut rec = Recording::new(&s, &snapshot, dir.path());
    rec.history = History::at(dir.path().join("history.db"));
    let start = stamp(1_735_689_600_000, 100);
    // No game-start marker: the pre-script contributes nothing.
    rec.tick_at(dir.path(), true, start.clone());
    assert!(rec.checkpoint.is_none());
    std::fs::write(
        dir.path().join("game-started.json"),
        serde_json::to_vec(&start)?,
    )?;
    let before = stamp(start.utc + 10_000, 10_100);
    rec.tick_at(dir.path(), true, before.clone());
    rec.suspend(dir.path(), true, before.clone());
    let wake = Stamp {
        utc: start.utc + 3_610_000,
        mono: 10_100,
        boot: 3_610_100,
    };
    rec.suspend(dir.path(), false, wake.clone());
    rec.tick_at(
        dir.path(),
        true,
        Stamp {
            utc: wake.utc + 5_000,
            mono: 15_100,
            boot: wake.boot + 5_000,
        },
    );
    rec.finish(dir.path(), "incomplete", true); // cannot observe any tail: don't extrapolate
    let s = rec.history.summary("nap")?;
    assert_eq!(s.total_ms, 15_000);
    assert_eq!(s.days.values().sum::<i64>(), 15_000);
    assert!(s.records[0].partial);
    assert!(
        s.records[0]
            .segments
            .iter()
            .all(|s| s.end - s.start <= 10_000)
    );
    // Finish/cleanup cannot append more time.
    rec.tick_at(dir.path(), true, stamp(wake.utc + 300_000, 315_100));
    assert_eq!(rec.history.summary("nap")?.total_ms, 15_000);
    let quick = History::at(dir.path().join("quick.db"));
    quick.start(&session("quick"), &start, false)?;
    quick.append(
        "quick",
        &start,
        &stamp(start.utc + 20, start.mono + 20),
        false,
    )?;
    quick.finish("quick", "failed", false)?;
    assert_eq!(quick.summary("nap")?.total_ms, 20);
    // A broken statistics database cannot escape into the game-control path.
    let blocked = dir.path().join("not-a-database");
    std::fs::create_dir(&blocked)?;
    let mut broken = Recording::new(&session("broken"), &snapshot, dir.path());
    broken.history = History::at(blocked);
    broken.tick_at(dir.path(), true, start);
    broken.finish(dir.path(), "incomplete", true);
    assert!(broken.failed);
    Ok(())
}
#[test]
fn local_dates_split_midnight_dst_and_keep_saved_dates() -> Result<()> {
    if std::env::var_os("HOYO_HISTORY_TZ_TEST").is_none() {
        let status = std::process::Command::new(std::env::current_exe()?)
            .args([
                "--exact",
                "launch::playtime::tests::local_dates_split_midnight_dst_and_keep_saved_dates",
                "--nocapture",
            ])
            .env("HOYO_HISTORY_TZ_TEST", "1")
            .env("TZ", "America/New_York")
            .status()?;
        assert!(status.success());
        return Ok(());
    }
    let start =
        chrono::DateTime::parse_from_rfc3339("2025-03-08T23:30:00-05:00")?.timestamp_millis();
    let end = chrono::DateTime::parse_from_rfc3339("2025-03-10T00:30:00-04:00")?.timestamp_millis();
    let segs = split_local(start, end, end - start);
    assert_eq!(
        segs.iter()
            .map(|s| (s.day.as_str(), s.duration_ms))
            .collect::<Vec<_>>(),
        vec![
            ("2025-03-08", 1_800_000),
            ("2025-03-09", 23 * 3_600_000),
            ("2025-03-10", 1_800_000)
        ]
    );
    let dir = tempfile::tempdir()?;
    let h = History::at(dir.path().join("h.db"));
    let from = stamp(start, 0);
    h.start(&session("dst"), &from, false)?;
    h.append("dst", &from, &stamp(end, end - start), false)?;
    h.finish("dst", "normal", false)?;
    assert_eq!(h.summary("nap")?.days["2025-03-09"], 23 * 3_600_000);
    Ok(())
}
