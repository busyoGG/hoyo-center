use super::*;
use anyhow::{Context, Result, bail};
use std::{ffi::OsString, path::PathBuf, time::Duration};

pub struct Request {
    pub game: String,
    pub profile: Option<String>,
    pub data: PathBuf,
}
impl Request {
    pub fn parse(args: &[OsString], default_data: PathBuf) -> Result<Self> {
        let mut game = None;
        let mut profile = None;
        let mut data = None;
        let mut iter = args.iter();
        while let Some(key) = iter.next() {
            let key = key.to_str().context("参数不是有效 UTF-8")?;
            let value = iter.next().context("启动参数缺少值")?;
            match key {
                "--launch" if game.is_none() => {
                    game = Some(value.to_str().context("游戏代码无效")?.to_owned())
                }
                "--profile" if profile.is_none() => {
                    profile = Some(value.to_str().context("方案 ID 无效")?.to_owned())
                }
                "--data-dir" if data.is_none() => data = Some(PathBuf::from(value)),
                _ => bail!("未知或重复参数：{key}"),
            }
        }
        let game = game.context("缺少 --launch 游戏代码")?;
        crate::config::info(&game)?;
        let data = data.unwrap_or(default_data);
        if !data.is_absolute() {
            bail!("数据目录必须使用绝对路径")
        }
        Ok(Self {
            game,
            profile,
            data,
        })
    }
    pub fn resolve(&self, store: &ProfileStore) -> Result<LaunchProfile> {
        match &self.profile {
            Some(id) => store
                .profiles
                .iter()
                .find(|p| p.game == self.game && p.id == *id),
            None => store.default_for(&self.game),
        }
        .cloned()
        .context("找不到启动方案，请在 Hoyo Center 的启动设置中保存方案")
    }
    pub async fn run(&self) -> Result<()> {
        crate::config::Config::load_existing(self.data.clone())?;
        let profile = self.resolve(&ProfileStore::load()?)?;
        LaunchManager::default()
            .start_with_notifications(&profile, &std::env::current_exe()?, true)
            .await?;
        Ok(())
    }
}

/// A bounded, best-effort notification without a GUI or action listener.
pub async fn notify(game: &str, message: &str) {
    let name = crate::config::info(game)
        .map(|g| g.0)
        .unwrap_or("Hoyo Center");
    let _ = tokio::time::timeout(Duration::from_secs(3), async {
        let conn = zbus::Connection::session().await?;
        let proxy = zbus::Proxy::new(
            &conn,
            "org.freedesktop.Notifications",
            "/org/freedesktop/Notifications",
            "org.freedesktop.Notifications",
        )
        .await?;
        let hints = std::collections::HashMap::<String, zbus::zvariant::OwnedValue>::new();
        let _: u32 = proxy
            .call(
                "Notify",
                &(
                    "Hoyo Center",
                    0u32,
                    "hoyo-center",
                    name,
                    message,
                    Vec::<String>::new(),
                    hints,
                    -1i32,
                ),
            )
            .await?;
        Ok::<_, anyhow::Error>(())
    })
    .await;
}
