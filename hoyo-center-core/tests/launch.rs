use anyhow::Result;
use hoyo_center_core::launch::*;
use std::{fs, os::unix::fs::PermissionsExt, path::Path};
fn executable(path: &Path) -> Result<()> {
    fs::write(path, "#!/bin/sh\nexit 0\n")?;
    fs::set_permissions(path, fs::Permissions::from_mode(0o755))?;
    Ok(())
}
#[test]
fn profile_roundtrip_builds_wine_and_umu_without_running_them() -> Result<()> {
    let dir = tempfile::tempdir()?;
    let root = dir.path();
    // A new Prefix is a launch target, not a pre-existing installation.
    let prefix = root.join("new prefix");
    let wine = root.join("fake wine");
    let game = root.join("game with spaces.exe");
    let umu = root.join("fake umu");
    for p in [&wine, &game, &umu] {
        executable(p)?;
    }
    let mut c = Compatibility::new();
    c.tool = wine.clone();
    c.prefix = prefix.clone();
    c.executable = game.clone();
    c.dpi = Some(144);
    c.arguments = vec!["hello world".into(), "$(touch should-not-exist)".into()];
    c.environment.insert("GAMEID".into(), "custom".into());
    let mut p = LaunchProfile {
        id: "one".into(),
        game: "nap".into(),
        name: "稳定".into(),
        method: LaunchMethod::Compatibility(Box::new(c)),
    };
    let mut store = ProfileStore::default();
    store.put(p.clone())?;
    store.save_at(&root.join("launch.json"))?;
    let loaded = ProfileStore::load_at(&root.join("launch.json"))?;
    assert_eq!(loaded.default_for("nap").unwrap().id, "one");
    let snap = build_snapshot(&p)?;
    assert_eq!(
        snap.command.environment["WINEPREFIX"],
        prefix.to_string_lossy()
    );
    assert!(!prefix.exists());
    let setup = snap.dpi_setup.as_ref().unwrap();
    assert_eq!(setup.argv[0], wine.to_string_lossy());
    assert_eq!(
        &setup.argv[1..],
        &[
            "reg.exe",
            "add",
            r"HKCU\Control Panel\Desktop",
            "/v",
            "LogPixels",
            "/t",
            "REG_DWORD",
            "/d",
            "144",
            "/f"
        ]
    );
    assert_eq!(setup.environment["WINEPREFIX"], prefix.to_string_lossy());
    assert_eq!(
        snap.command.argv,
        vec![
            wine.to_string_lossy().to_string(),
            game.to_string_lossy().to_string(),
            "hello world".into(),
            "$(touch should-not-exist)".into()
        ]
    );
    let proton = root.join("Proton");
    fs::create_dir(&proton)?;
    executable(&proton.join("proton"))?;
    if let LaunchMethod::Compatibility(c) = &mut p.method {
        c.runner = Runner::Proton;
        c.tool = proton.clone();
        c.umu = umu.clone();
    }
    let config = root.join("MangoHud custom.conf");
    fs::write(&config, "fps\nframetime\n")?;
    if let LaunchMethod::Compatibility(c) = &mut p.method {
        c.mangohud = true;
        c.mangohud_config = config.clone();
        c.environment.insert("MANGOHUD".into(), "0".into());
        c.environment
            .insert("MANGOHUD_CONFIG".into(), "no_display".into());
    }
    let snap = build_snapshot(&p)?;
    assert_eq!(snap.command.environment["MANGOHUD"], "1");
    assert_eq!(
        snap.command.environment["MANGOHUD_CONFIGFILE"],
        config.to_string_lossy()
    );
    assert!(!snap.command.environment.contains_key("MANGOHUD_CONFIG"));
    assert_eq!(snap.command.argv[0], umu.to_string_lossy());
    assert_eq!(
        snap.dpi_setup.as_ref().unwrap().argv[0],
        umu.to_string_lossy()
    );
    assert_eq!(
        snap.command.environment["PROTONPATH"],
        proton.to_string_lossy()
    );
    assert_eq!(snap.command.environment["GAMEID"], "custom");
    assert_eq!(
        snap.command.environment["WINEPREFIX"],
        prefix.to_string_lossy()
    );
    assert!(!prefix.exists());
    let serialized = serde_json::to_vec(&p)?;
    let reloaded: LaunchProfile = serde_json::from_slice(&serialized)?;
    assert_eq!(
        build_snapshot(&reloaded)?.command.environment["MANGOHUD_CONFIGFILE"],
        config.to_string_lossy()
    );
    fs::remove_file(&config)?;
    assert!(
        build_snapshot(&p)
            .unwrap_err()
            .to_string()
            .contains("MangoHud 配置文件不存在")
    );
    if let LaunchMethod::Compatibility(c) = &mut p.method {
        c.mangohud = false;
    }
    assert!(build_snapshot(&p).is_ok());
    if let LaunchMethod::Compatibility(c) = &mut p.method {
        c.dpi = Some(0);
    }
    assert!(build_snapshot(&p).unwrap_err().to_string().contains("DPI"));
    if let LaunchMethod::Compatibility(c) = &mut p.method {
        c.dpi = None;
    }
    assert!(build_snapshot(&p)?.dpi_setup.is_none());
    p.method = LaunchMethod::Script {
        script: game.clone(),
    };
    let snap = build_snapshot(&p)?;
    assert_eq!(snap.command.argv.len(), 1);
    assert!(snap.pre.is_none());
    assert!(snap.dpi_setup.is_none());
    assert!(!snap.wait_for_pre);
    assert!(!root.join("should-not-exist").exists());
    Ok(())
}
#[test]
fn lutris_preview_merges_defaults_and_preserves_unknown_settings() -> Result<()> {
    let dir = tempfile::tempdir()?;
    let root = dir.path();
    fs::create_dir(root.join("games"))?;
    fs::create_dir(root.join("runners"))?;
    fs::write(
        root.join("system.yml"),
        "system:\n  env:\n    BASE: inherited\n  prelaunch_wait: true\n",
    )?;
    fs::write(
        root.join("runners/wine.yml"),
        "wine:\n  version: missing-custom-runner\n  fsync: true\nsystem:\n  env:\n    RUNNER: inherited\n",
    )?;
    let file = root.join("games/test.yml");
    fs::write(
        &file,
        "game:\n  exe: /not-real/game.exe\n  prefix: /not-real/prefix\n  args: '\"hello world\" --flag'\nsystem:\n  env:\n    BASE: override\n  prelaunch_wait: false\n  strange_setting: enabled\n",
    )?;
    let original = fs::read(&file)?;
    let preview = import_lutris(&file, "nap")?;
    let LaunchMethod::Compatibility(c) = preview.profile.method else {
        panic!()
    };
    assert!(!c.wait_for_pre);
    assert_eq!(c.environment["BASE"], "override");
    assert_eq!(c.environment["RUNNER"], "inherited");
    assert_eq!(c.arguments, vec!["hello world", "--flag"]);
    assert!(preview.unsupported.iter().any(|s| s == "wine.fsync"));
    assert!(
        preview
            .unsupported
            .iter()
            .any(|s| s == "system.strange_setting")
    );
    assert!(preview.missing.contains(&"兼容工具".into()));
    assert_eq!(fs::read(file)?, original);
    Ok(())
}
