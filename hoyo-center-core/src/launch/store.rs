use super::*;
use anyhow::{Context, Result, bail};
use std::os::unix::fs::PermissionsExt;
use std::{
    collections::BTreeMap,
    fs,
    path::{Path, PathBuf},
};

pub fn xdg_dir(variable: &str, fallback: &str) -> PathBuf {
    std::env::var_os(variable)
        .filter(|s| !s.is_empty())
        .map(PathBuf::from)
        .unwrap_or_else(|| {
            PathBuf::from(std::env::var_os("HOME").unwrap_or_default()).join(fallback)
        })
        .join("hoyo-center")
}
pub fn state_dir() -> PathBuf {
    xdg_dir("XDG_STATE_HOME", ".local/state")
}
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct ProfileStore {
    pub version: u32,
    pub profiles: Vec<LaunchProfile>,
    pub defaults: BTreeMap<String, String>,
}
impl Default for ProfileStore {
    fn default() -> Self {
        Self {
            version: 1,
            profiles: vec![],
            defaults: BTreeMap::new(),
        }
    }
}
impl ProfileStore {
    pub fn path() -> PathBuf {
        xdg_dir("XDG_CONFIG_HOME", ".config").join("launch.json")
    }
    pub fn load() -> Result<Self> {
        Self::load_at(&Self::path())
    }
    pub fn load_at(path: &Path) -> Result<Self> {
        if !path.exists() {
            return Ok(Self::default());
        }
        let store: Self = serde_json::from_slice(&fs::read(path)?)?;
        if store.version != 1 {
            bail!("启动方案格式版本不支持")
        }
        Ok(store)
    }
    pub fn save(&self) -> Result<()> {
        self.save_at(&Self::path())
    }
    pub fn save_at(&self, path: &Path) -> Result<()> {
        private_dir(path.parent().context("缺少配置目录")?)?;
        crate::filesystem::atomic_json(path, &serde_json::to_value(self)?)?;
        fs::set_permissions(path, fs::Permissions::from_mode(0o600))?;
        Ok(())
    }
    pub fn for_game(&self, game: &str) -> Vec<LaunchProfile> {
        self.profiles
            .iter()
            .filter(|p| p.game == game)
            .cloned()
            .collect()
    }
    pub fn default_for(&self, game: &str) -> Option<&LaunchProfile> {
        self.defaults
            .get(game)
            .and_then(|id| self.profiles.iter().find(|p| p.id == *id && p.game == game))
            .or_else(|| self.profiles.iter().find(|p| p.game == game))
    }
    pub fn put(&mut self, p: LaunchProfile) -> Result<()> {
        if p.name.trim().is_empty() {
            bail!("请填写方案名称")
        }
        if crate::config::info(&p.game).is_err() {
            bail!("不支持的游戏")
        }
        self.defaults
            .entry(p.game.clone())
            .or_insert_with(|| p.id.clone());
        if let Some(i) = self.profiles.iter().position(|x| x.id == p.id) {
            self.profiles[i] = p;
        } else {
            self.profiles.push(p);
        }
        Ok(())
    }
    pub fn remove(&mut self, id: &str) {
        self.profiles.retain(|p| p.id != id);
        self.defaults.retain(|_, value| value != id);
    }
}
pub fn private_dir(path: &Path) -> Result<()> {
    fs::create_dir_all(path)?;
    fs::set_permissions(path, fs::Permissions::from_mode(0o700))?;
    Ok(())
}
pub fn private_json<T: Serialize>(path: &Path, value: &T) -> Result<()> {
    private_dir(path.parent().context("缺少状态目录")?)?;
    crate::filesystem::atomic_json(path, &serde_json::to_value(value)?)?;
    fs::set_permissions(path, fs::Permissions::from_mode(0o600))?;
    Ok(())
}
