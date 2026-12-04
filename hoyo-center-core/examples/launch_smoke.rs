use anyhow::{Result, bail};
use hoyo_center_core::launch::*;
use std::os::unix::fs::PermissionsExt;
use std::{fs, path::Path, time::Duration};
fn script(dir: &Path, name: &str, body: &str) -> Result<std::path::PathBuf> {
    let p = dir.join(name);
    fs::write(&p, format!("#!/bin/sh\n{body}\n"))?;
    fs::set_permissions(&p, fs::Permissions::from_mode(0o755))?;
    Ok(p)
}
async fn wait(
    manager: &LaunchManager,
    game: &str,
    done: impl Fn(&LaunchSession) -> bool,
) -> Result<LaunchSession> {
    for _ in 0..160 {
        if let Some(s) = manager.latest(game)?
            && done(&s)
        {
            return Ok(s);
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    bail!("session timeout: {:?}", manager.latest(game)?)
}
#[tokio::main]
async fn main() -> Result<()> {
    LaunchManager::available().await?;
    let dir = tempfile::tempdir()?;
    let root = dir.path();
    let manager = LaunchManager {
        root: root.join("sessions"),
    };
    let exe = std::env::args_os()
        .nth(1)
        .map(std::path::PathBuf::from)
        .unwrap_or(std::env::current_dir()?.join("target/debug/hoyo-center"));
    fs::create_dir_all(root.join("prefix/drive_c"))?;
    let wine = script(root, "fake-wine", "exec \"$@\"")?;
    let pre = script(
        root,
        "pre.sh",
        &format!(
            "sleep 0.2; touch '{}'; sleep 30 &",
            root.join("pre-ready").display()
        ),
    )?;
    let post = script(
        root,
        "post.sh",
        &format!(
            "printf '%s' \"$HOYO_CENTER_EXIT_REASON\" >> '{}'",
            root.join("post-reasons").display()
        ),
    )?;
    let game = script(
        root,
        "ZenlessZoneZero.exe",
        &format!(
            "test -f '{}' || exit 7; sleep 0.5 & exit 0",
            root.join("pre-ready").display()
        ),
    )?;
    let mut c = Compatibility::new();
    c.tool = wine;
    c.prefix = root.join("prefix");
    c.executable = game;
    c.pre_script = Some(pre);
    c.post_script = Some(post);
    let mut p = LaunchProfile {
        id: "smoke".into(),
        game: "nap".into(),
        name: "离线验证".into(),
        method: LaunchMethod::Compatibility(Box::new(c)),
    };
    manager.start_with_executable(&p, &exe).await?;
    let s = wait(&manager, "nap", |s| s.state == LaunchState::Exited).await?;
    assert_eq!(s.exit_code, Some(0));
    assert_eq!(fs::read_to_string(root.join("post-reasons"))?, "normal");
    println!(
        "PASS waited pre exits without waiting for its background child; child game survives entry exit; cleanup normal once"
    );
    if let LaunchMethod::Compatibility(c) = &mut p.method {
        c.executable = script(root, "ZenlessZoneZero.exe", "sleep 30")?;
        c.pre_script = Some(script(root, "pre-fail.sh", "exit 3")?);
        c.wait_for_pre = false;
    }
    let session = manager.start_with_executable(&p, &exe).await?;
    wait(&manager, "nap", |s| s.state == LaunchState::Running).await?;
    tokio::time::sleep(Duration::from_millis(500)).await;
    manager.stop(&session.id).await?;
    let s = wait(&manager, "nap", |s| s.state == LaunchState::Exited).await?;
    assert_eq!(s.exit_reason.as_deref(), Some("forced"));
    assert_eq!(
        fs::read_to_string(root.join("post-reasons"))?,
        "normalforced"
    );
    println!("PASS nonwaiting failing pre does not kill game; force stop completes cleanup once");
    if let LaunchMethod::Compatibility(c) = &mut p.method {
        c.wait_for_pre = true;
    }
    manager.start_with_executable(&p, &exe).await?;
    let s = wait(&manager, "nap", |s| s.state == LaunchState::Failed).await?;
    assert!(s.message.contains("启动前脚本失败"));
    assert_eq!(
        fs::read_to_string(root.join("post-reasons"))?,
        "normalforced"
    );
    println!("PASS waiting pre failure prevents game and post script");
    if let LaunchMethod::Compatibility(c) = &mut p.method {
        c.pre_script = None;
        c.executable = script(root, "ZenlessZoneZero.exe", "exit 3")?;
        c.post_script = Some(script(
            root,
            "post.sh",
            &format!(
                "printf failed >> {}; exit 3",
                root.join("post-reasons").display()
            ),
        )?);
    }
    manager.start_with_executable(&p, &exe).await?;
    let s = wait(&manager, "nap", |s| s.state == LaunchState::Exited).await?;
    assert_eq!(s.exit_reason.as_deref(), Some("failed"));
    assert!(s.message.contains("清理未完成"));
    assert_eq!(
        fs::read_to_string(root.join("post-reasons"))?,
        "normalforcedfailed"
    );
    println!(
        "PASS immediate game failure still runs post; immediate post failure reported separately"
    );
    if let LaunchMethod::Compatibility(c) = &mut p.method {
        c.executable = script(root, "ZenlessZoneZero.exe", "exit 0")?;
        c.post_script = Some(script(root, "post.sh", "sleep 30")?);
    }
    manager.start_with_executable(&p, &exe).await?;
    let s = wait(&manager, "nap", |s| s.state == LaunchState::Cleaning).await?;
    tokio::time::sleep(Duration::from_millis(150)).await;
    std::process::Command::new("systemctl")
        .args(["--user", "kill", "--signal=KILL", &s.control_unit])
        .status()?;
    tokio::time::sleep(Duration::from_millis(10_100)).await;
    manager.refreshed().await?;
    assert_eq!(manager.latest("nap")?.unwrap().state, LaunchState::Unknown);
    assert!(manager.acknowledge_unknown("nap").await.is_err());
    manager.stop(&s.id).await?;
    tokio::time::sleep(Duration::from_millis(150)).await;
    manager.acknowledge_unknown("nap").await?;
    println!("PASS orphaned cleanup blocks acknowledgement, unknown-session stop terminates it");
    p.method = LaunchMethod::Script {
        script: script(root, "script.sh", "sleep 0.3 & exit 0")?,
    };
    manager.start_with_executable(&p, &exe).await?;
    wait(&manager, "nap", |s| s.state == LaunchState::Unknown).await?;
    manager.acknowledge_unknown("nap").await?;
    println!(
        "PASS script child tracked; script completion truthfully unknown; explicit acknowledgement"
    );
    let history = playtime::History::at(root.join("playtime.sqlite3"));
    let stats = history.summary("nap")?;
    assert_eq!(stats.records.len(), 5); // failed pre-script never creates a record
    assert!(stats.records.iter().any(|r| r.status == "forced"));
    assert!(stats.records.iter().any(|r| r.status == "failed"));
    assert!(stats.records.iter().any(|r| r.partial));
    assert!(stats.records.iter().all(|r| !r.active));
    assert!(stats.total_ms > 700 && stats.total_ms < 8_000); // exclude 30s auxiliaries and 10s orphan cleanup
    assert_eq!(stats.total_ms, stats.days.values().sum::<i64>());
    println!(
        "PLAYTIME_OK: {} records, {} ms; no pre/post or orphan cleanup time",
        stats.records.len(),
        stats.total_ms
    );
    let dpi_marker = root.join("dpi-set");
    let launched = root.join("dpi-game-started");
    let dpi_wine = script(
        root,
        "dpi-wine",
        &format!(
            "if [ \"$1\" = reg.exe ]; then printf '%s\\n' \"$@\" > '{}'; exit 0; fi; exec \"$@\"",
            dpi_marker.display()
        ),
    )?;
    let dpi_game = script(
        root,
        "ZenlessZoneZero.exe",
        &format!(
            "test -f '{}' || exit 9; touch '{}'; echo LIVE_FIRST; sleep 1; echo LIVE_SECOND; sleep 1",
            dpi_marker.display(),
            launched.display()
        ),
    )?;
    let mut c = Compatibility::new();
    c.tool = dpi_wine.clone();
    c.prefix = root.join("dpi-prefix");
    c.executable = dpi_game;
    c.dpi = Some(144);
    p.method = LaunchMethod::Compatibility(Box::new(c));
    let s = manager.start_with_executable(&p, &exe).await?;
    for _ in 0..60 {
        if manager.log(&s.id)?.contains("LIVE_FIRST") {
            break;
        }
        tokio::time::sleep(Duration::from_millis(50)).await;
    }
    let first = manager.log(&s.id)?;
    assert!(first.contains("LIVE_FIRST"));
    assert!(!first.contains("LIVE_SECOND"));
    wait(&manager, "nap", |s| s.state == LaunchState::Exited).await?;
    assert!(manager.log(&s.id)?.contains("LIVE_SECOND"));
    assert!(fs::read_to_string(&dpi_marker)?.contains("144"));
    assert!(launched.exists());
    fs::remove_file(&launched)?;
    script(
        root,
        "dpi-wine",
        "if [ \"$1\" = reg.exe ]; then echo DPI_FAILED >&2; exit 4; fi; exec \"$@\"",
    )?;
    let s = manager.start_with_executable(&p, &exe).await?;
    wait(&manager, "nap", |s| !s.state.active()).await?;
    assert!(!launched.exists());
    assert!(manager.log(&s.id)?.contains("DPI_FAILED"));
    assert!(!manager.root.join(s.id).join("game-started.json").exists());
    println!(
        "PASS DPI applied before game; setup failure prevents launch and playtime; live log reread sees appended output"
    );
    println!("LAUNCH_SMOKE_OK (only temporary scripts and fake Wine used)");
    Ok(())
}
