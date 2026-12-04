use anyhow::{Context, Result, bail};
use hoyo_center_core::launch::{
    shortcut::{Locations, Shortcut},
    *,
};
use std::{
    fs,
    os::unix::fs::PermissionsExt,
    path::{Path, PathBuf},
    process::Command,
    time::Duration,
};
fn script(root: &Path, name: &str, body: &str) -> Result<PathBuf> {
    let path = root.join(name);
    fs::write(&path, format!("#!/bin/sh\n{body}\n"))?;
    fs::set_permissions(&path, fs::Permissions::from_mode(0o755))?;
    Ok(path)
}
async fn wait(
    manager: &LaunchManager,
    done: impl Fn(&LaunchSession) -> bool,
) -> Result<LaunchSession> {
    for _ in 0..240 {
        if let Some(s) = manager.latest("hyg")?
            && done(&s)
        {
            return Ok(s);
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    bail!("session timeout: {:?}", manager.latest("hyg")?)
}
#[tokio::main]
async fn main() -> Result<()> {
    LaunchManager::available().await?;
    let source = fs::canonicalize(std::env::args_os().nth(1).context("binary required")?)?;
    let t = tempfile::tempdir()?;
    let root = t.path().join("中文 space % quotes\" dollar$ back\\slash");
    fs::create_dir(&root)?;
    let exe = root.join("hoyo % center\"$\\");
    fs::copy(source, &exe)?;
    let config = root.join("config");
    let state = root.join("state");
    let data = root.join("data");
    fs::create_dir(&data)?;
    let manager = LaunchManager {
        root: state.join("hoyo-center/sessions"),
    };
    let wine = script(&root, "wine", "exec \"$@\"")?;
    fs::create_dir_all(root.join("prefix/drive_c"))?;
    let marker = root.join("started");
    // Environment avoids injecting the deliberately unusual path into shell source.
    let game = script(
        &root,
        "PetitPlanet.exe",
        "test -f \"$PRE_MARKER\" || exit 9; touch \"$GAME_MARKER\"; sleep 2; exit 0",
    )?;
    let pre = script(
        &root,
        "pre",
        &format!(
            "sleep .2; touch {}; sleep 10 &",
            shell_words::quote(&root.join("pre-ok").to_string_lossy())
        ),
    )?;
    let post = script(
        &root,
        "post",
        &format!(
            "printf '%s' \"$HOYO_CENTER_EXIT_REASON\" >> {}",
            shell_words::quote(&root.join("post-ok").to_string_lossy())
        ),
    )?;
    let mut c = Compatibility::new();
    c.tool = wine;
    c.prefix = root.join("prefix");
    c.executable = game;
    c.pre_script = Some(pre);
    c.post_script = Some(post);
    c.wait_for_pre = true;
    for (k, v) in [
        ("PRE_MARKER", root.join("pre-ok")),
        ("GAME_MARKER", marker.clone()),
        ("POST_MARKER", root.join("post-ok")),
    ] {
        c.environment
            .insert(k.into(), v.to_string_lossy().into_owned());
    }
    let mut p = LaunchProfile {
        id: uuid::Uuid::new_v4().to_string(),
        game: "hyg".into(),
        name: "替代进程".into(),
        method: LaunchMethod::Compatibility(Box::new(c)),
    };
    let mut store = ProfileStore::default();
    store.put(p.clone())?;
    let profile_path = config.join("hoyo-center/launch.json");
    store.save_at(&profile_path)?;
    let run = |args: &[&str]| -> Result<std::process::Output> {
        Ok(Command::new(&exe)
            .args(args)
            .arg("--data-dir")
            .arg(&data)
            .env("XDG_CONFIG_HOME", &config)
            .env("XDG_STATE_HOME", &state)
            .env_remove("DISPLAY")
            .env_remove("WAYLAND_DISPLAY")
            .output()?)
    };
    let out = run(&["--launch", "hyg"])?;
    assert!(
        out.status.success(),
        "{}",
        String::from_utf8_lossy(&out.stderr)
    );
    wait(&manager, |s| s.state == LaunchState::Running).await?;
    assert!(marker.exists(), "entry exits while game remains alive");
    assert!(
        !run(&["--launch", "hyg"])?.status.success(),
        "duplicate start blocked"
    );
    let done = wait(&manager, |s| s.state == LaunchState::Exited).await?;
    assert!(done.notify_launch);
    assert_eq!(fs::read_to_string(root.join("post-ok"))?, "normal");
    assert!(!data.join("games.json").exists());
    println!(
        "PASS no-display launch, entry exits, waiting pre, background descendants, cleanup, duplicate lock"
    );

    // Real GIO launch of the generated desktop entry through unusual executable/data paths.
    let locations = Locations {
        applications: root.join("applications"),
        desktop: Some(root.join("Desktop")),
        icons: root.join("icons"),
    };
    fs::create_dir_all(locations.desktop.as_ref().unwrap())?;
    let spec = Shortcut {
        game: "hyg".into(),
        profile: Some(p.clone()),
        data: data.clone(),
        executable: exe.clone(),
    };
    for (_, r) in spec.create(&locations, true, true, b"fixture-icon")? {
        r?;
    }
    let desktop = locations.applications.join(spec.filename()?);
    let valid = Command::new("desktop-file-validate")
        .arg(&desktop)
        .output()?;
    assert!(
        valid.status.success(),
        "{}",
        String::from_utf8_lossy(&valid.stderr)
    );
    let previous = done.id;
    let launched = Command::new("gio")
        .arg("launch")
        .arg(&desktop)
        .env("XDG_CONFIG_HOME", &config)
        .env("XDG_STATE_HOME", &state)
        .env_remove("DISPLAY")
        .env_remove("WAYLAND_DISPLAY")
        .output()?;
    assert!(
        launched.status.success(),
        "{}",
        String::from_utf8_lossy(&launched.stderr)
    );
    wait(&manager, |s| {
        s.id != previous && s.state == LaunchState::Running
    })
    .await?;
    let done = wait(&manager, |s| {
        s.id != previous && s.state == LaunchState::Exited
    })
    .await?;
    println!(
        "PASS actual desktop launch through spaces, quotes, percent, dollar, backslash, Chinese paths"
    );

    if let LaunchMethod::Compatibility(c) = &mut p.method {
        c.pre_script = Some(script(&root, "pre-fail", "exit 8")?);
    }
    store.put(p.clone())?;
    store.save_at(&profile_path)?;
    run(&["--launch", "hyg"])?;
    let failed = wait(&manager, |s| {
        s.id != done.id && s.state == LaunchState::Failed
    })
    .await?;
    assert!(failed.message.contains("启动前脚本失败"));
    println!("PASS late waiting pre failure persisted");
    if let LaunchMethod::Compatibility(c) = &mut p.method {
        c.wait_for_pre = false;
    }
    store.put(p.clone())?;
    store.save_at(&profile_path)?;
    run(&["--launch", "hyg"])?;
    let s = wait(&manager, |s| {
        s.id != failed.id && s.message.contains("辅助脚本执行失败")
    })
    .await?;
    manager.stop(&s.id).await?;
    let forced = wait(&manager, |current| {
        current.id == s.id && current.state == LaunchState::Exited
    })
    .await?;
    assert_eq!(forced.exit_reason.as_deref(), Some("forced"));
    println!("PASS parallel pre failure keeps game alive, forced stop and cleanup");

    let capture = root.join("notifications.log");
    let mut monitor = Command::new("timeout").args(["15", "dbus-monitor", "--session", "type='method_call',interface='org.freedesktop.Notifications',member='Notify',arg0='Hoyo Center',arg3='星布谷地'"]).stdout(fs::File::create(&capture)?).stderr(std::process::Stdio::null()).spawn()?;
    tokio::time::sleep(Duration::from_millis(200)).await;
    if let LaunchMethod::Compatibility(c) = &mut p.method {
        c.pre_script = None;
        c.executable = script(&root, "PetitPlanet.exe", "exit 37")?;
        c.post_script = Some(script(&root, "slow-post", "sleep 10")?);
    }
    store.put(p.clone())?;
    store.save_at(&profile_path)?;
    assert!(run(&["--launch", "hyg"])?.status.success());
    let cleaning = wait(&manager, |s| {
        s.id != forced.id && s.state == LaunchState::Cleaning
    })
    .await?;
    let notification = fs::read_to_string(&capture)?;
    let _ = monitor.kill();
    let _ = monitor.wait();
    manager.stop_cleanup(&cleaning.id).await?;
    wait(&manager, |s| {
        s.id == cleaning.id && s.state == LaunchState::Exited
    })
    .await?;
    assert!(
        notification.contains("游戏异常退出（退出码 37）"),
        "failure must notify before long post-script ends: {notification}"
    );
    println!("PASS game failure notification arrives before long-running cleanup completes");

    {
        use fs2::FileExt;
        let locks = state.join("hoyo-center/locks");
        fs::create_dir_all(&locks)?;
        let file = fs::OpenOptions::new()
            .create(true)
            .truncate(false)
            .write(true)
            .open(locks.join("hyg.lock"))?;
        file.lock_exclusive()?;
        assert!(
            !run(&["--launch", "hyg"])?.status.success(),
            "cross-process update lock must reject launch"
        );
    }
    println!("PASS cross-process file-modification lock rejects headless launch");
    assert!(
        !run(&["--launch", "hyg", "--profile", "missing"])?
            .status
            .success()
    );
    println!(
        "PASS deleted profile errors without opening GUI; all state isolated in temporary directory"
    );
    Ok(())
}
