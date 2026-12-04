use gpui::{
    App, Application, Bounds, Context, Window, WindowBounds, WindowOptions, div, prelude::*, px,
    rgb, size,
};
use gpui::{ObjectFit, StyledImage, img};
mod account_ui;
mod appearance;
mod artwork;
mod banner;
#[cfg(test)]
mod install_tests;
mod launch_ui;
mod lifecycle;
mod playtime_ui;
#[cfg(test)]
mod progress_tests;
#[cfg(test)]
mod state_tests;
mod system_font;
#[cfg(test)]
mod task_state_tests;
mod text_input;
mod theme;
use std::{
    collections::HashMap,
    ops::{Deref, DerefMut},
    path::PathBuf,
    sync::{Arc, Mutex, mpsc},
    time::{Duration, Instant},
};

use hoyo_center_core::{Availability, Event, Game};
#[derive(Clone, Copy, PartialEq, Debug)]
enum Operation {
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
struct Updater {
    account: account_ui::AccountUi,
    launch: launch_ui::LaunchUi,
    root: PathBuf,
    exit_confirming: bool,
    exit_requested: bool,
    theme: theme::Theme,
    appearance: appearance::Appearance,
    games: Vec<Game>,
    selected: usize,
    page_key: String,
    pages: HashMap<String, PageState>,
}
#[derive(Default)]
struct PageState {
    repair_ready: bool,
    repair_summary: Option<String>,
    completion_notice: Option<String>,
    install_reading: bool,
    install_epoch: u64,
    install_plan: Option<InstallPlan>,
    install_state: Option<String>,
    install_retry: Option<String>,
    install_confirming: Option<Operation>,
    picking_path: bool,
    selected_path: Option<PathBuf>,
    querying: bool,
    /// Bumped whenever the installed state changes, so a query started earlier
    /// cannot publish a version answer that is already out of date.
    availability_epoch: u64,
    query_epoch: u64,
    /// Refresh requested while a query was still running; replayed when it ends.
    refresh_after_query: bool,
    busy: bool,
    release: Option<Availability>,
    predownload: Option<Availability>,
    confirming: Option<Operation>,
    status: String,
    progress: Option<Progress>,
    active: Option<Operation>,
}
impl Deref for Updater {
    type Target = PageState;
    fn deref(&self) -> &PageState {
        self.pages.get(&self.page_key).expect("page exists")
    }
}
impl DerefMut for Updater {
    fn deref_mut(&mut self) -> &mut PageState {
        self.pages.get_mut(&self.page_key).expect("page exists")
    }
}
#[derive(Clone)]
struct Progress {
    phase: String,
    completed: u64,
    total: u64,
    unit: String,
    speed_bps: f64,
    reused_bytes: u64,
    received: Instant,
    activity: Option<String>,
    activity_progress: Option<Box<Progress>>,
}
impl Progress {
    fn from_event(event: Event) -> Option<Self> {
        let (phase, completed, total, unit) =
            (event.phase?, event.completed?, event.total?, event.unit?);
        if !["prepare", "download", "verify", "install", "repair"].contains(&phase.as_str())
            || !["bytes", "chunks"].contains(&unit.as_str())
            || (total > 0 && completed > total)
        {
            return None;
        }
        let speed_bps = event.speed_bps.unwrap_or(0.);
        let reused_bytes = event.reused_bytes.unwrap_or(0);
        if !speed_bps.is_finite() || speed_bps < 0. || reused_bytes > completed {
            return None;
        }
        Some(Self {
            phase,
            completed,
            total,
            unit,
            speed_bps,
            reused_bytes,
            received: Instant::now(),
            activity: None,
            activity_progress: None,
        })
    }
    fn visible_stage(&self) -> &Self {
        self.activity_progress.as_deref().unwrap_or(self)
    }
    fn fraction(&self) -> f32 {
        if self.total == 0 || self.unit != "bytes" {
            0.
        } else {
            (self.completed as f64 / self.total as f64).clamp(0., 1.) as f32
        }
    }
    fn speed(&self, now: Instant) -> f64 {
        if self.phase != "download"
            || self.activity.is_some()
            || now.duration_since(self.received) > Duration::from_secs(1)
        {
            0.
        } else {
            self.speed_bps
        }
    }
    fn label(&self) -> String {
        let phase = match self.phase.as_str() {
            "download" => "正在下载",
            "verify" => "正在校验资源",
            "install" => "正在安装更新",
            "repair" => "正在修复游戏文件",
            _ => "正在准备资源",
        };
        if self.unit != "bytes" {
            return format!("{phase}…");
        }
        let detail = if self.total == 0 {
            format!(
                "已获取 {} · 总大小待确认",
                format_bytes(self.completed as f64)
            )
        } else {
            format!(
                "{:.1}% · {} / {}",
                self.fraction() * 100.,
                format_bytes(self.completed as f64),
                format_bytes(self.total as f64)
            )
        };
        let speed = if self.phase == "download" {
            format!(" · {}/s", format_bytes(self.speed(Instant::now())))
        } else {
            String::new()
        };
        let reused = if self.reused_bytes > 0 {
            format!(" · 缓存复用 {}", format_bytes(self.reused_bytes as f64))
        } else {
            String::new()
        };
        let activity = match self.activity.as_deref() {
            Some("install") => " · 正在安装",
            Some("verify") => " · 正在校验",
            _ => "",
        };
        format!("{phase} {detail}{speed}{reused}{activity}")
    }
}
/// Vertical gradient from the page background at `from` alpha to `to` alpha, used to dissolve
/// artwork into the page instead of cutting it off.
fn fade(background: u32, from: u32, to: u32) -> gpui::Background {
    gpui::linear_gradient(
        180.,
        gpui::linear_color_stop(gpui::rgba((background << 8) | from), 0.),
        gpui::linear_color_stop(gpui::rgba((background << 8) | to), 1.),
    )
}
fn install_category_label(field: &str) -> String {
    match field {
        "game" => "游戏本体".into(),
        "zh-cn" => "中文语音".into(),
        "en-us" => "英语语音".into(),
        "ja-jp" => "日语语音".into(),
        "ko-kr" => "韩语语音".into(),
        other => other.into(),
    }
}
fn format_bytes(value: f64) -> String {
    let (value, unit) = if value >= 1073741824. {
        (value / 1073741824., "GiB")
    } else if value >= 1048576. {
        (value / 1048576., "MiB")
    } else if value >= 1024. {
        (value / 1024., "KiB")
    } else {
        (value, "B")
    };
    format!("{value:.1} {unit}")
}
fn merge_progress(current: &mut Option<Progress>, next: Progress) {
    if let Some(previous) = current.as_mut() {
        if next.phase == "download" && next.total > 0 && next.completed == next.total {
            if previous.phase == "install"
                || previous.phase == "verify"
                || previous.phase == "repair"
            {
                return;
            }
            if let Some(stage) = previous.activity_progress.take() {
                *current = Some(*stage);
                return;
            }
        }
        if previous.phase == "download"
            && next.phase != "download"
            && (previous.total == 0 || previous.completed < previous.total)
        {
            previous.activity = Some(next.phase.clone());
            previous.activity_progress = Some(Box::new(next));
            return;
        }
    }
    *current = Some(next);
}
// The runner is an in-process Rust service; windows never own backend tasks.
struct Services {
    runtime: tokio::runtime::Runtime,
    engine: Arc<hoyo_center_core::Engine>,
    desktop: hoyo_center_core::desktop::Desktop,
}
static SERVICES: std::sync::OnceLock<Services> = std::sync::OnceLock::new();
fn bridge_with_path(
    root: PathBuf,
    operation: Operation,
    code: Option<String>,
    progress: Arc<Mutex<Option<Progress>>>,
    path: Option<PathBuf>,
) -> Result<Vec<Event>, String> {
    bridge_arguments(
        root,
        operation,
        code,
        progress,
        path.into_iter().map(|p| p.into_os_string()).collect(),
    )
}
fn bridge_arguments(
    root: PathBuf,
    operation: Operation,
    code: Option<String>,
    progress: Arc<Mutex<Option<Progress>>>,
    arguments: Vec<std::ffi::OsString>,
) -> Result<Vec<Event>, String> {
    bridge_arguments_stream(root, operation, code, progress, arguments, None, None)
}
fn bridge_arguments_stream(
    _root: PathBuf,
    operation: Operation,
    code: Option<String>,
    progress: Arc<Mutex<Option<Progress>>>,
    arguments: Vec<std::ffi::OsString>,
    availability: Option<mpsc::Sender<Event>>,
    _timeout_override: Option<Duration>,
) -> Result<Vec<Event>, String> {
    let services = SERVICES.get().ok_or("Rust 后台服务尚未启动")?;
    let op = match operation {
        Operation::List => hoyo_center_core::Operation::List,
        Operation::Availability => hoyo_center_core::Operation::Availability,
        Operation::Check => hoyo_center_core::Operation::Check,
        Operation::Apply => hoyo_center_core::Operation::Apply,
        Operation::Precheck => hoyo_center_core::Operation::Precheck,
        Operation::Predownload => hoyo_center_core::Operation::Predownload,
        Operation::SetPath => hoyo_center_core::Operation::SetPath,
        Operation::InstallPreview => hoyo_center_core::Operation::InstallPreview,
        Operation::InstallApply => hoyo_center_core::Operation::InstallApply,
        Operation::InstallStatus => hoyo_center_core::Operation::InstallStatus,
        Operation::InstallRetry => hoyo_center_core::Operation::InstallRetry,
        Operation::RepairCheck => hoyo_center_core::Operation::RepairCheck,
        Operation::RepairApply => hoyo_center_core::Operation::RepairApply,
    };
    let mut command = hoyo_center_core::Command::new(op, code.clone());
    if matches!(operation, Operation::SetPath | Operation::InstallPreview) {
        command.path = arguments.first().map(PathBuf::from);
    }
    if matches!(operation, Operation::InstallApply | Operation::InstallRetry) {
        command.plan_id = arguments.first().map(|s| s.to_string_lossy().into_owned());
        command.plan_digest = arguments.get(1).map(|s| s.to_string_lossy().into_owned());
    }
    let desktop = services.desktop.clone();
    let name = code.clone().unwrap_or_default();
    let sink: hoyo_center_core::Sink = Arc::new(move |event| {
        if event.kind == "progress" {
            if let Some(value) = Progress::from_event(event.clone()) {
                merge_progress(&mut progress.lock().expect("progress lock"), value);
            }
            if op.writes() {
                *desktop.status.lock().unwrap() = format!(
                    "{} · {} · {:.1}%",
                    hoyo_center_core::config::info(&name)
                        .map(|i| i.0)
                        .unwrap_or(&name),
                    match event.phase.as_deref() {
                        Some("install") => "安装",
                        Some("verify") => "校验",
                        Some("repair") => "修复",
                        _ => "下载",
                    },
                    event.completed.unwrap_or(0) as f64 / event.total.unwrap_or(1).max(1) as f64
                        * 100.
                );
            }
        } else if event.kind == "availability"
            && let Some(tx) = &availability
        {
            let _ = tx.send(event);
        }
    });
    let result = services
        .runtime
        .block_on(services.engine.execute(command, sink));
    if op.writes() || op == hoyo_center_core::Operation::RepairCheck {
        let message = match &result {
            Ok(events) => events
                .last()
                .and_then(|e| e.user_message.clone())
                .unwrap_or("任务已结束".into()),
            Err(_) => "任务未完成，请打开应用查看并重试；已下载资源已保留".into(),
        };
        *services.desktop.status.lock().unwrap() =
            format!("{} · {message}", code.as_deref().unwrap_or(""));
        if result.is_err() {
            let event = hoyo_center_core::Event {
                kind: "result".into(),
                ok: Some(false),
                user_message: Some(message.clone()),
                ..Default::default()
            };
            let _ = hoyo_center_core::filesystem::atomic_json(
                &services
                    .engine
                    .config
                    .work
                    .join("task-results")
                    .join(format!("{}.json", code.as_deref().unwrap_or("unknown"))),
                &serde_json::to_value(event).unwrap(),
            );
        }
        let desktop = services.desktop.clone();
        let code = code.clone().unwrap_or_default();
        services.runtime.spawn(async move {
            if let Err(error) = desktop.notify(&code, &message).await {
                eprintln!("系统通知不可用: {error}");
            }
        });
    }
    result.map_err(|error| {
        let detail = format!("{error:#}");
        let log = services.engine.config.work.join("logs/rust-backend.log");
        if let Some(parent) = log.parent() {
            let _ = std::fs::create_dir_all(parent);
        }
        use std::io::Write;
        if let Ok(mut f) = std::fs::OpenOptions::new()
            .append(true)
            .create(true)
            .open(log)
        {
            let _ = writeln!(f, "{:?}: {detail}", operation);
        }
        let first = error.to_string();
        if first.chars().any(|c| ('一'..='鿿').contains(&c)) {
            first.split(':').next().unwrap_or(&first).to_owned()
        } else {
            "暂时无法完成操作，请检查安装位置和网络后重试；详细原因已保存到日志。".into()
        }
    })
}
#[derive(Clone)]
struct InstallPlan {
    code: String,
    id: String,
    digest: String,
    version: String,
    target: String,
    categories: serde_json::Value,
    space: serde_json::Value,
}
impl InstallPlan {
    fn from_event(event: &Event) -> Option<Self> {
        let plan = Self {
            code: event.code.clone()?,
            id: event.plan_id.clone()?,
            digest: event.plan_digest.clone()?,
            version: event.version.clone()?,
            target: event.target.clone()?,
            categories: event.categories.clone().unwrap_or(serde_json::Value::Null),
            space: event.space_by_fs.clone().unwrap_or(serde_json::Value::Null),
        };
        if [
            &plan.code,
            &plan.id,
            &plan.digest,
            &plan.version,
            &plan.target,
        ]
        .iter()
        .any(|v| v.is_empty())
        {
            return None;
        }
        Some(plan)
    }
    fn matches(&self, event: &Event) -> bool {
        event.code.as_deref() == Some(&self.code)
            && event.plan_id.as_deref() == Some(&self.id)
            && event.plan_digest.as_deref() == Some(&self.digest)
    }
    fn summary(&self) -> String {
        let content = match self.categories.as_array() {
            Some(items) => {
                let names: Vec<String> = items
                    .iter()
                    .filter_map(|item| {
                        item.as_str()
                            .or_else(|| item.get("matching_field").and_then(|v| v.as_str()))
                    })
                    .map(install_category_label)
                    .collect();
                if names.is_empty() {
                    "恢复状态未提供分类；将按原确认计划重试".into()
                } else {
                    names.join("、")
                }
            }
            None => "恢复状态未提供分类；将按原确认计划重试".into(),
        };
        let space = match self.space.as_array().and_then(|items| items.first()) {
            Some(fs) => {
                let read =
                    |key: &str| format_bytes(fs.get(key).and_then(|v| v.as_f64()).unwrap_or(0.));
                format!(
                    "网络 {} · 安装 {} · 缓存 {} · 额外峰值 {} · 可用 {}",
                    read("network_bytes"),
                    read("installed_bytes"),
                    read("cache_bytes"),
                    read("additional_peak_bytes"),
                    read("available_bytes")
                )
            }
            None => "恢复状态未提供空间明细；执行前服务会重新检查".into(),
        };
        format!(
            "游戏 {} · 版本 {}\n目标 {}\n安装内容（含全部音频）：{}\n{}\n计划 {}",
            self.code, self.version, self.target, content, space, self.id
        )
    }
}
// Exactly one typed, identity-bound terminal is required.
fn install_terminal(
    operation: Operation,
    owner: &str,
    plan: Option<&InstallPlan>,
    events: Vec<Event>,
) -> Result<Event, String> {
    if events.len() != 1 {
        return Err("安装服务未返回唯一完整结果，请检查安装状态。".into());
    }
    let event = events.into_iter().next().unwrap();
    let kind_ok = match operation {
        Operation::InstallPreview => {
            ["install_plan", "install_unavailable"].contains(&event.kind.as_str())
        }
        Operation::InstallStatus => event.kind == "install_state",
        _ => event.kind == "install_result" && plan.is_some_and(|p| p.matches(&event)),
    };
    if !kind_ok
        || event.code.as_deref() != Some(owner)
        || (event.ok == Some(true) && event.state.as_deref() != Some("registered"))
    {
        return Err("安装响应身份或状态异常；未确认安装成功，请检查安装状态。".into());
    }
    if event.kind == "install_plan"
        && (InstallPlan::from_event(&event).is_none()
            || event.categories.as_ref().is_none_or(|v| v.is_null())
            || event.space_by_fs.as_ref().is_none_or(|v| v.is_null()))
    {
        return Err("安装预览不完整，无法确认。".into());
    }
    if event.kind == "install_result" && (event.ok.is_none() || event.state.is_none()) {
        return Err("安装结果不完整，请检查安装状态。".into());
    }
    Ok(event)
}
// Official getGameConfigs launch_configs[].installation_dir (CN snapshot).
// Do not derive folder names from internal game codes or localized display names.
fn official_install_directory(code: &str) -> Option<&'static str> {
    match code {
        "hyg" => Some("PetitPlanet Game"),
        "hk4e" => Some("Genshin Impact Game"),
        "hkrpg" => Some("Star Rail Game"),
        "nap" => Some("ZenlessZoneZero Game"),
        "bh3" => Some("Honkai Impact 3rd Game"),
        _ => None,
    }
}

impl Updater {
    fn color(&self, dark: u32) -> gpui::Rgba {
        rgb(self.theme.color(dark))
    }
    fn install_capability(&self) -> Option<&Availability> {
        self.games
            .iter()
            .find(|g| g.code == self.page_key)
            .and_then(|g| g.install_support.as_ref())
    }
    fn reduce_install(&mut self, operation: Operation, event: Event) {
        self.status = event
            .user_message
            .clone()
            .unwrap_or("安装状态已读取。".into());
        // error_code stays available for logs/tests; it is never appended to user text.
        if event.kind == "install_unavailable" {
            self.install_plan = None;
            self.install_retry = None;
            return;
        }
        self.install_state = event.state.clone();
        self.install_retry = event.retry_action.clone();
        if matches!(
            operation,
            Operation::InstallPreview | Operation::InstallStatus
        ) {
            self.install_plan = InstallPlan::from_event(&event);
        }
        if event.state.as_deref() == Some("published_unregistered") {
            self.status = format!("已发布，尚未登记（不是安装成功）。{}", self.status);
        }
        if event.ok == Some(true)
            && event.state.as_deref() == Some("registered")
            && let Some(plan) = self.install_plan.clone().filter(|p| p.matches(&event))
        {
            let installed = matches!(operation, Operation::InstallApply | Operation::InstallRetry);
            if installed && let Some(game) = self.games.iter_mut().find(|g| g.code == plan.code) {
                game.version = Some(plan.version);
                game.dir = Some(plan.target);
                game.error = None;
            }
            self.install_retry = None;
            self.install_plan = None;
            if installed {
                self.repair_ready = false;
                self.repair_summary = None;
                self.mark_completed("安装完成 · 可以启动游戏（首次启动可能需要游戏内更新）");
                self.invalidate_availability();
                self.release = None;
                self.predownload = None;
            }
        }
    }
    fn start_install(
        &mut self,
        operation: Operation,
        target: Option<PathBuf>,
        cx: &mut Context<Self>,
    ) {
        if !self.can_start(operation) {
            return;
        }
        let writing = matches!(operation, Operation::InstallApply | Operation::InstallRetry);
        if writing && self.install_confirming != Some(operation) {
            return;
        }
        let owner = self.page_key.clone();
        let plan = self.install_plan.clone();
        let arguments = match operation {
            Operation::InstallPreview => match target {
                Some(p) => vec![p.into_os_string()],
                None => return,
            },
            Operation::InstallApply | Operation::InstallRetry => match &plan {
                Some(p) => vec![p.id.clone().into(), p.digest.clone().into()],
                None => return,
            },
            Operation::InstallStatus => vec![],
            _ => return,
        };
        self.install_epoch += 1;
        let epoch = self.install_epoch;
        self.install_confirming = None;
        if writing {
            self.busy = true;
            self.completion_notice = None;
            self.active = Some(operation);
            self.progress = None;
        } else {
            self.install_reading = true;
        }
        if operation == Operation::InstallPreview {
            self.install_plan = None;
            self.install_retry = None;
            self.install_state = None;
        }
        self.status = if writing {
            "正在后台安装；可切换游戏。只有完成登记才算成功。"
        } else {
            "正在读取安装预览 / 恢复状态，不会下载或安装…"
        }
        .into();
        let root = self.root.clone();
        let progress = Arc::new(Mutex::new(None));
        let worker_progress = progress.clone();
        let worker_owner = owner.clone();
        let (sender, receiver) = mpsc::channel();
        cx.background_executor()
            .spawn(async move {
                let result = bridge_arguments(
                    root,
                    operation,
                    Some(worker_owner.clone()),
                    worker_progress,
                    arguments,
                )
                .and_then(|events| {
                    install_terminal(operation, &worker_owner, plan.as_ref(), events)
                });
                let _ = sender.send(result);
            })
            .detach();
        cx.spawn(async move |this, cx| {
            let result = loop {
                gpui::Timer::after(Duration::from_millis(100)).await;
                let latest = progress.lock().expect("progress lock").clone();
                if writing
                    && this
                        .update(cx, |this, cx| {
                            this.with_page(&owner, |this| {
                                if this.install_epoch == epoch {
                                    this.progress = latest;
                                }
                            });
                            cx.notify();
                        })
                        .is_err()
                {
                    return;
                }
                match receiver.try_recv() {
                    Ok(result) => break result,
                    Err(mpsc::TryRecvError::Empty) => {}
                    Err(_) => break Err("安装服务中断；未确认成功，请检查状态后显式重试。".into()),
                }
            };
            let _ = this.update(cx, |this, cx| {
                this.with_page(&owner, |this| {
                    if this.install_epoch != epoch {
                        return;
                    }
                    if writing {
                        this.busy = false;
                        if let Some(p) = &mut this.progress {
                            p.speed_bps = 0.;
                        }
                        this.active = None;
                    } else {
                        this.install_reading = false;
                    }
                    match result {
                        Ok(event) => {
                            this.reduce_install(operation, event);
                            if this.install_state.as_deref() == Some("registered") {
                                this.start(Operation::Availability, cx);
                            }
                        }
                        Err(error) => {
                            this.status = error;
                            this.install_retry = None;
                        }
                    }
                });
                cx.notify();
            });
        })
        .detach();
        cx.notify();
    }
    fn repair_card(&self, cx: &Context<Self>) -> impl IntoElement {
        div().p_5().rounded(px(20.)).bg(self.color(0x162234)).flex().flex_col().gap_3()
            .child(div().text_lg().child("修复游戏"))
            .child(div().text_sm().child("检查当前已安装版本；仅修复缺失或损坏的官方文件，不升级游戏，不删除截图、配置等额外文件。请先退出游戏。"))
            .child(self.button("repair-check", "检查游戏文件", self.can_start(Operation::RepairCheck), 0x79e2cf)
                .on_click(cx.listener(|this, _, _, cx| this.start(Operation::RepairCheck, cx))))
            .when_some(self.repair_summary.as_ref(), |el, summary| el.child(div().text_sm().child(summary.clone())))
            .when(self.repair_ready, |el| el.child(self.button("repair-prepare", "准备修复…", self.can_start(Operation::RepairApply), 0x79e2cf)
                .on_click(cx.listener(|this, _, _, cx| { this.confirming = Some(Operation::RepairApply); cx.notify(); }))))
            .when(self.confirming == Some(Operation::RepairApply), |el| el
                .child("确认按上方检查结果修复？优先使用缓存，仅补下载缺失资源；不会修改游戏版本。请先退出游戏。")
                .child(div().flex().gap_3()
                    .child(self.button("repair-confirm", "确认修复", self.can_start(Operation::RepairApply), 0x79e2cf)
                        .on_click(cx.listener(|this, _, _, cx| this.start(Operation::RepairApply, cx))))
                    .child(self.button("repair-cancel", "取消", !self.busy, 0xa7b5c8)
                        .on_click(cx.listener(|this, _, _, cx| { this.confirming = None; cx.notify(); })))))
    }
    fn install_card(&self, cx: &Context<Self>) -> impl IntoElement {
        let apply = self.can_start(Operation::InstallApply);
        let retry = self.can_start(Operation::InstallRetry);
        let folder_hint = official_install_directory(&self.page_key)
            .map(|name| format!("未检测到游戏时，所选位置作为父目录，安装到其下的“{name}”。"))
            .unwrap_or_else(|| "请选择已有游戏目录或新安装的父目录。".into());
        div().p_5().rounded(px(20.)).bg(self.color(0x172e34)).flex().flex_col().gap_3()
            .child(div().text_lg().child("全新安装 / 恢复安装"))
            .child(div().text_sm().child(format!("{folder_hint}检测到现有游戏则直接接入；新安装只生成预览，不立即创建目录或下载，确认后复用缓存安装。")))
            .when_some(self.install_capability(), |el, support| el.child(div().text_sm().child(format!("{}：{}", support.title, support.reason))))
            .child(div().flex().gap_3()
                .child(self.button("install-target", "选择安装位置", self.can_change_path(), 0x79e2cf)
                    .on_click(cx.listener(|this, _, _, cx| this.choose_path(cx))))
                .child(self.button("install-status", "检查安装恢复状态", self.can_start(Operation::InstallStatus), 0xa7b5c8)
                    .on_click(cx.listener(|this, _, _, cx| this.start_install(Operation::InstallStatus, None, cx)))))
            .when_some(self.install_plan.as_ref(), |el, plan| el
                .child(div().text_sm().child(plan.summary()))
                .child(div().flex().gap_3()
                    .child(self.button("install-prepare", "确认此计划…", apply, 0x79e2cf).on_click(cx.listener(move |this, _, _, cx| {
                        if apply { this.install_confirming = Some(Operation::InstallApply); cx.notify(); }
                    })))
                    .child(self.button("install-retry", "显式重试原计划…", retry, 0xa7b5c8).on_click(cx.listener(move |this, _, _, cx| {
                        if retry { this.install_confirming = Some(Operation::InstallRetry); cx.notify(); }
                    })))))
            .when_some(self.install_state.as_ref(), |el, state| el.child(div().text_sm().child(format!("安装阶段：{} · 重试动作：{}", state, self.install_retry.as_deref().unwrap_or("none")))))
            .when_some(self.install_confirming, |el, operation| el
                .child("请核对上方游戏、版本、路径、全部音频及各文件系统空间。确认按此计划安装 / 重试？服务会重新校验空间；失败保留缓存，不自动重试。")
                .child(div().flex().gap_3()
                    .child(self.button("install-confirm", "确认执行原计划", self.can_start(operation), 0x79e2cf)
                        .on_click(cx.listener(move |this, _, _, cx| this.start_install(operation, None, cx))))
                    .child(self.button("install-cancel", "取消安装确认", true, 0xa7b5c8)
                        .on_click(cx.listener(|this, _, _, cx| { this.install_confirming = None; cx.notify(); })))))
    }
    fn with_page<R>(&mut self, key: &str, f: impl FnOnce(&mut Self) -> R) -> R {
        let visible = self.page_key.clone();
        self.pages.entry(key.to_owned()).or_default();
        self.page_key = key.to_owned();
        let result = f(self);
        if visible != key {
            self.page_key = visible;
        }
        result
    }
    fn writing(&self) -> bool {
        self.pages.values().any(|p| {
            p.busy
                && matches!(
                    p.active,
                    Some(
                        Operation::Apply
                            | Operation::Predownload
                            | Operation::SetPath
                            | Operation::RepairCheck
                            | Operation::RepairApply
                            | Operation::InstallApply
                            | Operation::InstallRetry
                    )
                )
        })
    }
    fn select_game(&mut self, index: usize) {
        self.account.show = false;
        self.launch.playtime.show = false;
        self.selected = index;
        self.page_key = self.games[index].code.clone();
        self.pages.entry(self.page_key.clone()).or_default();
    }
    fn can_change_path(&self) -> bool {
        !self.launch.blocked(&self.page_key)
            && !self.pages.values().any(|p| {
                p.busy
                    && matches!(
                        p.active,
                        Some(Operation::InstallApply | Operation::InstallRetry)
                    )
            })
            && !self.install_reading
            && !self.busy
            && !self
                .pages
                .values()
                .any(|p| p.picking_path || (p.busy && p.active == Some(Operation::SetPath)))
    }
    fn configured_game(&mut self, owner: &str, games: Vec<Game>) -> bool {
        let Some(game) = games.into_iter().find(|game| game.code == owner) else {
            return false;
        };
        let Some(existing) = self.games.iter_mut().find(|game| game.code == owner) else {
            return false;
        };
        *existing = game;
        self.release = None;
        self.predownload = None;
        self.repair_ready = false;
        self.repair_summary = None;
        self.install_plan = None;
        self.install_state = None;
        self.install_confirming = None;
        self.install_retry = None;
        self.confirming = None;
        self.progress = None;
        self.completion_notice = None;
        self.active = None;
        true
    }
    fn choose_path(&mut self, cx: &mut Context<Self>) {
        if !self.can_change_path() || self.page_key.is_empty() {
            return;
        }
        let owner = self.page_key.clone();
        self.picking_path = true;
        let prompt = cx.prompt_for_paths(gpui::PathPromptOptions {
            files: false,
            directories: true,
            multiple: false,
            prompt: Some("选择已有游戏文件夹或新安装的父文件夹".into()),
        });
        cx.spawn(async move |this, cx| {
            let result = prompt.await;
            let _ = this.update(cx, |this, cx| {
                this.with_page(&owner, |this| {
                    this.picking_path = false;
                    match result {
                        Ok(Ok(Some(paths))) => {
                            if let Some(path) = paths.into_iter().next() {
                                this.selected_path = Some(path);
                                this.start(Operation::SetPath, cx);
                            }
                        }
                        Ok(Ok(None)) => {}
                        _ => {
                            this.status =
                                "无法打开目录选择器，请检查桌面文件选择服务后重试。".into()
                        }
                    }
                });
                cx.notify();
            });
        })
        .detach();
        cx.notify();
    }
    fn can_start(&self, operation: Operation) -> bool {
        if self.launch.blocked(&self.page_key)
            && matches!(
                operation,
                Operation::Apply
                    | Operation::Check
                    | Operation::RepairCheck
                    | Operation::RepairApply
                    | Operation::SetPath
                    | Operation::InstallApply
                    | Operation::InstallRetry
            )
        {
            return false;
        }
        if matches!(operation, Operation::RepairCheck | Operation::RepairApply) {
            return self
                .games
                .iter()
                .find(|g| g.code == self.page_key)
                .is_some_and(|g| g.dir.is_some() && g.version.is_some() && g.error.is_none())
                && !self.busy
                && !self.install_reading
                && !self.picking_path
                && !self.writing()
                && (operation != Operation::RepairApply || self.repair_ready);
        }
        if operation == Operation::InstallPreview
            && self.install_capability().is_some_and(|s| !s.available)
        {
            return false;
        }
        if matches!(
            operation,
            Operation::InstallPreview | Operation::InstallStatus
        ) {
            return !self.install_reading
                && !self.picking_path
                && !self.busy
                && !self.page_key.is_empty();
        }
        if matches!(operation, Operation::InstallApply | Operation::InstallRetry) {
            return !self.writing()
                && !self.busy
                && !self.querying
                && !self.install_reading
                && !self.picking_path
                && self.install_plan.is_some()
                && (operation != Operation::InstallApply
                    || self
                        .install_plan
                        .as_ref()
                        .is_some_and(|p| !p.categories.is_null() && !p.space.is_null())
                        && matches!(self.install_state.as_deref(), None | Some("planned")))
                && (operation != Operation::InstallRetry
                    || self.install_retry.as_deref().is_some_and(|a| {
                        ["download", "verify", "publish", "register"].contains(&a)
                    }));
        }
        // Version queries do not share files with install-status reads. The startup
        // install-status task must never swallow the initial automatic version check.
        if (self.install_reading && operation != Operation::Availability) || self.picking_path {
            return false;
        }
        if operation == Operation::SetPath {
            return self.can_change_path();
        }
        if self.active == Some(Operation::SetPath) && self.busy {
            return false;
        }
        if matches!(operation, Operation::Check | Operation::Apply)
            && self
                .games
                .iter()
                .find(|game| game.code == self.page_key)
                .is_some_and(|game| game.error.is_some())
        {
            return false;
        }
        if operation == Operation::Availability {
            return !self.querying;
        }
        if self.busy {
            return false;
        }
        if matches!(operation, Operation::Apply | Operation::Predownload) && self.writing() {
            return false;
        }
        match operation {
            Operation::Check | Operation::Apply => {
                self.release.as_ref().is_some_and(|a| a.available)
            }
            Operation::Precheck | Operation::Predownload => {
                self.predownload.as_ref().is_some_and(|a| a.available)
            }
            _ => true,
        }
    }
    fn start(&mut self, operation: Operation, cx: &mut Context<Self>) {
        if operation == Operation::Availability && self.defer_query_while_running() {
            return;
        }
        if !self.can_start(operation) {
            return;
        }
        if matches!(
            operation,
            Operation::Apply | Operation::Predownload | Operation::RepairApply
        ) && self.confirming != Some(operation)
        {
            return;
        }
        let code = if self.page_key.is_empty() {
            None
        } else {
            Some(self.page_key.clone())
        };
        if operation == Operation::RepairCheck {
            self.repair_ready = false;
            self.repair_summary = None;
        }
        if matches!(operation, Operation::Apply | Operation::SetPath) {
            self.repair_ready = false;
            self.repair_summary = None;
        }
        let owner = self.page_key.clone();
        let target_version = self.release.as_ref().and_then(|a| a.version.clone());
        if operation != Operation::List && code.is_none() {
            return;
        }
        if operation == Operation::Availability {
            self.begin_query();
        } else {
            self.busy = true;
            self.completion_notice = None;
            self.active = Some(operation);
            self.progress = None;
            self.confirming = None;
        }
        if matches!(operation, Operation::List | Operation::Availability) {
            self.release = None;
            self.predownload = None;
        }
        if operation != Operation::Availability
            || (!self.busy && self.completion_notice.is_none() && self.repair_summary.is_none())
        {
            self.status = match operation {
                Operation::List => "正在读取你的游戏…",
                Operation::Availability => "正在检查正式版本与预下载是否开放…",
                Operation::Check => "正在准备正式更新，不会修改游戏…",
                Operation::Precheck => "正在准备预下载，不会修改游戏…",
                Operation::Apply => {
                    "正在后台安装更新，优先复用预下载缓存；仅补下载缺失资源，可切换游戏…"
                }
                Operation::Predownload => "正在预下载，只保存到缓存，不影响当前游戏…",
                Operation::SetPath => "正在识别所选文件夹中的游戏…",
                Operation::RepairCheck => "正在校验当前版本的游戏文件，不会修改游戏；可切换游戏…",
                Operation::RepairApply => "正在修复缺失或损坏文件，不升级游戏；可切换游戏…",
                _ => return,
            }
            .into();
        }
        let root = self.root.clone();
        let path = if operation == Operation::SetPath {
            self.selected_path.take()
        } else {
            None
        };
        let progress = Arc::new(Mutex::new(None));
        let worker_progress = progress.clone();
        let (sender, receiver) = mpsc::channel();
        let (availability_sender, availability_receiver) = mpsc::channel();
        cx.background_executor()
            .spawn(async move {
                let result = if operation == Operation::SetPath {
                    bridge_with_path(root, operation, code, worker_progress, path)
                } else {
                    bridge_arguments_stream(
                        root,
                        operation,
                        code,
                        worker_progress,
                        Vec::new(),
                        Some(availability_sender),
                        None,
                    )
                };
                let _ = sender.send(result);
            })
            .detach();
        cx.spawn(async move |this, cx| {
            let result = loop {
                gpui::Timer::after(Duration::from_millis(100)).await;
                while let Ok(event) = availability_receiver.try_recv() {
                    if this.update(cx, |this, cx| {
                        this.with_page(&owner, |this| this.accept_availability(event));
                        cx.notify();
                    }).is_err() { return; }
                }
                let latest = progress.lock().expect("progress lock").clone();
                if let Some(latest) = latest
                    && this.update(cx, |this, cx| { this.with_page(&owner, |this| { if operation != Operation::Availability { this.progress = Some(latest); } }); cx.notify(); }).is_err() { return; }
                match receiver.try_recv() {
                    Ok(result) => break result,
                    Err(mpsc::TryRecvError::Empty) => {},
                    Err(mpsc::TryRecvError::Disconnected) => break Err("更新服务已中断，请重试；已下载资源会保留。".into()),
                }
            };
            let _ = this.update(cx, |this, cx| {
                this.with_page(&owner, |this| {
                if operation == Operation::Availability { this.querying = false; }
                else {
                    this.busy = false;
                    this.active = None;
                    if let Some(progress) = &mut this.progress { progress.speed_bps = 0.; }
                }
                let mut follow = None;
                // Drop stale errors and fallback cards as well as stale version events.
                if operation == Operation::Availability && !this.query_current() {
                    this.refresh_after_query = false;
                    this.start(Operation::Availability, cx);
                    return;
                }
                if operation == Operation::Availability && this.refresh_after_query {
                    this.refresh_after_query = false;
                    follow = Some(Operation::Availability);
                }
                match result {
                    Err(error) => { if operation != Operation::Availability || !this.busy { this.status = error; } },
                    Ok(events) => {
                        let mut complete = false;
                        for event in events {
                            match event.kind.as_str() {
                                "completion" => {if let Some(code)=event.code.as_ref(){this.with_page(code,|this|{this.completion_notice=event.user_message.clone();});}}
                                "games" => {
                                    this.games = event.games;
                                    this.selected = this.games.iter().position(|g| g.code == this.page_key).unwrap_or(0);
                                    if !this.games.is_empty() { this.select_game(this.selected); }
                                    this.status = "请选择游戏，查看更新与预下载状态。".into();
                                    if !this.games.is_empty() { follow = Some(Operation::Availability); }
                                    this.start_install(Operation::InstallStatus, None, cx);
                                    complete = true;
                                }
                                "install_target" => {
                                    complete = true;
                                    this.invalidate_availability();
                                    this.install_plan = None;
                                    this.install_retry = None;
                                    this.install_state = None;
                                    this.completion_notice = None;
                                    if let Some(target) = event.target {
                                        this.start_install(Operation::InstallPreview, Some(PathBuf::from(target)), cx);
                                    } else { this.status = "无法识别安装位置，请重新选择。".into(); }
                                }
                                "configured" => {
                                    complete = true;
                                    if this.configured_game(&owner, event.games) {
                                        this.status = event.user_message.unwrap_or("安装路径已保存。".into());
                                        this.invalidate_availability();
                                        follow = Some(Operation::Availability);
                                    } else { this.status = "路径保存响应异常，请重新检查游戏列表。".into(); }
                                }
                                "availability" => {
                                    this.accept_availability(event); complete = true;
                                }
                                "result" => {
                                    complete = true;
                                    this.status = event.user_message.unwrap_or("操作未完成，请稍后重试。".into());
                                    if event.ok == Some(true) {
                                        if operation == Operation::RepairCheck {
                                            this.repair_ready = event.repair_needed == Some(true);
                                            this.repair_summary = Some(this.status.clone());
                                            if !this.repair_ready { let message = this.status.clone(); this.mark_completed(&message); }
                                        }
                                        if operation == Operation::RepairApply {
                                            this.repair_ready = false;
                                            this.repair_summary = None;
                                            this.mark_completed("游戏修复完成 · 文件校验通过，可以启动游戏");
                                        }
                                        if operation == Operation::Check { this.confirming = Some(Operation::Apply); }
                                        if operation == Operation::Precheck { this.confirming = Some(Operation::Predownload); }
                                        if operation == Operation::Apply {
                                            if let Some(game) = this.games.iter_mut().find(|g| g.code == owner) { game.version = target_version.clone(); }
                                            if let Some(release) = &mut this.release {
                                                release.available = false; release.title = "已下载 · 已是最新".into();
                                                release.reason = "更新已下载并安装完成，可以直接游玩。".into();
                                            }
                                            this.mark_completed("更新完成 · 可以启动游戏");
                                            this.invalidate_availability();
                                            follow = Some(Operation::Availability);
                                        }
                                        if operation == Operation::Predownload {
                                            if let Some(pre) = &mut this.predownload {
                                                pre.available = false; pre.title = "已下载".into();
                                                pre.reason = "资源已下载并校验；仅缓存，未安装、未修改游戏版本。".into();
                                            }
                                            this.mark_completed("预下载完成 · 资源已缓存，尚未安装");
                                            this.invalidate_availability();
                                        }
                                    }
                                }
                                _ => {}
                            }
                        }
                        if !complete { this.status = "未能获取完整结果，请重试。".into(); }
                    }
                }
                if operation == Operation::Availability && this.release.is_none() {
                    let unavailable = Availability { available: false, version: None, title: "暂时无法检查".into(),
                        reason: "未能获取版本信息，请检查网络后重新检查。".into(), cache_complete: None };
                    this.release = Some(unavailable.clone());
                    this.predownload = Some(unavailable);
                }
                if let Some(operation) = follow { this.start(operation, cx); }
                });
                cx.notify();
            });
        }).detach();
        cx.notify();
    }
    /// Queue a refresh instead of dropping it when a query is already running.
    fn defer_query_while_running(&mut self) -> bool {
        if !self.querying {
            return false;
        }
        self.refresh_after_query = true;
        true
    }
    fn begin_query(&mut self) {
        self.querying = true;
        self.query_epoch = self.availability_epoch;
    }
    fn query_current(&self) -> bool {
        self.query_epoch == self.availability_epoch
    }
    /// Ignore an answer whose version state was already replaced by an install or path change.
    fn accept_availability(&mut self, event: Event) {
        if !self.query_current() {
            return;
        }
        self.receive_availability(event);
    }
    fn invalidate_availability(&mut self) {
        self.availability_epoch = self.availability_epoch.wrapping_add(1);
    }
    fn update_confirm_label(&self) -> &'static str {
        match self.release.as_ref().and_then(|a| a.cache_complete) {
            Some(true) => "确认从缓存安装",
            Some(false) => "确认下载并安装",
            None => "确认安装（缓存待核对）",
        }
    }
    fn update_confirm_message(&self) -> &'static str {
        match self.release.as_ref().and_then(|a| a.cache_complete) {
            Some(true) => {
                "资源已缓存。确认从缓存安装更新？安装时仍会校验，损坏资源才补下载。请先退出游戏。"
            }
            Some(false) => {
                "资源未缓存完整。确认补下载缺失资源并安装更新？已有缓存会复用，请先退出游戏。"
            }
            None => "缓存状态尚未确认。确认安装更新？会先复用缓存，必要时补下载。请先退出游戏。",
        }
    }
    fn mark_completed(&mut self, message: &str) {
        self.completion_notice = Some(message.into());
        self.status = message.into();
    }
    fn receive_availability(&mut self, event: Event) {
        self.release = event.release;
        self.predownload = event.predownload;
        if !self.busy && self.completion_notice.is_none() && self.repair_summary.is_none() {
            self.status = if event.cache_pending == Some(true) {
                "版本已查到，正在后台核对缓存；大量旧分片将自动打包，可切换游戏。"
            } else {
                "版本信息已更新，请选择需要的操作。"
            }
            .into();
        }
    }
    fn button(
        &self,
        id: &'static str,
        label: &'static str,
        active: bool,
        color: u32,
    ) -> gpui::Stateful<gpui::Div> {
        div()
            .id(id)
            .px_5()
            .py_3()
            .rounded(px(18.))
            .text_sm()
            .bg(if active {
                rgb(color)
            } else {
                self.color(0x263243)
            })
            .text_color(if active {
                rgb(0x0c1724)
            } else {
                self.color(0x8996a8)
            })
            .when(active, |el| el.cursor_pointer().hover(|s| s.opacity(0.85)))
            .child(label)
    }
    fn card(&self, pre: bool, cx: &Context<Self>) -> impl IntoElement {
        let availability = if pre {
            &self.predownload
        } else {
            &self.release
        };
        let color = if pre { 0xb6a0ff } else { 0x79e2cf };
        let operation = if pre {
            Operation::Precheck
        } else {
            Operation::Check
        };
        let enabled = self.can_start(operation) && self.confirming.is_none();
        let missing = self
            .games
            .get(self.selected)
            .is_none_or(|g| g.error.is_some());
        let title = availability
            .as_ref()
            .map(|a| a.title.as_str())
            .unwrap_or(if missing {
                "未安装或未配置"
            } else if self.querying {
                "正在检查版本…"
            } else {
                "等待检查"
            });
        let reason = availability
            .as_ref()
            .map(|a| a.reason.as_str())
            .unwrap_or(if missing {
                "请先配置有效的游戏安装位置。"
            } else {
                "正在获取版本信息；检查完成后显示是否可下载。"
            });
        div()
            .flex_1()
            .min_w_0()
            .p_6()
            .rounded(px(28.))
            .bg(self.color(if pre { 0x231e37 } else { 0x172e34 }))
            .border_1()
            .border_color(self.color(if pre { 0x514276 } else { 0x2b615d }))
            .flex()
            .flex_col()
            .gap_4()
            .child(div().text_xs().text_color(self.color(color)).child(if pre {
                "仅缓存资源 / 不安装"
            } else {
                "立即体验 / 正式版本"
            }))
            .child(
                div()
                    .text_2xl()
                    .font_weight(gpui::FontWeight::BOLD)
                    .child(if pre {
                        "版本预下载"
                    } else {
                        "游戏更新"
                    }),
            )
            .child(
                div()
                    .text_lg()
                    .text_color(self.color(color))
                    .child(title.to_owned()),
            )
            .child(div().text_sm().child(format!(
                    "目标版本  {}",
                    availability
                        .as_ref()
                        .and_then(|a| a.version.as_deref())
                        .unwrap_or("—")
                )))
            .child(
                div()
                    .min_h(px(74.))
                    .text_sm()
                    .text_color(self.color(0xc0cad9))
                    .child(reason.to_owned()),
            )
            .child(
                div()
                    .text_xs()
                    .text_color(self.color(0x9aabba))
                    .child(if pre {
                        "只存入缓存 · 不安装 · 不改变当前版本"
                    } else {
                        "下载并安装 · 会更新游戏文件与版本"
                    }),
            )
            .child(
                self.button(
                    if pre { "predownload" } else { "update" },
                    if title.starts_with("已下载") {
                        "已下载"
                    } else if !pre
                        && self.release.as_ref().and_then(|a| a.cache_complete) == Some(true)
                    {
                        "准备从缓存安装"
                    } else if pre {
                        "准备预下载"
                    } else {
                        "准备安装更新"
                    },
                    enabled,
                    color,
                )
                .on_click(cx.listener(move |this, _, _, cx| {
                    if enabled {
                        this.start(operation, cx);
                    }
                })),
            )
    }
}
impl Render for Updater {
    fn render(&mut self, window: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let game = self.games.get(self.selected).cloned();
        div().size_full().relative().flex().bg(self.color(0x1c2a40)).text_color(self.color(0xe5edf7)).font_family(system_font::family())
            .child(div().w(px(220.)).h_full().flex_shrink_0().flex().flex_col().p_5().gap_3().bg(gpui::linear_gradient(90., gpui::linear_color_stop(self.color(0x111b2b), 0.), gpui::linear_color_stop(self.color(0x1c2a40), 1.)))
                .child(div().flex().items_center().gap_3()
                    .child(img(artwork::app_icon()).size(px(44.)).rounded(px(14.)).flex_shrink_0())
                    .child(div().text_sm().font_weight(gpui::FontWeight::BOLD).child("HOYO CENTER")))
                .child(div().text_xs().text_color(self.color(0x92a6bb)).mb_5().child("你的游戏，随时就绪"))

                .children(self.games.iter().enumerate().map(|(index, game)| {
                    div().id(index).p_3().rounded(px(20.)).flex().items_center().gap_3()
                        .bg(self.color(if index == self.selected { 0x22374a } else { 0x162234 }))
                        .border_1().border_color(if index == self.selected && self.theme.is_light() {rgb(0x69baa9)} else {self.color(if index == self.selected { 0x22374a } else { 0x162234 })})
                        .when(index == self.selected && self.theme.is_light(), |el| el.text_color(rgb(0x07584d)))
                        .when_some(artwork::image(&game.code, false), |el, image| el.child(img(image).size(px(40.)).flex_shrink_0().rounded(px(14.)).object_fit(ObjectFit::Cover)))
                        .child(div().flex_1().min_w_0().flex().flex_col().gap_2()
                            .child(game.name.clone())
                            .child(div().text_xs().text_color(self.color(0x92a6bb)).child(game.version.clone().unwrap_or("未安装".into())))
                            .when(self.pages.get(&game.code).is_some_and(|p| p.busy), |el| el.child(div().text_xs().text_color(self.color(0x79e2cf)).child("运行中"))))
                        .cursor_pointer()
                        .on_click(cx.listener(move |this, _, _, cx| {
                            if this.selected != index {
                                this.select_game(index);
                                if this.release.is_none() && !this.querying { this.start(Operation::Availability, cx); }
                                this.start_install(Operation::InstallStatus, None, cx);
                                cx.notify();
                            }
                        }))
                }))
                .child(div().flex_1())
                .child(self.account_sidebar(cx))
                .child(self.appearance_control(cx)))
            .child(div().flex_1().min_w_0().my_3().mr_3().relative().rounded(px(banner::PANEL_CORNER_EXTENT)).bg(self.color(0x0c1220)).border_1().border_color(gpui::rgba((self.theme.color(0x30405a) << 8) | 0x66)).shadow_sm().overflow_hidden()
            .when(!self.launch.playtime.show && !self.account.show, |el| el.child(div().id("content").size_full().overflow_y_scroll().px_6().pt_6().pb_8().flex().flex_col().gap_5()
                .when(self.exit_confirming, |el| el.child(div().p_5().rounded(px(20.)).bg(self.color(0x343045)).flex().flex_col().gap_3()
                    .child("任务仍在执行。退出会中断任务，保留已下载资源和恢复记录。")
                    .child(self.button("exit-confirm", "退出并中断任务", !self.exit_requested, 0xb6a0ff).on_click(cx.listener(|this,_,_,cx|{this.exit_requested=true;this.status="正在安全保存任务，完成后退出…".into();cx.notify();})))
                    .child(self.button("exit-cancel", "继续后台运行", !self.exit_requested, 0x79e2cf).on_click(cx.listener(|this,_,_,cx|{this.exit_confirming=false;cx.notify();})))))
                .child(div().w_full().h(px(318.)).flex_shrink_0().relative().overflow_hidden()
                    .when_some(game.as_ref().and_then(|g| artwork::image(&g.code, true)), |el, image| {
                        // Artwork extends behind the heading; the fade is over real image pixels,
                        // not a separate block of translucent background below a clipped image.
                        let natural = ((f32::from(window.viewport_size().width) - 282.) * 9. / 16.).max(318.);
                        el.child(img(image).w_full().h(px(natural)).object_fit(ObjectFit::Cover))
                    })
                    .child(div().absolute().bottom_0().left_0().w_full().h(px(198.)).bg(fade(self.theme.color(0x0c1220), 0, 0xff)))
                    .child(banner::corner_mask(self.theme.color(0x0c1220)))
                    .child(div().absolute().bottom_4().left_4().right_4().text_3xl().font_weight(gpui::FontWeight::BOLD)
                        .child(game.as_ref().map(|g| g.name.clone()).unwrap_or("欢迎使用".into()))))
                .child(self.launch_bar(cx))
                .when(self.page_key == "nap", |el| el.child(self.zzz_entry(cx)))
                .child(div().text_sm().text_color(self.color(0x92a6bb)).child(format!("当前安装版本  {}", game.as_ref().and_then(|g| g.version.as_deref()).unwrap_or("未安装"))))
                .child(div().flex().flex_col().gap_2()
                    .child(div().text_xs().text_color(self.color(0x92a6bb)).child(format!("安装目录  {}", game.as_ref().and_then(|g| g.dir.as_deref()).unwrap_or("尚未配置")))))
                .child(div().flex().gap_4().child(self.card(false, cx)).child(self.card(true, cx)))
                .when_some(self.confirming.filter(|op| *op != Operation::RepairApply), |el, operation| el.child(div().p_5().rounded(px(20.)).bg(self.color(0x343045)).flex().flex_col().gap_3()
                    .child(if operation == Operation::Predownload { "准备完成。确认开始预下载？仅保存缓存，可能占用较多磁盘空间，不会影响当前游戏。" } else { self.update_confirm_message() })
                    .child(div().flex().gap_3()
                        .child(self.button("confirm", if operation == Operation::Predownload { "确认预下载" } else { self.update_confirm_label() }, self.can_start(operation), if operation == Operation::Predownload { 0xb6a0ff } else { 0x79e2cf })
                            .on_click(cx.listener(move |this, _, _, cx| this.start(operation, cx))))
                        .child(self.button("cancel", "取消", !self.busy, 0xa7b5c8).on_click(cx.listener(|this, _, _, cx| { this.confirming = None; cx.notify(); }))))))
                .when(matches!(self.active, Some(Operation::Apply | Operation::Predownload | Operation::Check | Operation::Precheck | Operation::InstallApply | Operation::InstallRetry | Operation::RepairCheck | Operation::RepairApply)), |el| {
                    let color = if matches!(self.active, Some(Operation::Predownload | Operation::Precheck)) { 0xb6a0ff } else { 0x79e2cf };
                    let fraction = self.progress.as_ref().map(|p| p.visible_stage().fraction()).unwrap_or(0.);
                    el.child(div().p_5().rounded(px(20.)).bg(self.color(0x162234)).flex().flex_col().gap_3()
                        .child(if matches!(self.active, Some(Operation::Predownload | Operation::Precheck)) { "预下载进度" } else if matches!(self.active, Some(Operation::RepairCheck | Operation::RepairApply)) { "游戏修复进度" } else { "游戏更新进度" })
                        .child(div().h(px(12.)).w_full().rounded(px(6.)).bg(self.color(0x29364b))
                            .child(div().h_full().w(gpui::relative(fraction)).rounded(px(6.)).bg(self.color(color))))
                        .child(div().text_sm().text_color(self.color(0xc0cad9)).child(self.progress.as_ref().map(|p| p.visible_stage().label()).unwrap_or("正在获取资源清单…".into())))
                        .child(div().text_xs().text_color(self.color(0x92a6bb)).child("下载按资源大小统计；网速仅统计本次网络传输，缓存复用不计入网速。")))
                })
                .when_some(self.completion_notice.as_ref(), |el, notice| el.child(
                    div().p_5().rounded(px(20.)).bg(self.color(0x173b34)).flex().flex_col().gap_2()
                        .child(div().text_xl().font_weight(gpui::FontWeight::BOLD).text_color(self.color(0x79e2cf)).child(notice.clone()))
                        .child(div().text_sm().child("任务已结束，无需继续等待。此提示会保留，直到开始下一项操作。"))))
                .child(self.repair_card(cx))
                .child(self.install_card(cx))
                .when(self.writing(), |el| el.child(div().text_sm().text_color(self.color(0x92a6bb)).child("下载在后台继续，可切换游戏、检查版本；为避免缓存冲突，请等待当前任务完成后开始另一项下载。")))
                .child(div().p_4().rounded(px(20.)).bg(self.color(0x162234)).text_sm().child(self.status.clone()))
                .child(self.button("refresh", "重新检查版本", self.can_start(Operation::Availability), 0xa7b5c8).on_click(cx.listener(|this, _, _, cx| this.start(Operation::Availability, cx))))
                .child(div().text_xs().text_color(self.color(0x92a6bb)).child("预下载只缓存资源，不安装游戏。关闭窗口不会清除已下载缓存。")))
            )
            .when(self.launch.playtime.show && !self.account.show, |el| el.child(self.playtime_panel()))
            .when(self.account.show, |el| el.child(self.account_panel(cx)))
            .child(banner::panel_corner_mask(self.theme.color(0x1c2a40))))
            .child(self.appearance_overlay())
    }
}
fn main() {
    let launch_args: Vec<_> = std::env::args_os().skip(1).collect();
    if launch_args.iter().any(|a| a == "--launch") {
        use hoyo_center_core::launch::headless::{Request, notify};
        let game = launch_args
            .windows(2)
            .find(|v| v[0] == "--launch")
            .and_then(|v| v[1].to_str())
            .unwrap_or("")
            .to_owned();
        let runtime = tokio::runtime::Runtime::new().expect("启动运行时失败");
        let result = runtime.block_on(async {
            let default_data = std::env::current_exe()?
                .parent()
                .ok_or_else(|| anyhow::anyhow!("程序路径无效"))?
                .to_owned();
            Request::parse(&launch_args, default_data)?.run().await
        });
        if let Err(e) = result {
            eprintln!("启动失败：{e:#}");
            runtime.block_on(notify(&game, &format!("启动失败：{e:#}")));
            std::process::exit(1);
        }
        return;
    }
    let args: Vec<_> = std::env::args().collect();
    if args
        .get(1)
        .is_some_and(|a| a == "--launch-control" || a == "--launch-exec")
    {
        let result = (|| -> anyhow::Result<i32> {
            let dir = PathBuf::from(args.get(2).ok_or_else(|| anyhow::anyhow!("缺少会话目录"))?);
            if args[1] == "--launch-exec" {
                hoyo_center_core::launch::exec_part(
                    &dir,
                    args.get(3).ok_or_else(|| anyhow::anyhow!("缺少阶段"))?,
                )
            } else {
                tokio::runtime::Runtime::new()?
                    .block_on(hoyo_center_core::launch::control(&dir))?;
                Ok(0)
            }
        })();
        match result {
            Ok(code) => std::process::exit(code),
            Err(e) => {
                eprintln!("{e:#}");
                std::process::exit(1)
            }
        }
    }
    lifecycle::run();
}
