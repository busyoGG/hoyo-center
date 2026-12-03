use serde::{Deserialize, Serialize};
use std::{path::PathBuf, sync::Arc};
#[derive(Clone, Copy, Debug, PartialEq, Eq, Deserialize, Serialize)]
pub enum Operation {
    List,
    Availability,
    Check,
    Apply,
    Precheck,
    Predownload,
    SetPath,
    InstallPreview,
    InstallApply,
    InstallStatus,
    InstallRetry,
    RepairCheck,
    RepairApply,
}
impl Operation {
    pub fn writes(self) -> bool {
        matches!(
            self,
            Self::Apply
                | Self::Predownload
                | Self::InstallApply
                | Self::InstallRetry
                | Self::RepairApply
        )
    }
}
#[derive(Clone, Debug)]
pub struct Command {
    pub operation: Operation,
    pub code: Option<String>,
    pub path: Option<PathBuf>,
    pub plan_id: Option<String>,
    pub plan_digest: Option<String>,
}
impl Command {
    pub fn new(operation: Operation, code: Option<String>) -> Self {
        Self {
            operation,
            code,
            path: None,
            plan_id: None,
            plan_digest: None,
        }
    }
}
#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct Availability {
    pub available: bool,
    pub version: Option<String>,
    pub title: String,
    pub reason: String,
    pub cache_complete: Option<bool>,
}
#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct Game {
    pub code: String,
    pub name: String,
    pub version: Option<String>,
    pub error: Option<String>,
    pub dir: Option<String>,
    pub install_support: Option<Availability>,
}
#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct Event {
    #[serde(rename = "type")]
    pub kind: String,
    #[serde(default)]
    pub games: Vec<Game>,
    pub user_message: Option<String>,
    pub ok: Option<bool>,
    pub release: Option<Availability>,
    pub predownload: Option<Availability>,
    pub cache_pending: Option<bool>,
    pub repair_needed: Option<bool>,
    pub phase: Option<String>,
    pub completed: Option<u64>,
    pub total: Option<u64>,
    pub unit: Option<String>,
    pub speed_bps: Option<f64>,
    pub reused_bytes: Option<u64>,
    pub code: Option<String>,
    pub plan_id: Option<String>,
    pub plan_digest: Option<String>,
    pub version: Option<String>,
    pub target: Option<String>,
    pub categories: Option<serde_json::Value>,
    pub space_by_fs: Option<serde_json::Value>,
    pub state: Option<String>,
    pub error_code: Option<String>,
    pub retry_action: Option<String>,
}
impl Event {
    pub fn result(message: impl Into<String>) -> Self {
        Self {
            kind: "result".into(),
            ok: Some(true),
            user_message: Some(message.into()),
            ..Self::default()
        }
    }
}
pub type Sink = Arc<dyn Fn(Event) + Send + Sync>;
pub type TaskId = uuid::Uuid;
#[derive(Clone, Debug, Serialize, Deserialize)]
pub enum TaskState {
    Running,
    Succeeded,
    Failed,
}
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct TaskEvent {
    pub id: TaskId,
    pub code: String,
    pub operation: Operation,
    pub state: TaskState,
    pub event: Event,
}
