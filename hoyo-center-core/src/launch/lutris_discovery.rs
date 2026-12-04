use super::import::effective_config;
use rusqlite::{Connection, OpenFlags};
use serde_yaml::Value;
use std::{
    collections::HashSet,
    fs,
    path::{Path, PathBuf},
};

#[derive(Clone, Debug)]
pub struct LutrisEntry {
    pub path: PathBuf,
    pub name: String,
    pub tool: String,
    pub prefix: PathBuf,
    pub executable: PathBuf,
    pub error: Option<String>,
}
pub fn discover_lutris() -> Vec<LutrisEntry> {
    let home = PathBuf::from(std::env::var_os("HOME").unwrap_or_default());
    let data = std::env::var_os("XDG_DATA_HOME")
        .filter(|v| !v.is_empty())
        .map(PathBuf::from)
        .unwrap_or_else(|| home.join(".local/share"));
    let config = std::env::var_os("XDG_CONFIG_HOME")
        .filter(|v| !v.is_empty())
        .map(PathBuf::from)
        .unwrap_or_else(|| home.join(".config"));
    discover_lutris_at(&[
        data.join("lutris"),
        config.join("lutris"),
        home.join(".var/app/net.lutris.Lutris/data/lutris"),
        home.join(".var/app/net.lutris.Lutris/config/lutris"),
    ])
}
pub fn discover_lutris_at(roots: &[PathBuf]) -> Vec<LutrisEntry> {
    let mut root_seen = HashSet::new();
    let roots: Vec<_> = roots
        .iter()
        .filter_map(|root| fs::canonicalize(root).ok())
        .filter(|root| root_seen.insert(root.clone()))
        .collect();
    let mut entries = vec![];
    let mut seen = HashSet::new();
    // Lutris display names live in pga.db, not the individual YAML files.
    // Read-only access preserves Lutris data, including records with missing YAML.
    for root in &roots {
        let Ok(db) =
            Connection::open_with_flags(root.join("pga.db"), OpenFlags::SQLITE_OPEN_READ_ONLY)
        else {
            continue;
        };
        let Ok(mut query) = db.prepare("SELECT name, configpath, runner, rowid FROM games") else {
            continue;
        };
        let Ok(rows) = query.query_map([], |row| {
            Ok((
                row.get::<_, Option<String>>(0)?.unwrap_or_default(),
                row.get::<_, Option<String>>(1)?.unwrap_or_default(),
                row.get::<_, Option<String>>(2)?.unwrap_or_default(),
                row.get::<_, i64>(3)?,
            ))
        }) else {
            continue;
        };
        for (name, config, runner, id) in rows.flatten() {
            if config.is_empty() {
                entries.push(LutrisEntry {
                    path: root.join(format!("pga.db#record-{id}")),
                    name,
                    tool: runner,
                    prefix: PathBuf::new(),
                    executable: PathBuf::new(),
                    error: Some("Lutris 记录没有配置路径，暂不能导入".into()),
                });
                continue;
            }
            let config = PathBuf::from(config);
            let config = if config.extension().is_some() {
                config
            } else {
                config.with_extension("yml")
            };
            let path = if config.is_absolute() {
                config
            } else {
                let local = root.join("games").join(&config);
                // Native data/config and Flatpak data/config form separate pairs.
                let flatpak =
                    |r: &Path| r.components().any(|c| c.as_os_str() == "net.lutris.Lutris");
                let pair = roots.iter().filter(|r| flatpak(r) == flatpak(root));
                std::iter::once(local.clone())
                    .chain(pair.map(|r| r.join("games").join(&config)))
                    .find(|p| p.is_file())
                    .unwrap_or(local)
            };
            let key = fs::canonicalize(&path).unwrap_or_else(|_| path.clone());
            if !seen.insert(key) {
                continue;
            }
            let mut entry = read_entry(path);
            if !name.is_empty() {
                entry.name = name;
            }
            if !runner.is_empty() && runner != "wine" {
                entry.error = Some(format!("暂不支持 Lutris 运行器：{runner}"));
            }
            entries.push(entry);
        }
    }
    for root in &roots {
        let Ok(files) = fs::read_dir(root.join("games")) else {
            continue;
        };
        for file in files.flatten() {
            let path = file.path();
            if !matches!(
                path.extension().and_then(|e| e.to_str()),
                Some("yml" | "yaml")
            ) {
                continue;
            }
            let Ok(canonical) = fs::canonicalize(&path) else {
                continue;
            };
            if canonical.is_file() && seen.insert(canonical) {
                entries.push(read_entry(path));
            }
        }
    }
    entries.sort_by(|a, b| {
        a.name
            .to_lowercase()
            .cmp(&b.name.to_lowercase())
            .then_with(|| a.path.cmp(&b.path))
    });
    entries
}
fn read_entry(path: PathBuf) -> LutrisEntry {
    let mut entry = LutrisEntry {
        name: path
            .file_stem()
            .unwrap_or_default()
            .to_string_lossy()
            .into_owned(),
        path: path.clone(),
        tool: String::new(),
        prefix: PathBuf::new(),
        executable: PathBuf::new(),
        error: None,
    };
    if !path.is_file() {
        entry.error = Some("Lutris 有此记录，但配置文件缺失，暂不能导入".into());
        return entry;
    }
    match effective_config(&path) {
        Ok((config, _)) => {
            entry.tool = config["wine"]["version"]
                .as_str()
                .unwrap_or("system")
                .to_owned();
            entry.prefix = PathBuf::from(config["game"]["prefix"].as_str().unwrap_or_default());
            entry.executable = PathBuf::from(config["game"]["exe"].as_str().unwrap_or_default());
            entry.name = display_name(&config, &path, &entry.executable);
            if let Some(runner) = config["runner"].as_str().filter(|r| *r != "wine") {
                entry.error = Some(format!("暂不支持 Lutris 运行器：{runner}"));
            } else if config["game"].as_mapping().is_none() {
                entry.error = Some("没有可导入的游戏配置".into());
            }
        }
        Err(e) => entry.error = Some(format!("配置无法读取：{e}")),
    }
    entry
}
fn display_name(config: &Value, file: &Path, executable: &Path) -> String {
    if let Some(name) = config["name"].as_str().filter(|n| !n.trim().is_empty()) {
        return name.to_owned();
    }
    let exe = executable
        .file_name()
        .unwrap_or_default()
        .to_string_lossy()
        .to_ascii_lowercase();
    match exe.as_str() {
        "zenlesszonezero.exe" => "绝区零".into(),
        "starrail.exe" => "崩坏：星穹铁道".into(),
        "yuanshen.exe" | "genshinimpact.exe" => "原神".into(),
        "bh3.exe" | "bh3oversea.exe" => "崩坏3".into(),
        "petitplanet.exe" => "星布谷地".into(),
        _ => {
            let stem = file.file_stem().unwrap_or_default().to_string_lossy();
            match stem
                .split('-')
                .next()
                .unwrap_or_default()
                .to_ascii_lowercase()
                .as_str()
            {
                "zzz" | "nap" => "绝区零".into(),
                "hsr" | "hkrpg" => "崩坏：星穹铁道".into(),
                "ys" | "genshin" | "yuanshen" | "hk4e" => "原神".into(),
                "bh3" => "崩坏3".into(),
                "hyg" | "petitplanet" => "星布谷地".into(),
                _ => stem.into_owned(),
            }
        }
    }
}
