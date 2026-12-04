use crate::{Availability, Game};
use anyhow::{Context, Result, bail};
use serde_json::{Value, json};
use std::{
    fs,
    path::{Path, PathBuf},
};
#[derive(Clone)]
pub struct Config {
    pub root: PathBuf,
    pub work: PathBuf,
    pub spool: PathBuf,
    pub temporary: PathBuf,
    pub full: PathBuf,
    pub games_file: PathBuf,
    pub region: String,
    pub sophon_region: String,
    pub threads: usize,
    pub backup: bool,
}
pub const GAMES: [(&str, &str, &str, &str); 5] = [
    ("hk4e", "原神", "Genshin Impact Game", "YuanShen.exe"),
    ("hkrpg", "崩坏：星穹铁道", "Star Rail Game", "StarRail.exe"),
    (
        "nap",
        "绝区零",
        "ZenlessZoneZero Game",
        "ZenlessZoneZero.exe",
    ),
    ("bh3", "崩坏3", "Honkai Impact 3rd Game", "BH3.exe"),
    ("hyg", "星布谷地", "PetitPlanet Game", "PetitPlanet.exe"),
];
pub fn info(code: &str) -> Result<(&'static str, &'static str, &'static str)> {
    GAMES
        .iter()
        .find(|g| g.0 == code)
        .map(|g| (g.1, g.2, g.3))
        .context("游戏代码不存在")
}
impl Config {
    pub fn load(root: PathBuf) -> Result<Self> {
        let config = Self::load_existing(root)?;
        if !config.games_file.exists() {
            let entries: Vec<_> = GAMES
                .iter()
                .map(|(code, name, _, _)| json!({"code":code,"name":name,"dir":"","config":""}))
                .collect();
            crate::filesystem::atomic_json(&config.games_file, &json!(entries))?;
        }
        Ok(config)
    }
    /// Read configuration without creating a default game list.
    pub fn load_existing(root: PathBuf) -> Result<Self> {
        let root = fs::canonicalize(root)?;
        let p = root.join("config.json");
        let v: Value = if p.exists() {
            serde_json::from_slice(&fs::read(p)?)?
        } else {
            json!({})
        };
        let resolve = |key: &str, default: &str| {
            let p = PathBuf::from(v[key].as_str().unwrap_or(default));
            if p.is_absolute() { p } else { root.join(p) }
        };
        let cache = match v["cacheDir"].as_str().filter(|s| !s.is_empty()) {
            Some(_) => resolve("cacheDir", ""),
            None => PathBuf::from(std::env::var_os("HOME").context("无法确定用户主目录")?)
                .join(".cache/hoyo_center"),
        };
        let config = Self {
            work: resolve("workDir", "."),
            spool: if v["spoolDir"].as_str().is_some() {
                resolve("spoolDir", "chunks")
            } else {
                cache.join("chunks")
            },
            temporary: if v["tempUpdateDir"].as_str().is_some() {
                resolve("tempUpdateDir", "update-temp")
            } else {
                cache.join("update-temp")
            },
            full: if v["fullDir"].as_str().is_some() {
                resolve("fullDir", "full")
            } else {
                cache.join("full")
            },
            games_file: {
                let p = PathBuf::from(v["gamesFile"].as_str().unwrap_or("games.json"));
                if p.is_absolute() {
                    p
                } else {
                    resolve("workDir", ".").join(p)
                }
            },
            region: v["region"].as_str().unwrap_or("cn").into(),
            sophon_region: v["sophonRegion"].as_str().unwrap_or("CNREL").into(),
            threads: v["threads"].as_u64().unwrap_or(4).max(1) as usize,
            backup: v["backupConfig"].as_bool().unwrap_or(true),
            root,
        };
        Ok(config)
    }
    pub fn entries(&self) -> Result<Vec<Value>> {
        Ok(serde_json::from_slice(
            &fs::read(&self.games_file).context("无法读取 games.json")?,
        )?)
    }
    pub fn entry(&self, code: &str) -> Result<Value> {
        self.entries()?
            .into_iter()
            .find(|g| g["code"] == code)
            .context("游戏代码不存在")
    }
    pub fn directory(&self, code: &str) -> Result<PathBuf> {
        let e = self.entry(code)?;
        let d = e["dir"]
            .as_str()
            .filter(|s| !s.is_empty())
            .context("请先选择安装位置")?;
        Ok(self.resolve(d))
    }
    pub fn resolve(&self, s: &str) -> PathBuf {
        let p = PathBuf::from(s);
        if p.is_absolute() {
            p
        } else {
            self.root.join(p)
        }
    }
    fn version_path(&self, code: &str) -> Result<PathBuf> {
        let entry = self.entry(code)?;
        match entry["config"].as_str().filter(|s| !s.is_empty()) {
            Some(path) => Ok(self.resolve(path)),
            None => Ok(self.directory(code)?.join("config.ini")),
        }
    }
    pub fn version(&self, code: &str) -> Result<String> {
        version_file(&self.version_path(code)?)
    }
    pub fn games(&self) -> Result<Vec<Game>> {
        self.entries()?
            .into_iter()
            .map(|e| {
                let code = e["code"].as_str().context("游戏缺少代码")?.to_string();
                let dir = e["dir"]
                    .as_str()
                    .filter(|s| !s.is_empty())
                    .map(str::to_owned);
                let version = dir.as_ref().and_then(|_| self.version(&code).ok());
                let error = if dir.is_some() && version.is_none() {
                    Some("无法读取本地版本，请重新选择安装位置".into())
                } else {
                    None
                };
                Ok(Game {
                    name: e["name"].as_str().unwrap_or(info(&code)?.0).into(),
                    code: code.clone(),
                    dir,
                    version,
                    error,
                    install_support: Some(Availability {
                        available: self.region == "cn" && matches!(code.as_str(), "hk4e" | "hyg"),
                        title: if self.region == "cn" && matches!(code.as_str(), "hk4e" | "hyg") {
                            "可全新安装"
                        } else {
                            "暂不支持首次安装"
                        }
                        .into(),
                        reason: "保留现有完整安装支持范围；资源预下载不受影响".into(),
                        ..Default::default()
                    }),
                })
            })
            .collect()
    }
    pub fn write_version(&self, code: &str, version: &str) -> Result<()> {
        let path = self.version_path(code)?;
        if self.backup {
            let mut backup = path.as_os_str().to_os_string();
            backup.push(".bak");
            let backup = PathBuf::from(backup);
            crate::filesystem::Directory::open(backup.parent().context("版本文件缺少父目录")?)?
                .replace(
                    Path::new(backup.file_name().context("版本文件名无效")?),
                    &fs::read(&path)?,
                )?;
        }
        write_version_file(&path, version)
    }
    pub fn register(&self, code: &str, path: &Path) -> Result<()> {
        let mut entries = self.entries()?;
        let e = entries
            .iter_mut()
            .find(|e| e["code"] == code)
            .context("游戏代码不存在")?;
        e["dir"] = json!(path.to_str().context("路径不是有效 UTF-8")?);
        e["config"] = json!(
            path.join("config.ini")
                .to_str()
                .context("路径不是有效 UTF-8")?
        );
        if self.backup && self.games_file.exists() {
            fs::copy(&self.games_file, self.games_file.with_extension("json.bak"))?;
        }
        crate::filesystem::atomic_json(&self.games_file, &json!(entries))
    }
    pub fn scope(&self, code: &str, version: &str) -> Result<PathBuf> {
        for s in [code, version, self.sophon_region.as_str()] {
            crate::filesystem::relative(Path::new(s))?;
            if Path::new(s).components().count() != 1 {
                bail!("缓存标识无效")
            }
        }
        Ok(self
            .spool
            .join(code)
            .join(version)
            .join(&self.sophon_region))
    }
}
pub fn installed_version(path: &Path) -> Result<String> {
    version_file(&path.join("config.ini"))
}
fn version_file(path: &Path) -> Result<String> {
    let text = fs::read_to_string(path)?;
    let mut section = false;
    for line in text.lines() {
        let line = line.trim();
        if line.starts_with('[') {
            section = line.eq_ignore_ascii_case("[General]")
        } else if section
            && let Some((k, v)) = line.split_once('=')
            && k.trim().eq_ignore_ascii_case("game_version")
        {
            let v = v.trim();
            if !v.is_empty()
                && v.split('.')
                    .all(|s| !s.is_empty() && s.chars().all(|c| c.is_ascii_digit()))
            {
                return Ok(v.into());
            }
        }
    }
    bail!("config.ini 缺少有效游戏版本")
}
pub fn write_version(dir: &Path, version: &str) -> Result<()> {
    write_version_file(&dir.join("config.ini"), version)
}
fn write_version_file(path: &Path, version: &str) -> Result<()> {
    let original = fs::read_to_string(path).unwrap_or_default();
    let mut lines: Vec<String> = original.lines().map(str::to_owned).collect();
    let start = lines
        .iter()
        .position(|s| s.trim().eq_ignore_ascii_case("[General]"));
    if let Some(start) = start {
        let end = lines[start + 1..]
            .iter()
            .position(|s| s.trim().starts_with('['))
            .map(|i| start + 1 + i)
            .unwrap_or(lines.len());
        if let Some(i) = (start + 1..end).find(|&i| {
            lines[i]
                .split_once('=')
                .is_some_and(|(k, _)| k.trim().eq_ignore_ascii_case("game_version"))
        }) {
            lines[i] = format!("game_version={version}")
        } else {
            lines.insert(end, format!("game_version={version}"));
        }
    } else {
        lines.push("[General]".into());
        lines.push(format!("game_version={version}"));
    }
    let root = crate::filesystem::Directory::open(path.parent().context("版本文件缺少父目录")?)?;
    root.replace(
        Path::new(path.file_name().context("版本文件名无效")?),
        format!(
            "{}
",
            lines.join(
                "
"
            )
        )
        .as_bytes(),
    )
}
