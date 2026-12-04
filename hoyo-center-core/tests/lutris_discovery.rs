use anyhow::Result;
use hoyo_center_core::launch::*;
use std::fs;

#[test]
fn scans_normal_and_flatpak_configs_keeps_duplicates_and_previews_without_writing() -> Result<()> {
    let dir = tempfile::tempdir()?;
    let normal = dir.path().join("normal");
    let flatpak = dir.path().join("flatpak");
    for root in [&normal, &flatpak] {
        fs::create_dir_all(root.join("games"))?;
    }
    fs::create_dir(normal.join("runners"))?;
    fs::write(
        normal.join("runners/wine.yml"),
        "wine:
  version: GE-Proton-fixture
",
    )?;
    let content = "game:
  exe: /fixture/ZenlessZoneZero.exe
  prefix: /fixture/prefix
";
    let file = normal.join("games/zzz-1.yml");
    fs::write(&file, content)?;
    fs::write(normal.join("games/zzz-2.yaml"), content)?;
    fs::write(
        flatpak.join("games/zzz-3.yml"),
        "name: 我的绝区零
game:
  exe: /fixture/ZenlessZoneZero.exe
  prefix: /fixture/other
",
    )?;
    fs::write(normal.join("games/broken.yml"), "game: [invalid")?;
    fs::write(
        normal.join("games/native.yml"),
        "runner: linux
game:
  exe: /fixture/native
",
    )?;
    let db = rusqlite::Connection::open(normal.join("pga.db"))?;
    db.execute_batch("CREATE TABLE games(name TEXT, configpath TEXT, runner TEXT); INSERT INTO games VALUES ('ZZZ-gamescope','zzz-1','wine'), ('HSR-test','missing-123','wine'), ('NoConfig',NULL,'wine');")?;
    drop(db);
    let before_db = fs::read(normal.join("pga.db"))?;
    let alias = dir.path().join("alias");
    std::os::unix::fs::symlink(&normal, &alias)?;
    let entries = discover_lutris_at(&[normal.clone(), alias, flatpak]);
    assert_eq!(entries.len(), 7);
    assert!(
        entries
            .iter()
            .any(|e| e.name == "ZZZ-gamescope" && e.error.is_none())
    );
    assert!(entries.iter().any(|e|e.name == "HSR-test" && e.error.as_deref().is_some_and(|e|e.contains("缺失"))));
    assert_eq!(fs::read(normal.join("pga.db"))?, before_db);
    let zzz: Vec<_> = entries.iter().filter(|e| e.name == "绝区零").collect();
    assert_eq!(zzz.len(), 1);
    assert!(zzz.iter().all(|e| e.tool == "GE-Proton-fixture"));
    assert!(entries.iter().any(|e| e.name == "我的绝区零"));
    assert!(entries.iter().any(|e| e.error.is_some()));
    let preview = import_lutris(&file, "nap")?;
    let LaunchMethod::Compatibility(config) = preview.profile.method else {
        panic!()
    };
    assert_eq!(config.prefix.to_string_lossy(), "/fixture/prefix");
    assert_eq!(fs::read_to_string(file)?, content);
    fs::write(normal.join("games/new.yml"), content)?;
    assert_eq!(discover_lutris_at(&[normal]).len(), 7);
    Ok(())
}
