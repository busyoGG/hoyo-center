use anyhow::Result;
use hoyo_center_core::launch::*;
use std::{fs, path::Path};
fn proton(path: &Path) -> Result<()> {
    fs::create_dir_all(path)?;
    fs::write(path.join("proton"), "fixture")?;
    Ok(())
}
#[test]
fn discovers_steam_library_system_and_lutris_versions_without_alias_duplicates() -> Result<()> {
    let t = tempfile::tempdir()?;
    let root = t.path();
    let steam = root.join("Steam");
    let external = root.join("external games \"quoted\"");
    let common = steam.join("steamapps/common");
    proton(&common.join("Proton 10.0"))?;
    proton(&common.join("Proton - Experimental"))?;
    fs::create_dir_all(common.join("SteamLinuxRuntime_sniper"))?;
    proton(&external.join("steamapps/common/Proton Hotfix"))?;
    let custom = steam.join("compatibilitytools.d/GE-Proton");
    proton(&custom)?;
    let system = root.join("system/steam/compatibilitytools.d");
    proton(&system.join("dwproton"))?;
    let lutris = root.join("lutris/runners/proton");
    proton(&lutris.join("Lutris-Proton"))?;
    fs::write(lutris.join("GE-Proton-not-extracted.tar.gz"), b"archive")?;
    let escaped = external
        .to_string_lossy()
        .replace('\\', "\\\\")
        .replace('"', "\\\"");
    fs::write(
        steam.join("steamapps/libraryfolders.vdf"),
        format!(
            "// Libraries\n\"libraryfolders\" {{ \"0\" {{ \"path\" \"{}\" \"apps\" {{ \"123\" \"456\" }} }} }}",
            escaped
        ),
    )?;
    let alias = root.join("steam-alias");
    std::os::unix::fs::symlink(&steam, &alias)?;
    let wine = root.join("system-wine");
    let bundled = root.join("wine-runners/aaa-wine/bin");
    fs::create_dir_all(&bundled)?;
    for executable in [wine.clone(), bundled.join("wine")] {
        fs::write(&executable, "#!/bin/sh\nexit 0\n")?;
        use std::os::unix::fs::PermissionsExt;
        fs::set_permissions(&executable, fs::Permissions::from_mode(0o755))?;
    }
    let ordered = discover_at(&[], &[root.join("wine-runners")], Some(wine.clone()));
    // Lutris imports resolve `system` to the first Wine, even with ASCII-named runners.
    assert_eq!(
        ordered
            .iter()
            .find(|t| t.runner == Runner::Wine)
            .unwrap()
            .path,
        wine
    );
    assert_eq!(ordered.len(), 2);
    let tools = discover_at(
        &[steam.clone(), alias],
        &[system, lutris, steam.join("compatibilitytools.d")],
        None,
    );
    let names: Vec<_> = tools.iter().map(|t| t.name.as_str()).collect();
    for name in [
        "Proton 10.0",
        "Proton - Experimental",
        "Proton Hotfix",
        "GE-Proton",
        "dwproton",
        "Lutris-Proton",
    ] {
        assert!(names.contains(&name), "missing {name}: {names:?}");
    }
    assert_eq!(tools.len(), 6);
    assert!(tools.iter().all(|t| t.runner == Runner::Proton));
    // Older Steam libraryfolders format remains readable.
    fs::write(
        steam.join("steamapps/libraryfolders.vdf"),
        format!("\"LibraryFolders\" {{ \"1\" \"{escaped}\" }}"),
    )?;
    assert!(
        discover_at(&[steam], &[], None)
            .iter()
            .any(|t| t.name == "Proton Hotfix")
    );
    Ok(())
}
