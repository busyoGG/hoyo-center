use anyhow::Result;
use hoyo_center_core::config::Config;
use serde_json::json;
use std::{fs, path::PathBuf};

#[test]
fn fresh_profile_uses_home_cache_and_requires_explicit_game_paths() -> Result<()> {
    let t = tempfile::tempdir()?;
    let c = Config::load(t.path().into())?;
    let home_cache = PathBuf::from(std::env::var_os("HOME").unwrap()).join(".cache/hoyo_center");
    assert_eq!(c.spool, home_cache.join("chunks"));
    assert_eq!(c.temporary, home_cache.join("update-temp"));
    assert_eq!(c.full, home_cache.join("full"));
    let games = c.games()?;
    assert_eq!(games.len(), 5);
    assert!(games.iter().all(|g| g.dir.is_none() && g.version.is_none()));
    assert!(games.iter().all(|g| c.directory(&g.code).is_err()));
    // Reload must retain the user selection, not reapply the empty defaults.
    let mut entries = c.entries()?;
    entries[0]["dir"] = json!("/chosen/game");
    entries[0]["config"] = json!("/chosen/game/config.ini");
    fs::write(&c.games_file, serde_json::to_vec(&entries)?)?;
    assert_eq!(Config::load(t.path().into())?.entry("hk4e")?, entries[0]);
    fs::write(
        t.path().join("config.json"),
        json!({"cacheDir":"cache"}).to_string(),
    )?;
    let c = Config::load(t.path().into())?;
    assert_eq!(c.spool, t.path().join("cache/chunks"));
    assert!(!t.path().join("chunks").exists());
    Ok(())
}
