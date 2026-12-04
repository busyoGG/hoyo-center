use anyhow::Result;
use hoyo_center_core::{
    config::Config,
    launch::{
        headless::Request,
        shortcut::{Locations, Shortcut},
        *,
    },
};
use std::{ffi::OsString, fs, os::unix::fs::PermissionsExt};

#[test]
fn shortcut_binding_updates_and_does_not_replace_foreign_entries() -> Result<()> {
    let t = tempfile::tempdir()?;
    let locations = Locations {
        applications: t.path().join("menu"),
        desktop: Some(t.path().join("桌面")),
        icons: t.path().join("icons"),
    };
    fs::create_dir_all(t.path().join("desktop-target"))?;
    std::os::unix::fs::symlink(
        t.path().join("desktop-target"),
        locations.desktop.as_ref().unwrap(),
    )?;
    let mut store = ProfileStore::default();
    let mut a = LaunchProfile::script("hyg");
    a.name = "方案 A".into();
    let mut b = LaunchProfile::script("hyg");
    b.name = "方案 B".into();
    store.put(a.clone())?;
    store.put(b.clone())?;
    let request = |profile| Request {
        game: "hyg".into(),
        profile,
        data: t.path().into(),
    };
    let default = request(None);
    let fixed = request(Some(a.id.clone()));
    assert_eq!(default.resolve(&store)?.id, a.id);
    store.defaults.insert("hyg".into(), b.id.clone());
    assert_eq!(default.resolve(&store)?.id, b.id);
    assert_eq!(fixed.resolve(&store)?.id, a.id);
    let spec = Shortcut {
        game: "hyg".into(),
        profile: Some(a.clone()),
        data: t.path().into(),
        executable: "/bin/true".into(),
    };
    let name = spec.filename()?;
    for (_, result) in spec.create(&locations, true, true, b"icon")? {
        result?;
    }
    let menu = locations.applications.join(&name);
    assert_eq!(
        fs::metadata(locations.desktop.as_ref().unwrap().join(&name))?
            .permissions()
            .mode()
            & 0o777,
        0o755
    );
    a.name = "重命名".into();
    store.put(a.clone())?;
    let renamed = Shortcut {
        profile: Some(a),
        ..spec.clone()
    };
    assert_eq!(renamed.filename()?, name);
    for (_, result) in renamed.create(&locations, true, false, b"icon")? {
        result?;
    }
    assert!(fs::read_to_string(&menu)?.contains("重命名"));
    store.remove(&fixed.profile.clone().unwrap());
    assert!(fixed.resolve(&store).is_err());
    fs::write(&menu, "[Desktop Entry]\nName=foreign\n")?;
    let results = renamed.create(&locations, true, true, b"icon")?;
    assert!(results[0].1.is_err());
    assert!(results[1].1.is_ok());
    assert!(fs::read_to_string(&menu)?.contains("foreign"));
    let odd_exe = t.path().join("hoyo%=center");
    fs::copy("/bin/true", &odd_exe)?;
    let rejected = Shortcut {
        executable: odd_exe,
        ..spec
    };
    assert!(rejected.create(&locations, true, false, b"icon").is_err());
    Ok(())
}

#[test]
fn headless_input_does_not_initialize_games_or_fallback_fixed_profile() -> Result<()> {
    let t = tempfile::tempdir()?;
    Config::load_existing(t.path().into())?;
    assert!(!t.path().join("games.json").exists());
    let args: Vec<OsString> = ["--launch", "hyg", "--profile", "deleted"]
        .into_iter()
        .map(Into::into)
        .collect();
    let r = Request::parse(&args, t.path().into())?;
    let mut store = ProfileStore::default();
    store.put(LaunchProfile::script("hyg"))?;
    assert!(r.resolve(&store).is_err());
    assert!(Request::parse(&["--launch".into()], t.path().into()).is_err());
    assert!(
        Request::parse(
            &[
                "--launch".into(),
                "hyg".into(),
                "--data-dir".into(),
                "relative".into()
            ],
            t.path().into()
        )
        .is_err()
    );
    Ok(())
}
