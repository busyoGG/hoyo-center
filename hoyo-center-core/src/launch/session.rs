use super::*;
use anyhow::{Context, Result, bail};
use std::{
    collections::HashSet,
    fs,
    path::{Path, PathBuf},
    sync::{Mutex, OnceLock},
    time::{Duration, SystemTime, UNIX_EPOCH},
};
use zbus::zvariant::Value;

static GATES: OnceLock<Mutex<HashSet<String>>> = OnceLock::new();
pub struct GameGuard {
    code: String,
    _lock: std::fs::File,
}
impl Drop for GameGuard {
    fn drop(&mut self) {
        GATES
            .get_or_init(Default::default)
            .lock()
            .unwrap()
            .remove(&self.code);
    }
}
pub fn reserve_game(game: &str) -> Result<GameGuard> {
    if !GATES
        .get_or_init(Default::default)
        .lock()
        .unwrap()
        .insert(game.into())
    {
        bail!("该游戏已有操作正在执行")
    }
    use fs2::FileExt;
    let dir = state_dir().join("locks");
    let result = (|| -> Result<std::fs::File> {
        private_dir(&dir)?;
        let file = fs::OpenOptions::new()
            .create(true)
            .truncate(false)
            .write(true)
            .open(dir.join(format!("{game}.lock")))?;
        file.try_lock_exclusive()
            .context("另一个实例正在操作该游戏")?;
        Ok(file)
    })();
    match result {
        Ok(file) => Ok(GameGuard {
            code: game.into(),
            _lock: file,
        }),
        Err(e) => {
            GATES.get().unwrap().lock().unwrap().remove(game);
            Err(e)
        }
    }
}
#[derive(Clone)]
pub struct LaunchManager {
    pub root: PathBuf,
}
impl Default for LaunchManager {
    fn default() -> Self {
        Self {
            root: state_dir().join("sessions"),
        }
    }
}
impl LaunchManager {
    pub async fn available() -> Result<()> {
        let bus = Systemd::connect().await?;
        let version: String = bus.proxy.get_property("Version").await?;
        let major = version
            .split(|c: char| !c.is_ascii_digit())
            .find(|s| !s.is_empty())
            .unwrap_or("0")
            .parse::<u32>()
            .unwrap_or(0);
        if major < 250 {
            bail!("启动功能需要 systemd 250 或更新版本")
        }
        if !Path::new("/sys/fs/cgroup/cgroup.controllers").exists() {
            bail!("启动功能需要 cgroup v2")
        }
        Ok(())
    }
    pub fn sessions(&self) -> Result<Vec<LaunchSession>> {
        let mut out = vec![];
        if self.root.exists() {
            for e in fs::read_dir(&self.root)?.flatten() {
                let p = e.path().join("session.json");
                if p.exists() {
                    out.push(serde_json::from_slice(&fs::read(p)?)?);
                }
            }
        }
        out.sort_by_key(|s: &LaunchSession| s.created);
        Ok(out)
    }
    pub fn latest(&self, game: &str) -> Result<Option<LaunchSession>> {
        Ok(self.sessions()?.into_iter().rev().find(|s| s.game == game))
    }
    pub async fn refreshed(&self) -> Result<Vec<LaunchSession>> {
        let mut sessions = self.sessions()?;
        let bus = Systemd::connect().await?;
        for s in &mut sessions {
            if s.state.active()
                && now().saturating_sub(s.created) > 10_000
                && !bus.alive(&s.control_unit).await?
            {
                let path = self.root.join(&s.id).join("session.json");
                let current: LaunchSession = serde_json::from_slice(&fs::read(&path)?)?;
                if current.state.active() {
                    *s = current;
                    s.state = LaunchState::Unknown;
                    s.message = "会话控制服务已结束；请确认游戏和清理状态".into();
                    private_json(&path, s)?;
                } else {
                    *s = current;
                }
            }
        }
        Ok(sessions)
    }
    pub async fn require_idle(&self, game: &str) -> Result<()> {
        if let Some(s) = self
            .refreshed()
            .await?
            .iter()
            .rev()
            .find(|s| s.game == game)
            && (s.state.active() || s.state == LaunchState::Unknown)
        {
            bail!("该游戏仍在运行或状态未知，请先停止或确认游戏已退出")
        };
        Ok(())
    }
    pub async fn acknowledge_unknown(&self, game: &str) -> Result<()> {
        let bus = Systemd::connect().await?;
        if let Some(mut s) = self.latest(game)? {
            if s.state != LaunchState::Unknown {
                bail!("该会话无需确认")
            };
            if bus.alive(&s.game_unit).await?
                || bus.alive(&s.pre_unit).await?
                || bus.alive(&s.post_unit).await?
            {
                bail!("仍有受管进程，请先强制停止")
            };
            s.state = LaunchState::Exited;
            s.message = "用户已确认游戏退出".into();
            private_json(&self.root.join(&s.id).join("session.json"), &s)?;
        }
        Ok(())
    }
    pub async fn start(&self, profile: &LaunchProfile) -> Result<LaunchSession> {
        self.start_with_executable(profile, &std::env::current_exe()?)
            .await
    }
    pub async fn start_with_executable(
        &self,
        profile: &LaunchProfile,
        executable: &Path,
    ) -> Result<LaunchSession> {
        self.start_with_notifications(profile, executable, false)
            .await
    }
    pub async fn start_with_notifications(
        &self,
        profile: &LaunchProfile,
        executable: &Path,
        notify_launch: bool,
    ) -> Result<LaunchSession> {
        let _guard = reserve_game(&profile.game)?;
        Self::available().await?;
        self.require_idle(&profile.game).await?;
        let snapshot = build_snapshot(profile)?;
        private_dir(&self.root)?;
        let id = uuid::Uuid::new_v4().to_string();
        let dir = self.root.join(&id);
        private_dir(&dir)?;
        let unit = |part: &str| format!("hoyo-center-{id}-{part}.service");
        let mut s = LaunchSession {
            id: id.clone(),
            game: profile.game.clone(),
            profile_name: profile.name.clone(),
            state: LaunchState::Starting,
            message: "正在启动后台会话".into(),
            control_unit: unit("control"),
            game_unit: unit("game"),
            pre_unit: unit("pre"),
            post_unit: unit("post"),
            exit_reason: None,
            exit_code: None,
            created: now(),
            notify_launch,
        };
        private_json(&dir.join("snapshot.json"), &snapshot)?;
        private_json(&dir.join("session.json"), &s)?;
        let exe = fs::canonicalize(executable)?;
        let result = Systemd::connect()
            .await?
            .start(
                &s.control_unit,
                vec![
                    exe.to_string_lossy().into(),
                    "--launch-control".into(),
                    dir.to_string_lossy().into(),
                ],
                false,
            )
            .await;
        if let Err(e) = result {
            s.state = LaunchState::Failed;
            s.message = format!("后台会话启动失败：{e}");
            private_json(&dir.join("session.json"), &s)?;
            return Err(e);
        }
        self.prune(&profile.game)?;
        Ok(s)
    }
    pub async fn stop(&self, id: &str) -> Result<()> {
        let dir = self.root.join(id);
        let s: LaunchSession = serde_json::from_slice(&fs::read(dir.join("session.json"))?)?;
        fs::write(dir.join("stop"), b"forced")?;
        let bus = Systemd::connect().await?;
        for unit in [&s.game_unit, &s.pre_unit] {
            bus.kill_if_alive(unit).await?;
        }
        if s.state == LaunchState::Unknown {
            fs::write(dir.join("cleanup-stopped"), b"1")?;
            bus.kill_if_alive(&s.post_unit).await?;
        }
        Ok(())
    }
    pub async fn stop_cleanup(&self, id: &str) -> Result<()> {
        let s: LaunchSession =
            serde_json::from_slice(&fs::read(self.root.join(id).join("session.json"))?)?;
        fs::write(self.root.join(id).join("cleanup-stopped"), b"1")?;
        Systemd::connect().await?.kill_if_alive(&s.post_unit).await
    }
    pub fn log(&self, id: &str) -> Result<String> {
        let dir = self.root.join(id);
        let s: LaunchSession = serde_json::from_slice(&fs::read(dir.join("session.json"))?)?;
        let mut text = format!(
            "方案：{}\n状态：{}\n结果：{}\n退出原因：{}\n退出码：{:?}\n",
            s.profile_name,
            s.state.label(),
            s.message,
            s.exit_reason.as_deref().unwrap_or("尚未结束"),
            s.exit_code
        );
        for part in ["pre", "dpi", "game", "post"] {
            for suffix in [".log.1", ".log"] {
                let p = dir.join(format!("{part}{suffix}"));
                if p.exists() {
                    text.push_str(&format!("\n=== {part} ===\n"));
                    use std::io::{Read, Seek, SeekFrom};
                    let mut file = fs::File::open(p)?;
                    let len = file.metadata()?.len();
                    file.seek(SeekFrom::Start(len.saturating_sub(128 * 1024)))?;
                    let mut bytes = Vec::new();
                    file.read_to_end(&mut bytes)?;
                    text.push_str(&String::from_utf8_lossy(&bytes));
                }
            }
        }
        Ok(text)
    }
    fn prune(&self, game: &str) -> Result<()> {
        let all = self.sessions()?;
        let done: Vec<_> = all
            .iter()
            .filter(|s| s.game == game && !s.state.active() && s.state != LaunchState::Unknown)
            .collect();
        for s in done.iter().take(done.len().saturating_sub(9)) {
            fs::remove_dir_all(self.root.join(&s.id))?;
        }
        Ok(())
    }
}
fn now() -> u64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap_or_default()
        .as_millis() as u64
}
struct Systemd {
    proxy: zbus::Proxy<'static>,
}
impl Systemd {
    async fn connect() -> Result<Self> {
        let conn = zbus::Connection::session()
            .await
            .context("无法连接用户会话总线")?;
        Ok(Self {
            proxy: zbus::Proxy::new_owned(
                conn,
                "org.freedesktop.systemd1",
                "/org/freedesktop/systemd1",
                "org.freedesktop.systemd1.Manager",
            )
            .await?,
        })
    }
    async fn start(&self, name: &str, argv: Vec<String>, group: bool) -> Result<()> {
        let exec = vec![(argv[0].clone(), argv, false)];
        let mut props: Vec<(&str, Value<'_>)> = vec![
            ("Description", Value::from("Hoyo Center game session")),
            ("Type", Value::from("exec")),
            ("KillMode", Value::from("control-group")),
            ("ExecStart", Value::from(exec)),
            ("StandardOutput", Value::from("journal")),
            ("StandardError", Value::from("journal")),
            ("TimeoutStopUSec", Value::from(5_000_000u64)),
        ];
        if group {
            props.push(("ExitType", Value::from("cgroup")));
            props.push(("RemainAfterExit", Value::from(true)));
        }
        let aux: Vec<(&str, Vec<(&str, Value<'_>)>)> = vec![];
        let _: zbus::zvariant::OwnedObjectPath = self
            .proxy
            .call("StartTransientUnit", &(name, "fail", props, aux))
            .await?;
        for _ in 0..200 {
            if let Some(unit) = self.unit(name).await? {
                let active: String = unit.get_property("ActiveState").await?;
                if active == "active" {
                    return Ok(());
                }
                if active == "failed" {
                    // Type=exec can start successfully and finish with a nonzero code
                    // before the next query. Command results belong to the normal
                    // failure/cleanup path, not service activation failure.
                    let service = zbus::Proxy::new(
                        self.proxy.connection(),
                        "org.freedesktop.systemd1",
                        unit.path(),
                        "org.freedesktop.systemd1.Service",
                    )
                    .await?;
                    let started: u64 = service
                        .get_property("ExecMainStartTimestampMonotonic")
                        .await?;
                    if started > 0 {
                        return Ok(());
                    }
                    bail!("后台运行单元启动失败：{name}");
                }
            }
            tokio::time::sleep(Duration::from_millis(25)).await;
        }
        bail!("后台运行单元未能启动：{name}")
    }
    async fn unit(&self, name: &str) -> Result<Option<zbus::Proxy<'static>>> {
        let path: zbus::zvariant::OwnedObjectPath = match self.proxy.call("GetUnit", &(name,)).await
        {
            Ok(p) => p,
            Err(zbus::Error::MethodError(n, _, _))
                if n.as_str() == "org.freedesktop.systemd1.NoSuchUnit" =>
            {
                return Ok(None);
            }
            Err(e) => return Err(e.into()),
        };
        Ok(Some(
            zbus::Proxy::new_owned(
                self.proxy.connection().clone(),
                "org.freedesktop.systemd1",
                path,
                "org.freedesktop.systemd1.Unit",
            )
            .await?,
        ))
    }
    async fn alive(&self, name: &str) -> Result<bool> {
        let Some(p) = self.unit(name).await? else {
            return Ok(false);
        };
        let a: String = p.get_property("ActiveState").await?;
        let sub: String = p.get_property("SubState").await?;
        Ok(matches!(a.as_str(), "active" | "activating" | "deactivating") && sub != "exited")
    }
    async fn status(&self, name: &str) -> Result<i32> {
        let Some(p) = self.unit(name).await? else {
            bail!("运行单元丢失，退出状态未知")
        };
        let proxy = zbus::Proxy::new(
            self.proxy.connection(),
            "org.freedesktop.systemd1",
            p.path(),
            "org.freedesktop.systemd1.Service",
        )
        .await?;
        let code: i32 = proxy.get_property("ExecMainStatus").await?;
        let result: String = proxy.get_property("Result").await?;
        Ok(if result == "success" {
            code
        } else {
            code.max(1)
        })
    }
    async fn kill_if_alive(&self, name: &str) -> Result<()> {
        if self.alive(name).await? {
            let _: () = self.proxy.call("KillUnit", &(name, "all", 9i32)).await?;
        }
        Ok(())
    }
    async fn release(&self, name: &str) {
        let _: Result<zbus::zvariant::OwnedObjectPath, _> =
            self.proxy.call("StopUnit", &(name, "replace")).await;
        let _: Result<(), _> = self.proxy.call("ResetFailedUnit", &(name,)).await;
    }
}
pub async fn control(dir: &Path) -> Result<()> {
    let snapshot: LaunchSnapshot = serde_json::from_slice(&fs::read(dir.join("snapshot.json"))?)?;
    let mut s: LaunchSession = serde_json::from_slice(&fs::read(dir.join("session.json"))?)?;
    if s.notify_launch {
        headless::notify(&s.game, "正在启动游戏").await;
    }
    let mut recording = playtime::Recording::new(&s, &snapshot, dir);
    let mut sleep_events = playtime::sleep_events().await;
    let result = control_inner(dir, &snapshot, &mut s, &mut recording, &mut sleep_events).await;
    recording.finish(dir, "incomplete", true);
    if let Err(ref e) = result {
        s.state = LaunchState::Unknown;
        s.message = format!("会话协调异常，请检查日志并确认游戏状态：{e}");
        private_json(&dir.join("session.json"), &s)?;
    }
    if s.notify_launch
        && !dir.join("stop").exists()
        && (result.is_err() || s.state == LaunchState::Failed)
    {
        headless::notify(&s.game, &format!("启动失败：{}", s.message)).await;
    }
    result
}
async fn control_inner(
    dir: &Path,
    snapshot: &LaunchSnapshot,
    s: &mut LaunchSession,
    recording: &mut playtime::Recording,
    sleep_events: &mut tokio::sync::mpsc::UnboundedReceiver<(bool, playtime::Stamp)>,
) -> Result<()> {
    let bus = Systemd::connect().await?;
    let exe = std::env::current_exe()?;
    let start = |part: &str| {
        vec![
            exe.to_string_lossy().into_owned(),
            "--launch-exec".into(),
            dir.to_string_lossy().into_owned(),
            part.into(),
        ]
    };
    let save = |s: &LaunchSession| private_json(&dir.join("session.json"), s);
    if snapshot.pre.is_some() {
        s.state = LaunchState::Preparing;
        s.message = "正在运行启动前脚本".into();
        save(s)?;
        bus.start(&s.pre_unit, start("pre"), true).await?;
        if snapshot.wait_for_pre {
            while !dir.join("pre-exit.json").exists() && bus.alive(&s.pre_unit).await? {
                if dir.join("stop").exists() {
                    bus.kill_if_alive(&s.pre_unit).await?;
                }
                tokio::time::sleep(Duration::from_millis(100)).await;
            }
            let code = if dir.join("pre-exit.json").exists() {
                serde_json::from_slice::<i32>(&fs::read(dir.join("pre-exit.json"))?)?
            } else {
                bus.status(&s.pre_unit).await?
            };
            if code != 0 || dir.join("stop").exists() {
                bus.kill_if_alive(&s.pre_unit).await?;
                while bus.alive(&s.pre_unit).await? {
                    tokio::time::sleep(Duration::from_millis(50)).await;
                }
                bus.release(&s.pre_unit).await;
                s.state = LaunchState::Failed;
                s.message = if dir.join("stop").exists() {
                    "启动已取消".into()
                } else {
                    format!("启动前脚本失败（{code}），未启动游戏")
                };
                save(s)?;
                return Ok(());
            }
        }
    }
    if dir.join("stop").exists() {
        bus.kill_if_alive(&s.pre_unit).await?;
        while bus.alive(&s.pre_unit).await? {
            tokio::time::sleep(Duration::from_millis(50)).await;
        }
        bus.release(&s.pre_unit).await;
        s.state = LaunchState::Exited;
        s.message = "启动已取消".into();
        save(s)?;
        return Ok(());
    }
    s.state = LaunchState::Starting;
    s.message = "正在启动游戏入口".into();
    save(s)?;
    while sleep_events.try_recv().is_ok() {}
    if let Err(e) = bus.start(&s.game_unit, start("game"), true).await {
        bus.kill_if_alive(&s.pre_unit).await?;
        while bus.alive(&s.pre_unit).await? {
            tokio::time::sleep(Duration::from_millis(50)).await;
        }
        bus.release(&s.pre_unit).await;
        s.state = LaunchState::Failed;
        s.message = format!("游戏入口启动失败：{e}");
        save(s)?;
        return Ok(());
    }
    s.state = LaunchState::Running;
    s.message = "受管游戏进程运行中；外部委托进程不在追踪范围".into();
    save(s)?;
    let mut pre_warned = false;
    while bus.alive(&s.game_unit).await? {
        while let Ok((sleeping, stamp)) = sleep_events.try_recv() {
            recording.suspend(dir, sleeping, stamp);
        }
        recording.tick(dir, false);
        if dir.join("stop").exists() {
            s.state = LaunchState::Stopping;
            s.message = "正在强制停止受管进程".into();
            save(s)?;
            bus.kill_if_alive(&s.game_unit).await?;
            bus.kill_if_alive(&s.pre_unit).await?;
        }
        if snapshot.pre.is_some()
            && !snapshot.wait_for_pre
            && !bus.alive(&s.pre_unit).await?
            && bus.status(&s.pre_unit).await? != 0
            && !dir.join("stop").exists()
            && !pre_warned
        {
            pre_warned = true;
            if s.notify_launch {
                headless::notify(&s.game, "启动前辅助脚本执行失败；游戏继续运行").await;
            }
            s.message = "游戏运行中；启动前辅助脚本执行失败".into();
            save(s)?;
        }
        tokio::time::sleep(Duration::from_millis(150)).await;
    }
    while let Ok((sleeping, stamp)) = sleep_events.try_recv() {
        recording.suspend(dir, sleeping, stamp);
    }
    let forced = dir.join("stop").exists();
    let code = bus.status(&s.game_unit).await?;
    let reason = if forced {
        "forced"
    } else if code == 0 {
        "normal"
    } else {
        "failed"
    };
    recording.finish(dir, reason, false);
    if s.notify_launch && code != 0 && !forced {
        headless::notify(
            &s.game,
            &format!("游戏异常退出（退出码 {code}），详情见启动日志"),
        )
        .await;
    }
    s.exit_code = Some(code);
    s.exit_reason = Some(
        if forced {
            "forced"
        } else if code == 0 {
            "normal"
        } else {
            "failed"
        }
        .into(),
    );
    s.state = LaunchState::Cleaning;
    s.message = "受管游戏进程已结束，正在清理辅助进程".into();
    save(s)?;
    bus.kill_if_alive(&s.pre_unit).await?;
    while bus.alive(&s.pre_unit).await? {
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    bus.release(&s.pre_unit).await;
    bus.release(&s.game_unit).await;
    let mut cleanup_failed = false;
    if snapshot.post.is_some() && !dir.join("cleanup-stopped").exists() {
        s.message = "游戏进程已结束，正在运行结束后脚本".into();
        save(s)?;
        bus.start(&s.post_unit, start("post"), true).await?;
        while bus.alive(&s.post_unit).await? {
            if dir.join("cleanup-stopped").exists() {
                bus.kill_if_alive(&s.post_unit).await?;
            }
            tokio::time::sleep(Duration::from_millis(150)).await;
        }
        cleanup_failed =
            bus.status(&s.post_unit).await? != 0 || dir.join("cleanup-stopped").exists();
        bus.release(&s.post_unit).await;
    }
    cleanup_failed |= dir.join("cleanup-stopped").exists();
    if s.notify_launch && cleanup_failed && !dir.join("cleanup-stopped").exists() {
        headless::notify(&s.game, "结束清理失败，详情见启动日志").await;
    }
    let external = match &snapshot.profile.method {
        LaunchMethod::Script { .. } => true,
        LaunchMethod::Compatibility(c) => crate::config::info(&s.game)
            .map(|(_, _, exe)| c.executable.file_name().is_none_or(|n| n != exe))
            .unwrap_or(true),
    };
    s.state = if external {
        LaunchState::Unknown
    } else {
        LaunchState::Exited
    };
    s.message = format!(
        "{}{}{}",
        if forced {
            "受管进程已强制停止".to_owned()
        } else {
            format!("游戏已退出（退出码 {code}）")
        },
        if cleanup_failed {
            "；清理未完成"
        } else {
            ""
        },
        if external {
            "；外部游戏状态未知，请确认已退出"
        } else {
            ""
        }
    );
    save(s)?;
    Ok(())
}

pub fn exec_part(dir: &Path, part: &str) -> Result<i32> {
    use std::process::{Command, Stdio};
    let snapshot: LaunchSnapshot = serde_json::from_slice(&fs::read(dir.join("snapshot.json"))?)?;
    if part == "game" && snapshot.dpi_setup.is_some() {
        let code = exec_part(dir, "dpi")?;
        if code != 0 {
            private_json(&dir.join("game-exit.json"), &code)?;
            bail!("DPI 设置失败（退出码 {code}），未启动游戏；请查看启动日志")
        }
    }
    let command = match part {
        "dpi" => snapshot.dpi_setup.context("没有 DPI 设置")?,
        "game" => snapshot.command,
        "pre" => snapshot.pre.context("没有前置脚本")?,
        "post" => snapshot.post.context("没有结束脚本")?,
        _ => bail!("未知会话阶段"),
    };
    let mut cmd = Command::new(&command.argv[0]);
    cmd.args(&command.argv[1..])
        .current_dir(&command.cwd)
        .env_clear()
        .envs(command.environment)
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped());
    if part == "post" {
        let s: LaunchSession = serde_json::from_slice(&fs::read(dir.join("session.json"))?)?;
        cmd.env("HOYO_CENTER_EXIT_REASON", s.exit_reason.unwrap_or_default())
            .env(
                "HOYO_CENTER_EXIT_CODE",
                s.exit_code.map(|v| v.to_string()).unwrap_or_default(),
            );
    }
    let mut child = cmd.spawn().context("无法启动入口程序")?;
    if part == "game"
        && let Err(e) = private_json(&dir.join("game-started.json"), &playtime::Stamp::now())
    {
        eprintln!("无法记录游玩开始时间：{e}");
    }
    let output = std::sync::Arc::new(Mutex::new(RotatingLog {
        path: dir.join(format!("{part}.log")),
        limit: 5 * 1024 * 1024,
    }));
    let a = consume(child.stdout.take().unwrap(), output.clone());
    let b = consume(child.stderr.take().unwrap(), output);
    let status = child.wait()?;
    private_json(
        &dir.join(format!("{part}-exit.json")),
        &status.code().unwrap_or(128),
    )?;
    let _ = a.join();
    let _ = b.join();
    Ok(status.code().unwrap_or(128))
}
struct RotatingLog {
    path: PathBuf,
    limit: u64,
}
impl RotatingLog {
    fn write(&self, data: &[u8]) -> std::io::Result<()> {
        use std::io::Write;
        if fs::metadata(&self.path).is_ok_and(|m| m.len() + data.len() as u64 > self.limit) {
            fs::rename(&self.path, self.path.with_extension("log.1"))?;
        }
        let mut f = fs::OpenOptions::new()
            .create(true)
            .append(true)
            .open(&self.path)?;
        f.write_all(data)
    }
}
fn consume<R: std::io::Read + Send + 'static>(
    mut reader: R,
    log: std::sync::Arc<Mutex<RotatingLog>>,
) -> std::thread::JoinHandle<()> {
    std::thread::spawn(move || {
        let mut b = [0; 8192];
        while let Ok(n) = reader.read(&mut b) {
            if n == 0 {
                break;
            }
            let _ = log.lock().unwrap().write(&b[..n]);
        }
    })
}
