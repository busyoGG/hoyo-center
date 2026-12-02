use gpui::{
    App, Application, Bounds, Context, Window, WindowBounds, WindowOptions, div, prelude::*, px,
    rgb, size,
};
use gpui::{ObjectFit, StyledImage, img};
use serde::Deserialize;
mod artwork;
mod banner;
#[cfg(test)]
mod install_tests;
#[cfg(test)]
mod progress_tests;
#[cfg(test)]
mod state_tests;
#[cfg(test)]
mod task_state_tests;
use std::{
    collections::HashMap,
    io::{BufRead, BufReader},
    ops::{Deref, DerefMut},
    path::PathBuf,
    process::{Command, Stdio},
    sync::{Arc, Mutex, mpsc},
    time::{Duration, Instant},
};

#[derive(Clone, Deserialize)]
struct Game {
    code: String,
    name: String,
    version: Option<String>,
    error: Option<String>,
    #[serde(default)]
    dir: Option<String>,
    #[serde(default)]
    install_support: Option<Availability>,
}
#[derive(Clone, Deserialize)]
struct Availability {
    available: bool,
    version: Option<String>,
    title: String,
    reason: String,
}
#[derive(Clone, Deserialize)]
struct Event {
    #[serde(rename = "type")]
    kind: String,
    #[serde(default)]
    games: Vec<Game>,
    user_message: Option<String>,
    ok: Option<bool>,
    release: Option<Availability>,
    predownload: Option<Availability>,
    cache_pending: Option<bool>,
    phase: Option<String>,
    completed: Option<u64>,
    total: Option<u64>,
    unit: Option<String>,
    speed_bps: Option<f64>,
    reused_bytes: Option<u64>,
    code: Option<String>,
    plan_id: Option<String>,
    plan_digest: Option<String>,
    version: Option<String>,
    target: Option<String>,
    categories: Option<serde_json::Value>,
    space_by_fs: Option<serde_json::Value>,
    state: Option<String>,
    /// Typed diagnostic from the bridge; kept for logs/tests, never shown as user text.
    #[allow(dead_code)]
    error_code: Option<String>,
    retry_action: Option<String>,
}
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
}
impl Operation {
    fn argument(self) -> &'static str {
        match self {
            Self::List => "list",
            Self::Availability => "availability",
            Self::Check => "check",
            Self::Apply => "apply",
            Self::Precheck => "precheck",
            Self::Predownload => "predownload",
            Self::SetPath => "set-path",
            Self::InstallPreview => "install-preview",
            Self::InstallApply => "install-apply",
            Self::InstallStatus => "install-status",
            Self::InstallRetry => "install-retry",
        }
    }
}
struct Updater {
    root: PathBuf,
    games: Vec<Game>,
    selected: usize,
    page_key: String,
    pages: HashMap<String, PageState>,
}
#[derive(Default)]
struct PageState {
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
}
impl Progress {
    fn from_event(event: Event) -> Option<Self> {
        let (phase, completed, total, unit) =
            (event.phase?, event.completed?, event.total?, event.unit?);
        if !["prepare", "download", "verify", "install"].contains(&phase.as_str())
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
        })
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
            "install" => "正在下载并安装",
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
fn fade(from: u32, to: u32) -> gpui::Background {
    gpui::linear_gradient(
        180.,
        gpui::linear_color_stop(gpui::rgba((0x0c1220 << 8) | from), 0.),
        gpui::linear_color_stop(gpui::rgba((0x0c1220 << 8) | to), 1.),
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
    if next.phase != "download" {
        if let Some(previous) = current.as_mut().filter(|p| p.phase == "download") {
            previous.activity = Some(next.phase);
            return;
        }
    }
    *current = Some(next);
}
#[cfg(test)]
fn bridge(
    root: PathBuf,
    operation: Operation,
    code: Option<String>,
    progress: Arc<Mutex<Option<Progress>>>,
) -> Result<Vec<Event>, String> {
    bridge_with_path(root, operation, code, progress, None)
}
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
    root: PathBuf,
    operation: Operation,
    code: Option<String>,
    progress: Arc<Mutex<Option<Progress>>>,
    arguments: Vec<std::ffi::OsString>,
    availability: Option<mpsc::Sender<Event>>,
    timeout_override: Option<Duration>,
) -> Result<Vec<Event>, String> {
    let query_timeout = timeout_override.or_else(|| match operation {
        Operation::Availability => Some(Duration::from_secs(630)),
        Operation::List | Operation::Check | Operation::Precheck => Some(Duration::from_secs(45)),
        _ => None, // Never interrupt downloads or installation based on a query timeout.
    });
    #[cfg(unix)]
    use std::os::unix::process::CommandExt;
    let install = matches!(
        operation,
        Operation::InstallPreview
            | Operation::InstallStatus
            | Operation::InstallApply
            | Operation::InstallRetry
    );
    let mut command = Command::new("python3");
    command
        .arg("-u")
        .arg(root.join("gui_bridge.py"))
        .arg(operation.argument())
        .current_dir(&root);
    if let Some(code) = code {
        command.arg(code);
    }
    command.args(arguments);
    #[cfg(unix)]
    if query_timeout.is_some() { command.process_group(0); }
    let mut child = command
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .stdin(Stdio::null())
        .spawn()
        .map_err(|_| "无法启动更新服务，请确认 Python 已安装。".to_string())?;
    let mut events = Vec::new();
    let mut invalid = false;
    let stdout = child.stdout.take().expect("piped stdout");
    let (lines_sender, lines_receiver) = mpsc::channel();
    std::thread::spawn(move || {
        for line in BufReader::new(stdout).lines() {
            if lines_sender.send(line).is_err() { break; }
        }
    });
    let deadline = query_timeout.map(|duration| Instant::now() + duration);
    loop {
        let line = if let Some(deadline) = deadline {
            match lines_receiver.recv_timeout(deadline.saturating_duration_since(Instant::now())) {
                Ok(line) => line,
                Err(mpsc::RecvTimeoutError::Disconnected) => break,
                Err(mpsc::RecvTimeoutError::Timeout) => {
                    #[cfg(unix)]
                    unsafe { libc::kill(-(child.id() as i32), libc::SIGKILL); }
                    let _ = child.kill();
                    let _ = child.wait();
                    return Err("检查超时，已结束本次查询。请重新检查；已下载缓存不受影响。".into());
                }
            }
        } else {
            match lines_receiver.recv() { Ok(line) => line, Err(_) => break }
        };
        match line
            .ok()
            .and_then(|line| serde_json::from_str::<Event>(&line).ok())
        {
            Some(event) if event.kind == "progress" => {
                if let Some(value) = Progress::from_event(event) {
                    merge_progress(&mut progress.lock().expect("progress lock"), value);
                }
            }
            Some(event) => {
                if event.kind == "availability" {
                    if let Some(sender) = &availability { let _ = sender.send(event.clone()); }
                }
                events.push(event);
            },
            None => invalid = true,
        }
    }
    let status = loop {
        if let Some(status) = child.try_wait().map_err(|_| "无法获取任务结果，请重试。".to_string())? {
            break status;
        }
        if deadline.is_some_and(|deadline| Instant::now() >= deadline) {
            #[cfg(unix)]
            unsafe { libc::kill(-(child.id() as i32), libc::SIGKILL); }
            let _ = child.kill();
            let _ = child.wait();
            return Err("检查超时，已结束本次查询。请重新检查；已下载缓存不受影响。".into());
        }
        std::thread::sleep(Duration::from_millis(10));
    };
    let typed_install_failure = events.len() == 1
        && events[0].ok == Some(false)
        && match operation {
            Operation::InstallPreview => events[0].kind == "install_unavailable",
            Operation::InstallStatus => events[0].kind == "install_state",
            Operation::InstallApply | Operation::InstallRetry => events[0].kind == "install_result",
            _ => false,
        };
    if invalid || (install && !status.success() && !typed_install_failure) {
        return Err("更新服务响应异常，请重试。".into());
    }
    if events.is_empty() || (!status.success() && !events.iter().any(|e| e.ok == Some(false))) {
        return Err("更新服务暂时不可用，请检查安装位置与网络后重试。".into());
    }
    Ok(events)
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
                let read = |key: &str| {
                    format_bytes(fs.get(key).and_then(|v| v.as_f64()).unwrap_or(0.))
                };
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
// Exit status is checked by the runner. Exactly one typed, identity-bound terminal is required.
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
fn install_directory_options(empty: bool) -> gpui::PathPromptOptions {
    gpui::PathPromptOptions {
        files: false,
        directories: true,
        multiple: false,
        prompt: Some(if empty { "选择用于安装的空文件夹" } else { "选择安装位置的父文件夹" }.into()),
    }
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

// Only compute a new preview target; never rename existing installs or mutate
// previously confirmed plans. The explicit empty-folder action preserves choice.
fn install_directory_target(directory: PathBuf, empty: bool, code: &str) -> Result<PathBuf, &'static str> {
    if empty { return Ok(directory); }
    let name = official_install_directory(code).ok_or("尚未获取此游戏的官方安装文件夹名称，请选择空目录。");
    name.map(|name| directory.join(name))
}

impl Updater {
    fn install_capability(&self) -> Option<&Availability> {
        self.games.iter().find(|g| g.code == self.page_key).and_then(|g| g.install_support.as_ref())
    }
    fn choose_install_target(&mut self, empty: bool, cx: &mut Context<Self>) {
        if !self.can_start(Operation::InstallPreview) {
            return;
        }
        let owner = self.page_key.clone();
        self.install_plan = None;
        self.install_confirming = None;
        self.install_retry = None;
        self.picking_path = true;
        let prompt = cx.prompt_for_paths(install_directory_options(empty));
        cx.spawn(async move |this, cx| {
            let result = prompt.await.map(|result| {
                result.map(|paths| paths.and_then(|paths| paths.into_iter().next()))
            });
            let _ = this.update(cx, |this, cx| {
                this.with_page(&owner, |this| {
                    this.picking_path = false;
                    match result {
                        Ok(Ok(Some(path))) => match install_directory_target(path, empty, &owner) {
                            Ok(target) => this.start_install(Operation::InstallPreview, Some(target), cx),
                            Err(message) => this.status = message.into(),
                        },
                        Ok(Ok(None)) => {}
                        _ => this.status = "无法选择新安装位置，请检查桌面文件选择服务。".into(),
                    }
                });
                cx.notify();
            });
        })
        .detach();
        cx.notify();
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
        if event.ok == Some(true) && event.state.as_deref() == Some("registered") {
            if let Some(plan) = self.install_plan.clone().filter(|p| p.matches(&event)) {
                if let Some(game) = self.games.iter_mut().find(|g| g.code == plan.code) {
                    game.version = Some(plan.version);
                    game.dir = Some(plan.target);
                    game.error = None;
                }
                self.install_retry = None;
                self.install_plan = None;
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
                if writing {
                    if this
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
                    } else {
                        this.install_reading = false;
                    }
                    match result {
                        Ok(event) => {
                            this.reduce_install(operation, event);
                            if this.install_state.as_deref() == Some("registered") {
                                this.start(Operation::Availability, cx);
                            }
                        },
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
    fn install_card(&self, cx: &Context<Self>) -> impl IntoElement {
        let apply = self.can_start(Operation::InstallApply);
        let retry = self.can_start(Operation::InstallRetry);
        let downloaded = self.predownload.as_ref().is_some_and(|p| p.title == "已下载");
        let folder_hint = official_install_directory(&self.page_key)
            .map(|name| format!("主按钮选择父文件夹，安装到其下的“{name}”官方命名子文件夹。"))
            .unwrap_or_else(|| "官方文件夹名称未获取，请使用‘选择空目录’。".into());
        div().p_5().rounded_lg().bg(rgb(0x172e34)).flex().flex_col().gap_3()
            .child(div().text_lg().child("全新安装 / 恢复安装"))
            .child(div().text_sm().child(format!("{folder_hint}‘选择空目录’直接使用所选文件夹。只预览、不立即创建，确认后才安装，并复用预下载缓存。完整校验与路径登记成功才算安装完成。")))
            .when_some(self.install_capability(), |el, support| el.child(div().text_sm().child(format!("{}：{}", support.title, support.reason))))
            .child(div().flex().gap_3()
                .child(self.button("install-target", if downloaded { "选择位置并从缓存安装" } else { "选择全新安装位置" }, self.can_start(Operation::InstallPreview), 0x79e2cf)
                    .on_click(cx.listener(|this, _, _, cx| this.choose_install_target(false, cx))))
                .child(self.button("install-empty", "选择空目录", self.can_start(Operation::InstallPreview), 0xa7b5c8)
                    .on_click(cx.listener(|this, _, _, cx| this.choose_install_target(true, cx))))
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
                            | Operation::InstallApply
                            | Operation::InstallRetry
                    )
                )
        })
    }
    fn select_game(&mut self, index: usize) {
        self.selected = index;
        self.page_key = self.games[index].code.clone();
        self.pages.entry(self.page_key.clone()).or_default();
    }
    fn can_change_path(&self) -> bool {
        !self.pages.values().any(|p| {
            p.busy
                && matches!(
                    p.active,
                    Some(Operation::InstallApply | Operation::InstallRetry)
                )
        }) && !self.install_reading
            && !self.busy
            && !self.querying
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
        self.install_plan = None;
        self.install_confirming = None;
        self.install_retry = None;
        self.confirming = None;
        self.progress = None;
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
            prompt: Some("选择包含 config.ini 的游戏安装目录".into()),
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
        if operation == Operation::InstallPreview && self.install_capability().is_some_and(|s| !s.available) {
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
            return self.can_change_path() && !self.writing();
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
        if matches!(operation, Operation::Apply | Operation::Predownload)
            && self.confirming != Some(operation)
        {
            return;
        }
        let code = if self.page_key.is_empty() {
            None
        } else {
            Some(self.page_key.clone())
        };
        let owner = self.page_key.clone();
        let target_version = self.release.as_ref().and_then(|a| a.version.clone());
        if operation != Operation::List && code.is_none() {
            return;
        }
        if operation == Operation::Availability {
            self.begin_query();
        } else {
            self.busy = true;
            self.active = Some(operation);
            self.progress = None;
            self.confirming = None;
        }
        if matches!(operation, Operation::List | Operation::Availability) {
            self.release = None;
            self.predownload = None;
        }
        if operation != Operation::Availability || !self.busy {
            self.status = match operation {
                Operation::List => "正在读取你的游戏…",
                Operation::Availability => "正在检查正式版本与预下载是否开放…",
                Operation::Check => "正在准备正式更新，不会修改游戏…",
                Operation::Precheck => "正在准备预下载，不会修改游戏…",
                Operation::Apply => "正在后台下载并安装更新，可切换游戏查看其他状态…",
                Operation::Predownload => "正在预下载，只保存到缓存，不影响当前游戏…",
                Operation::SetPath => "正在校验并保存安装路径…",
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
                    bridge_arguments_stream(root, operation, code, worker_progress, Vec::new(),
                        Some(availability_sender), None)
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
                if let Some(latest) = latest {
                    if this.update(cx, |this, cx| { this.with_page(&owner, |this| { if operation != Operation::Availability { this.progress = Some(latest); } }); cx.notify(); }).is_err() { return; }
                }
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
                                "games" => {
                                    this.games = event.games;
                                    this.selected = this.games.iter().position(|g| g.code == this.page_key).unwrap_or(0);
                                    if !this.games.is_empty() { this.select_game(this.selected); }
                                    this.status = "请选择游戏，查看更新与预下载状态。".into();
                                    if !this.games.is_empty() { follow = Some(Operation::Availability); }
                                    this.start_install(Operation::InstallStatus, None, cx);
                                    complete = true;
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
                                        if operation == Operation::Check { this.confirming = Some(Operation::Apply); }
                                        if operation == Operation::Precheck { this.confirming = Some(Operation::Predownload); }
                                        if operation == Operation::Apply {
                                            if let Some(game) = this.games.iter_mut().find(|g| g.code == owner) { game.version = target_version.clone(); }
                                            if let Some(release) = &mut this.release {
                                                release.available = false; release.title = "已下载 · 已是最新".into();
                                                release.reason = "更新已下载并安装完成，可以直接游玩。".into();
                                            }
                                            this.invalidate_availability();
                                            follow = Some(Operation::Availability);
                                        }
                                        if operation == Operation::Predownload {
                                            if let Some(pre) = &mut this.predownload {
                                                pre.available = false; pre.title = "已下载".into();
                                                pre.reason = "资源已下载并校验；仅缓存，未安装、未修改游戏版本。".into();
                                            }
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
                        reason: "未能获取版本信息，请检查网络后重新检查。".into() };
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
    fn receive_availability(&mut self, event: Event) {
        self.release = event.release;
        self.predownload = event.predownload;
        if !self.busy {
            self.status = if event.cache_pending == Some(true) {
                "版本已查到，正在后台核对缓存；大量旧分片将自动打包，可切换游戏。"
            } else {
                "版本信息已更新，请选择需要的操作。"
            }.into();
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
            .rounded_lg()
            .text_sm()
            .bg(rgb(if active { color } else { 0x263243 }))
            .text_color(rgb(if active { 0x0c1724 } else { 0x8996a8 }))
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
            .rounded_xl()
            .bg(rgb(if pre { 0x231e37 } else { 0x172e34 }))
            .border_1()
            .border_color(rgb(if pre { 0x514276 } else { 0x2b615d }))
            .flex()
            .flex_col()
            .gap_4()
            .child(div().text_xs().text_color(rgb(color)).child(if pre {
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
                    .text_color(rgb(color))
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
                    .text_color(rgb(0xc0cad9))
                    .child(reason.to_owned()),
            )
            .child(div().text_xs().text_color(rgb(0x9aabba)).child(if pre {
                "只存入缓存 · 不安装 · 不改变当前版本"
            } else {
                "下载并安装 · 会更新游戏文件与版本"
            }))
            .child(
                self.button(
                    if pre { "predownload" } else { "update" },
                    if title.starts_with("已下载") {
                        "已下载"
                    } else if pre {
                        "准备预下载"
                    } else {
                        "准备下载更新"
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
        div().size_full().flex().bg(rgb(0x0c1220)).text_color(rgb(0xe5edf7)).font_family("Noto Sans CJK SC")
            .child(div().w(px(220.)).h_full().flex().flex_col().p_5().gap_3().bg(rgb(0x111b2b))
                .child(div().flex().items_center().gap_3()
                    .child(img(artwork::app_icon()).size(px(44.)).rounded_lg().flex_shrink_0())
                    .child(div().text_sm().font_weight(gpui::FontWeight::BOLD).child("HOYO UPDATER")))
                .child(div().text_xs().text_color(rgb(0x92a6bb)).mb_5().child("你的游戏，随时就绪"))
                .children(self.games.iter().enumerate().map(|(index, game)| {
                    div().id(index).p_3().rounded_lg().flex().items_center().gap_3()
                        .bg(rgb(if index == self.selected { 0x22374a } else { 0x162234 }))
                        .when_some(artwork::image(&game.code, false), |el, image| el.child(img(image).size(px(40.)).flex_shrink_0().rounded_lg().object_fit(ObjectFit::Cover)))
                        .child(div().flex_1().min_w_0().flex().flex_col().gap_2()
                            .child(game.name.clone())
                            .child(div().text_xs().text_color(rgb(0x92a6bb)).child(game.version.clone().unwrap_or("未安装".into())))
                            .when(self.pages.get(&game.code).is_some_and(|p| p.busy), |el| el.child(div().text_xs().text_color(rgb(0x79e2cf)).child("运行中"))))
                        .cursor_pointer()
                        .on_click(cx.listener(move |this, _, _, cx| {
                            if this.selected != index {
                                this.select_game(index);
                                if this.release.is_none() && !this.querying { this.start(Operation::Availability, cx); }
                                this.start_install(Operation::InstallStatus, None, cx);
                                cx.notify();
                            }
                        }))
                })))
            .child(div().id("content").flex_1().min_w_0().h_full().overflow_y_scroll().p_8().flex().flex_col().gap_5()
                .child(div().w_full().h(px(318.)).flex_shrink_0().relative().overflow_hidden()
                    .when_some(game.as_ref().and_then(|g| artwork::image(&g.code, true)), |el, image| {
                        // Artwork extends behind the heading; the fade is over real image pixels,
                        // not a separate block of translucent background below a clipped image.
                        let natural = ((f32::from(window.viewport_size().width) - 284.) * 9. / 16.).max(318.);
                        el.child(img(image).w_full().h(px(natural)).object_fit(ObjectFit::Cover))
                    })
                    .child(div().absolute().bottom_0().left_0().w_full().h(px(198.)).bg(fade(0, 0xff)))
                    .child(banner::corner_mask())
                    .child(div().absolute().bottom_4().left_4().right_4().text_3xl().font_weight(gpui::FontWeight::BOLD)
                        .child(game.as_ref().map(|g| g.name.clone()).unwrap_or("欢迎使用".into()))))
                .child(div().text_sm().text_color(rgb(0x92a6bb)).child(format!("当前安装版本  {}", game.as_ref().and_then(|g| g.version.as_deref()).unwrap_or("未安装"))))
                .child(div().flex().flex_col().gap_2()
                    .child(div().text_xs().text_color(rgb(0x92a6bb)).child(format!("安装目录  {}", game.as_ref().and_then(|g| g.dir.as_deref()).unwrap_or("尚未配置"))))
                    .child(self.button("choose-path", "选择安装目录", self.can_change_path(), 0xa7b5c8)
                        .on_click(cx.listener(|this, _, _, cx| this.choose_path(cx)))))
                .child(div().flex().gap_4().child(self.card(false, cx)).child(self.card(true, cx)))
                .when_some(self.confirming, |el, operation| el.child(div().p_5().rounded_lg().bg(rgb(0x343045)).flex().flex_col().gap_3()
                    .child(if operation == Operation::Predownload { "准备完成。确认开始预下载？仅保存缓存，可能占用较多磁盘空间，不会影响当前游戏。" } else { "准备完成。确认下载并安装更新？请先退出游戏，安装会修改游戏文件。" })
                    .child(div().flex().gap_3()
                        .child(self.button("confirm", if operation == Operation::Predownload { "确认预下载" } else { "确认下载并安装" }, self.can_start(operation), if operation == Operation::Predownload { 0xb6a0ff } else { 0x79e2cf })
                            .on_click(cx.listener(move |this, _, _, cx| this.start(operation, cx))))
                        .child(self.button("cancel", "取消", !self.busy, 0xa7b5c8).on_click(cx.listener(|this, _, _, cx| { this.confirming = None; cx.notify(); }))))))
                .when(matches!(self.active, Some(Operation::Apply | Operation::Predownload | Operation::Check | Operation::Precheck | Operation::InstallApply | Operation::InstallRetry)), |el| {
                    let color = if matches!(self.active, Some(Operation::Predownload | Operation::Precheck)) { 0xb6a0ff } else { 0x79e2cf };
                    let fraction = self.progress.as_ref().map(|p| p.fraction()).unwrap_or(0.);
                    el.child(div().p_5().rounded_lg().bg(rgb(0x162234)).flex().flex_col().gap_3()
                        .child(if matches!(self.active, Some(Operation::Predownload | Operation::Precheck)) { "预下载进度" } else { "游戏更新进度" })
                        .child(div().h(px(8.)).w_full().rounded_lg().bg(rgb(0x29364b))
                            .child(div().h_full().w(gpui::relative(fraction)).rounded_lg().bg(rgb(color))))
                        .child(div().text_sm().text_color(rgb(0xc0cad9)).child(self.progress.as_ref().map(|p| p.label()).unwrap_or("正在获取资源清单…".into())))
                        .child(div().text_xs().text_color(rgb(0x92a6bb)).child("下载按资源大小统计；网速仅统计本次网络传输，缓存复用不计入网速。")))
                })
                .child(self.install_card(cx))
                .when(self.writing(), |el| el.child(div().text_sm().text_color(rgb(0x92a6bb)).child("下载在后台继续，可切换游戏、检查版本；为避免缓存冲突，请等待当前任务完成后开始另一项下载。")))
                .child(div().p_4().rounded_lg().bg(rgb(0x162234)).text_sm().child(self.status.clone()))
                .child(self.button("refresh", "重新检查版本", self.can_start(Operation::Availability), 0xa7b5c8).on_click(cx.listener(|this, _, _, cx| this.start(Operation::Availability, cx))))
                .child(div().text_xs().text_color(rgb(0x92a6bb)).child("预下载只缓存资源，不安装游戏。关闭窗口不会清除已下载缓存。")))
    }
}
fn main() {
    let root = std::env::args_os()
        .nth(1)
        .map(PathBuf::from)
        .unwrap_or_else(|| {
            PathBuf::from(env!("CARGO_MANIFEST_DIR"))
                .parent()
                .unwrap()
                .to_path_buf()
        });
    Application::new().run(move |cx: &mut App| {
        let bounds = Bounds::centered(None, size(px(1120.), px(800.)), cx);
        cx.open_window(
            WindowOptions {
                app_id: Some("hoyo-updater".into()),
                focus: true,
                window_bounds: Some(WindowBounds::Windowed(bounds)),
                window_min_size: Some(size(px(1000.), px(740.))),
                titlebar: Some(gpui::TitlebarOptions {
                    title: Some("Hoyo Updater".into()),
                    ..Default::default()
                }),
                ..Default::default()
            },
            |window, cx| {
                let view = cx.new(|cx| {
                    let mut view = Updater {
                        root,
                        games: vec![],
                        selected: 0,
                        page_key: String::new(),
                        pages: HashMap::from([(String::new(), PageState::default())]),
                    };
                    view.start(Operation::List, cx);
                    view
                });
                window.activate_window();
                view
            },
        )
        .expect("无法创建窗口，请检查桌面会话及 GPU 驱动");
        cx.activate(true);
    });
}
