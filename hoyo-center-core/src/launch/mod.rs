mod command;
mod discovery;
pub mod playtime;
pub use discovery::*;
pub mod headless;
mod import;
mod lutris_discovery;
pub use lutris_discovery::*;
mod session;
pub mod shortcut;
mod store;
pub use command::*;
pub use import::*;
pub use session::*;
pub use store::*;

use serde::{Deserialize, Serialize};
use std::{collections::BTreeMap, path::PathBuf};

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct LaunchProfile {
    pub id: String,
    pub game: String,
    pub name: String,
    pub method: LaunchMethod,
}
impl LaunchProfile {
    pub fn script(game: &str) -> Self {
        Self {
            id: uuid::Uuid::new_v4().to_string(),
            game: game.into(),
            name: "默认方案".into(),
            method: LaunchMethod::Script {
                script: PathBuf::new(),
            },
        }
    }
}
#[derive(Clone, Debug, Serialize, Deserialize)]
#[serde(tag = "kind", rename_all = "snake_case")]
pub enum LaunchMethod {
    Script { script: PathBuf },
    Compatibility(Box<Compatibility>),
}
#[derive(Clone, Debug, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct Compatibility {
    pub runner: Runner,
    pub tool: PathBuf,
    pub umu: PathBuf,
    pub prefix: PathBuf,
    pub executable: PathBuf,
    pub arguments: Vec<String>,
    pub working_directory: PathBuf,
    pub environment: BTreeMap<String, String>,
    pub wrapper: Vec<String>,
    pub gamescope: Vec<String>,
    pub gamemode: bool,
    pub mangohud: bool,
    pub mangohud_config: PathBuf,
    pub dpi: Option<u32>,
    pub dll_overrides: String,
    pub game_id: String,
    pub pre_script: Option<PathBuf>,
    pub wait_for_pre: bool,
    pub post_script: Option<PathBuf>,
}
impl Compatibility {
    pub fn new() -> Self {
        Self {
            wait_for_pre: true,
            game_id: "umu-default".into(),
            ..Default::default()
        }
    }
}
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum Runner {
    #[default]
    Wine,
    Proton,
}
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct LaunchCommand {
    pub argv: Vec<String>,
    pub cwd: PathBuf,
    pub environment: BTreeMap<String, String>,
}
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct LaunchSnapshot {
    pub profile: LaunchProfile,
    pub command: LaunchCommand,
    #[serde(default)]
    pub dpi_setup: Option<LaunchCommand>,
    pub pre: Option<LaunchCommand>,
    pub post: Option<LaunchCommand>,
    pub wait_for_pre: bool,
}
#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum LaunchState {
    Preparing,
    Starting,
    Running,
    Stopping,
    Cleaning,
    Exited,
    Failed,
    Unknown,
}
impl LaunchState {
    pub fn active(self) -> bool {
        !matches!(self, Self::Exited | Self::Failed | Self::Unknown)
    }
    pub fn label(self) -> &'static str {
        match self {
            Self::Preparing => "等待启动前脚本",
            Self::Starting => "正在启动",
            Self::Running => "运行中",
            Self::Stopping => "正在停止",
            Self::Cleaning => "正在清理",
            Self::Exited => "已退出",
            Self::Failed => "启动失败",
            Self::Unknown => "游戏状态未知",
        }
    }
}
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct LaunchSession {
    pub id: String,
    pub game: String,
    pub profile_name: String,
    pub state: LaunchState,
    pub message: String,
    pub control_unit: String,
    pub game_unit: String,
    pub pre_unit: String,
    pub post_unit: String,
    pub exit_reason: Option<String>,
    pub exit_code: Option<i32>,
    pub created: u64,
    #[serde(default)]
    pub notify_launch: bool,
}
