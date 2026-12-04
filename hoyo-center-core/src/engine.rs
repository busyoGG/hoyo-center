use crate::{
    cache::Cache,
    config::{Config, info, installed_version, write_version},
    filesystem::{Directory, atomic_json, free_space},
    manifest::{Asset, Catalog, Chunk, Content},
    *,
};
use anyhow::{Context, Result, bail};
use md5::{Digest, Md5};
use serde_json::{Value, json};
use sha2::Sha256;
use std::{
    collections::{HashMap, HashSet},
    fs,
    io::{Read, Write},
    path::{Path, PathBuf},
    sync::{
        Arc, Mutex,
        atomic::{AtomicBool, Ordering},
    },
};
pub struct Engine {
    pub config: Config,
    pub catalog: Catalog,
    pub cancelled: Arc<AtomicBool>,
    writer: tokio::sync::Mutex<()>,
    tasks: Mutex<HashMap<String, Value>>,
    prepared: Mutex<HashMap<String, Content>>,
}
fn hash_file(mut f: fs::File) -> Result<(u64, String)> {
    let mut hash = Md5::new();
    let mut bytes = 0;
    let mut buf = [0u8; 131072];
    loop {
        let n = f.read(&mut buf)?;
        if n == 0 {
            break;
        }
        bytes += n as u64;
        hash.update(&buf[..n]);
    }
    Ok((bytes, hex::encode(hash.finalize())))
}
type ReusableChunks = HashMap<String, (PathBuf, u64, u64)>;
fn valid(root: &Directory, a: &Asset) -> bool {
    root.read(Path::new(&a.name))
        .and_then(hash_file)
        .is_ok_and(|(size, md5)| size == a.size && md5 == a.md5)
}
fn verify_payload(path: &Path, content: &Content) -> Result<()> {
    let root = Directory::open(path)?;
    let mut expected = HashSet::from([PathBuf::from("config.ini")]);
    for asset in &content.assets {
        let p = PathBuf::from(&asset.name);
        for ancestor in p.ancestors().filter(|p| !p.as_os_str().is_empty()) {
            expected.insert(ancestor.to_path_buf());
        }
        if !asset.directory && !valid(&root, asset) {
            bail!("安装文件校验失败: {}", asset.name)
        }
    }
    let mut pending = vec![PathBuf::new()];
    while let Some(dir) = pending.pop() {
        for entry in fs::read_dir(path.join(&dir))? {
            let entry = entry?;
            let relative = dir.join(entry.file_name());
            let kind = entry.file_type()?;
            if !expected.contains(&relative) {
                let own_temp = entry
                    .file_name()
                    .to_str()
                    .and_then(|n| n.strip_prefix(".hoyo-"))
                    .is_some_and(|id| uuid::Uuid::parse_str(id).is_ok());
                if own_temp && kind.is_file() {
                    root.remove_file(&relative)?;
                    continue;
                }
                bail!("安装暂存目录包含清单外内容: {}", relative.display())
            }
            if kind.is_dir() {
                pending.push(relative);
            } else if !kind.is_file() {
                bail!("安装暂存内容不是普通文件")
            }
        }
    }
    Ok(())
}
fn chunks(content: &Content) -> Vec<Chunk> {
    let mut seen = HashSet::new();
    content
        .assets
        .iter()
        .flat_map(|a| &a.chunks)
        .filter(|c| seen.insert(c.url.clone()))
        .cloned()
        .collect()
}
fn amount(c: &[Chunk]) -> u64 {
    c.iter()
        .map(|c| {
            if c.compressed {
                c.compressed_size
            } else {
                c.size
            }
        })
        .sum()
}
fn identity(path: &Path) -> Result<Value> {
    use std::os::unix::fs::MetadataExt;
    let m = fs::symlink_metadata(path)?;
    if !m.is_dir() {
        bail!("目录不是普通目录")
    }
    Ok(json!([m.dev(), m.ino()]))
}
fn version_key(v: &str) -> Vec<u64> {
    v.split('.').filter_map(|s| s.parse().ok()).collect()
}
fn plan_digest(v: &Value) -> Result<String> {
    let mut v = v.clone();
    v.as_object_mut()
        .context("计划格式无效")?
        .remove("plan_digest");
    Ok(hex::encode(Sha256::digest(serde_json::to_vec(&v)?)))
}
impl Engine {
    pub fn open(root: PathBuf) -> Result<Self> {
        let config = Config::load(root)?;
        let catalog = Catalog::new(&config)?;
        Ok(Self {
            config,
            catalog,
            cancelled: Arc::new(AtomicBool::new(false)),
            writer: tokio::sync::Mutex::new(()),
            tasks: Mutex::new(HashMap::new()),
            prepared: Mutex::new(HashMap::new()),
        })
    }
    pub fn cancel(&self) {
        self.cancelled.store(true, Ordering::Relaxed)
    }
    pub fn writing(&self) -> bool {
        self.writer.try_lock().is_err()
    }
    fn cache(&self, c: &Content, sink: Sink) -> Result<Cache> {
        Cache::new(
            &self.config,
            &c.code,
            &c.version,
            self.catalog.client.clone(),
            self.cancelled.clone(),
            sink,
            amount(&chunks(c)),
        )
    }
    fn jobs(&self) -> PathBuf {
        self.config.work.join("install-jobs")
    }
    fn latest(&self, code: &str) -> Result<Option<(PathBuf, Value)>> {
        if !self.jobs().exists() {
            return Ok(None);
        }
        let mut jobs = Vec::new();
        for e in fs::read_dir(self.jobs())? {
            let e = e?;
            if e.path().extension().is_some_and(|s| s == "json")
                && e.path()
                    .file_stem()
                    .and_then(|s| s.to_str())
                    .is_some_and(|s| uuid::Uuid::parse_str(s).is_ok())
            {
                let v: Value = serde_json::from_slice(&fs::read(e.path())?)?;
                if v["plan"]["code"] == code {
                    jobs.push((e.metadata()?.modified()?, e.path(), v));
                }
            }
        }
        jobs.sort_by_key(|j| j.0);
        Ok(jobs.pop().map(|(_, p, v)| (p, v)))
    }
    fn install_event(&self, v: &Value, kind: &str) -> Event {
        let p = &v["plan"];
        let state = v["journal"]["state"].as_str().unwrap_or("planned");
        Event {
            kind: kind.into(),
            code: p["code"].as_str().map(str::to_owned),
            plan_id: p["plan_id"].as_str().map(str::to_owned),
            plan_digest: p["plan_digest"].as_str().map(str::to_owned),
            version: p["version"].as_str().map(str::to_owned),
            target: p["target"]["absolute"].as_str().map(str::to_owned),
            categories: Some(p["categories"].clone()),
            space_by_fs: Some(p["space_by_fs"].clone()),
            state: Some(state.into()),
            retry_action: Some(
                match state {
                    "planned" | "downloading" => "download",
                    "verifying" => "verify",
                    "verified" | "publishing" => "publish",
                    "published_unregistered" => "register",
                    _ => "none",
                }
                .into(),
            ),
            ok: Some(state == "registered"),
            user_message: Some(
                if state == "registered" {
                    "安装完成 · 可以启动游戏"
                } else if state == "planned" {
                    "请确认安装内容和磁盘空间"
                } else {
                    "发现未完成安装，可继续原任务"
                }
                .into(),
            ),
            ..Default::default()
        }
    }
    pub async fn execute(&self, command: Command, sink: Sink) -> Result<Vec<Event>> {
        let blocks_launch = matches!(
            command.operation,
            Operation::Apply
                | Operation::SetPath
                | Operation::InstallApply
                | Operation::InstallRetry
                | Operation::RepairCheck
                | Operation::RepairApply
        );
        let _game_guard = if blocks_launch {
            let code = command.code.as_deref().unwrap_or("");
            let guard = crate::launch::reserve_game(code)?;
            let manager = crate::launch::LaunchManager::default();
            // Do not require systemd for updater-only users without launch history.
            if manager
                .latest(code)?
                .is_some_and(|s| s.state.active() || s.state == crate::launch::LaunchState::Unknown)
            {
                manager.require_idle(code).await?;
            }
            Some(guard)
        } else {
            None
        };
        let _guard = if command.operation.writes()
            || matches!(
                command.operation,
                Operation::RepairCheck | Operation::SetPath
            ) {
            Some(
                self.writer
                    .try_lock()
                    .map_err(|_| anyhow::anyhow!("已有任务在执行，请等待当前任务结束"))?,
            )
        } else {
            None
        };
        if command.operation.writes() || command.operation == Operation::RepairCheck {
            self.cancelled.store(false, Ordering::Relaxed)
        }
        let code = command.code.as_deref().unwrap_or("");
        use Operation::*;
        let mut result = match command.operation {
            List => vec![Event {
                kind: "games".into(),
                games: self.config.games()?,
                ..Default::default()
            }],
            Availability => self.availability(code, sink.clone()).await?,
            Check | Precheck => {
                let mut c = self.resolve(code, command.operation == Precheck).await?;
                if let Ok(dir) = self.config.directory(code) {
                    self.filter_installed(&mut c, &dir);
                    self.with_previous(&mut c, &dir).await?;
                    if command.operation == Precheck {
                        self.remove_reusable_chunks(&mut c, &dir)?;
                    }
                }
                self.prepared.lock().unwrap().insert(
                    format!("{code}:{}", command.operation == Precheck),
                    c.clone(),
                );
                let cache = self.cache(&c, sink.clone())?;
                let all = chunks(&c);
                let mut missing = 0;
                for ch in &all {
                    if cache.local(ch)?.is_none() {
                        missing += if ch.compressed {
                            ch.compressed_size
                        } else {
                            ch.size
                        }
                    }
                }
                vec![Event::result(format!(
                    "版本 {} · 预计补下载 {:.2} GiB · 优先复用本地与缓存资源",
                    c.version,
                    missing as f64 / 1073741824.
                ))]
            }
            Predownload => {
                let mut c = self
                    .prepared
                    .lock()
                    .unwrap()
                    .remove(&format!("{code}:true"))
                    .context("请先检查并确认预下载计划")?;
                let dir = self.config.directory(code).ok();
                if let Some(dir) = dir {
                    self.filter_installed(&mut c, &dir);
                    self.remove_reusable_chunks(&mut c, &dir)?;
                }
                let cache = self.cache(&c, sink.clone())?;
                let all = chunks(&c);
                self.fetch_all(&cache, &all).await?;
                cache.pack(
                    &all,
                    code,
                    &c.version,
                    &self.config.sophon_region,
                    self.config.version(code).as_deref().unwrap_or(""),
                )?;
                vec![Event::result("预下载完成 · 资源已缓存，尚未安装")]
            }
            Apply => {
                let dir = self.config.directory(code)?;
                let current = self.config.version(code)?;
                let mut c = self
                    .prepared
                    .lock()
                    .unwrap()
                    .remove(&format!("{code}:false"))
                    .context("请先检查并确认更新计划")?;
                if version_key(&current) > version_key(&c.version) {
                    bail!("本地版本高于所选目标，未执行降级")
                }
                if current == c.version {
                    vec![Event::result("已是最新版本，无需更新")]
                } else {
                    self.filter_installed(&mut c, &dir);
                    self.deploy(&c, &dir, sink.clone(), false).await?;
                    self.config.write_version(code, &c.version)?;
                    vec![Event {
                        kind: "result".into(),
                        ok: Some(true),
                        user_message: Some("更新完成 · 可以启动游戏".into()),
                        ..Default::default()
                    }]
                }
            }
            SetPath => {
                let path = command.path.context("请选择安装位置")?;
                let path = fs::canonicalize(path)?;
                let child = path.join(info(code)?.1);
                let found = if path.join(info(code)?.2).is_file() {
                    Some(path.clone())
                } else if child.join(info(code)?.2).is_file() {
                    Some(child.clone())
                } else {
                    None
                };
                if let Some(found) = found {
                    installed_version(&found)?;
                    self.config.register(code, &found)?;
                    vec![Event {
                        kind: "configured".into(),
                        games: self.config.games()?,
                        user_message: Some("已识别并保存游戏安装位置".into()),
                        ..Default::default()
                    }]
                } else {
                    vec![Event {
                        kind: "install_target".into(),
                        code: Some(code.into()),
                        target: Some(child.to_string_lossy().into_owned()),
                        ..Default::default()
                    }]
                }
            }
            InstallPreview => vec![
                self.preview(code, &command.path.context("请选择安装位置")?)
                    .await?,
            ],
            InstallStatus => {
                if let Some((_, v)) = self.latest(code)? {
                    vec![self.install_event(&v, "install_state")]
                } else {
                    vec![Event {
                        kind: "install_state".into(),
                        code: Some(code.into()),
                        user_message: Some("没有待恢复的安装任务".into()),
                        ..Default::default()
                    }]
                }
            }
            InstallApply | InstallRetry => vec![self.install(&command, sink.clone()).await?],
            RepairCheck => {
                let dir = self.config.directory(code)?;
                let version = self.config.version(code)?;
                let mut c = self.catalog.content(code, Some(&version), false).await?;
                self.filter_installed(&mut c, &dir);
                let root = Directory::open(&dir)?;
                let total: u64 = c.assets.iter().map(|a| a.size).sum();
                let mut done = 0;
                let mut broken = Vec::new();
                for a in &c.assets {
                    if self.cancelled.load(Ordering::Relaxed) {
                        bail!("任务已中断，检查结果未确认")
                    }
                    if !a.directory && !valid(&root, a) {
                        broken.push(a.name.clone())
                    }
                    done += a.size;
                    (sink)(Event {
                        kind: "progress".into(),
                        phase: Some("verify".into()),
                        completed: Some(done),
                        total: Some(total),
                        unit: Some("bytes".into()),
                        ..Default::default()
                    });
                }
                let count = broken.len();
                let broken_set: HashSet<_> = broken.iter().collect();
                let mut damaged = c.clone();
                damaged.assets.retain(|a| broken_set.contains(&a.name));
                let cache = self.cache(&damaged, sink.clone())?;
                let mut missing = 0;
                for ch in chunks(&damaged) {
                    if cache.local(&ch)?.is_none() {
                        missing += if ch.compressed {
                            ch.compressed_size
                        } else {
                            ch.size
                        }
                    }
                }
                let record = json!({"code":code,"version":version,"directory":dir,"directory_identity":identity(&dir)?,"content":c,"broken":broken});
                let p = self
                    .config
                    .work
                    .join("repair-plans")
                    .join(format!("{code}.json"));
                atomic_json(&p, &record)?;
                let mut e = Event::result(if count == 0 {
                    "文件完整，无需修复".into()
                } else {
                    format!(
                        "发现 {count} 个缺失或损坏文件，预计补下载 {:.1} MiB；确认后修复，不升级游戏",
                        missing as f64 / 1048576.
                    )
                });
                e.repair_needed = Some(count > 0);
                vec![e]
            }
            RepairApply => {
                let p = self
                    .config
                    .work
                    .join("repair-plans")
                    .join(format!("{code}.json"));
                let v: Value = serde_json::from_slice(&fs::read(p).context("请先检查游戏文件")?)?;
                let dir = self.config.directory(code)?;
                if v["directory_identity"] != identity(&dir)?
                    || v["version"] != self.config.version(code)?
                {
                    bail!("游戏版本或安装位置已改变，请重新检查文件")
                }
                let c: Content = serde_json::from_value(v["content"].clone())?;
                self.deploy(&c, &dir, sink.clone(), true).await?;
                vec![Event::result("游戏修复完成 · 文件校验通过，可以启动游戏")]
            }
        };
        if command.operation == Operation::List {
            for game in self.config.games()? {
                let path = self
                    .config
                    .work
                    .join("task-results")
                    .join(format!("{}.json", game.code));
                if let Ok(data) = fs::read(path) {
                    let mut event: Event = serde_json::from_slice(&data)?;
                    event.code = Some(game.code);
                    event.kind = "completion".into();
                    result.push(event);
                }
            }
        }
        if (command.operation.writes() || command.operation == Operation::RepairCheck)
            && let Some(e) = result.iter().rev().find(|e| e.kind != "progress")
        {
            self.tasks
                .lock()
                .unwrap()
                .insert(code.into(), serde_json::to_value(e)?);
            atomic_json(
                &self
                    .config
                    .work
                    .join("task-results")
                    .join(format!("{code}.json")),
                &serde_json::to_value(e)?,
            )?;
        }
        Ok(result)
    }
    async fn resolve(&self, code: &str, predownload: bool) -> Result<Content> {
        if predownload {
            let (_, b) = self.catalog.branches(code).await?;
            let has = b["pre_download"]["tag"]
                .as_str()
                .is_some_and(|s| !s.is_empty());
            if has {
                return self.catalog.content(code, None, true).await;
            }
            if self
                .config
                .directory(code)
                .ok()
                .and_then(|d| installed_version(&d).ok())
                .is_some()
            {
                bail!("官方尚未开放下一版本预下载")
            }
        }
        self.catalog.content(code, None, false).await
    }
    async fn availability(&self, code: &str, sink: Sink) -> Result<Vec<Event>> {
        let (_, b) = self.catalog.branches(code).await?;
        let current = self.config.version(code).ok();
        let version = b["main"]["tag"]
            .as_str()
            .context("正式版本不可用")?
            .to_owned();
        let pre = b["pre_download"]["tag"]
            .as_str()
            .filter(|s| !s.is_empty())
            .map(str::to_owned);
        let target = pre
            .clone()
            .or_else(|| current.is_none().then(|| version.clone()));
        let release = Availability {
            available: current
                .as_ref()
                .is_some_and(|c| version_key(c) < version_key(&version)),
            version: Some(version.clone()),
            title: if current.is_none() {
                "未安装"
            } else if current
                .as_ref()
                .is_some_and(|c| version_key(c) >= version_key(&version))
            {
                "已下载 · 已是最新"
            } else {
                "发现新版本"
            }
            .into(),
            reason: if current.is_none() {
                "可先下载资源，再选择位置安装"
            } else {
                "正式版更新优先复用本地文件和预下载缓存"
            }
            .into(),
            cache_complete: None,
        };
        let mut pre_status = Availability {
            available: target.is_some(),
            version: target.clone(),
            title: if target.is_none() {
                "尚未开放"
            } else if current.is_none() {
                "可整包预下载"
            } else {
                "可预下载"
            }
            .into(),
            reason: if pre.is_some() {
                "来源：官方预下载版"
            } else if target.is_some() {
                "来源：当前正式版整包"
            } else {
                "官方尚未开放下一版本预下载"
            }
            .into(),
            cache_complete: Some(false),
        };
        if let Some(t) = target.clone() {
            let dummy = Content {
                code: code.into(),
                version: t,
                branch: String::new(),
                build_id: String::new(),
                assets: vec![],
                categories: vec![],
                previous_assets: vec![],
            };
            let cache = self.cache(&dummy, sink.clone())?;
            if cache.fast_complete_for(
                code,
                dummy.version.as_str(),
                &self.config.sophon_region,
                current.as_deref(),
            ) {
                pre_status.title = "已下载".into();
                pre_status.available = false;
                pre_status.cache_complete = Some(true)
            }
        }
        let mut release = release;
        if release.available {
            let cache = Cache::new(
                &self.config,
                code,
                &version,
                self.catalog.client.clone(),
                self.cancelled.clone(),
                sink.clone(),
                0,
            )?;
            release.cache_complete = Some(cache.fast_complete_for(
                code,
                &version,
                &self.config.sophon_region,
                current.as_deref(),
            ))
        }
        let event = Event {
            kind: "availability".into(),
            release: Some(release),
            predownload: Some(pre_status),
            cache_pending: Some(false),
            ..Default::default()
        };
        sink(event.clone());
        let mut refined = event;
        // Fast trusted bundles avoid content scans. Only unresolved existing caches
        // are checked after the initial official version result has reached the UI.
        let Ok(_cache_guard) = self.writer.try_lock() else {
            return Ok(vec![refined]);
        };
        for is_pre in [false, true] {
            let card = if is_pre {
                refined.predownload.as_mut()
            } else {
                refined.release.as_mut()
            };
            let Some(card) = card else { continue };
            if !card.available || card.cache_complete == Some(true) {
                continue;
            }
            let Some(version) = card.version.clone() else {
                continue;
            };
            let scope = self.config.scope(code, &version)?;
            let has_cache = scope.exists()
                || self.config.spool.read_dir().is_ok_and(|mut d| {
                    d.any(|e| e.is_ok_and(|e| e.path().extension().is_some_and(|s| s == "chunk")))
                });
            if !has_cache {
                continue;
            }
            let mut c = self
                .catalog
                .content(code, Some(&version), is_pre && pre.is_some())
                .await?;
            if let Ok(dir) = self.config.directory(code) {
                self.filter_installed(&mut c, &dir);
                self.with_previous(&mut c, &dir).await?;
                self.remove_reusable_chunks(&mut c, &dir)?;
            }
            let cache = self.cache(&c, sink.clone())?;
            let all = chunks(&c);
            let complete = all
                .iter()
                .all(|ch| cache.local(ch).ok().flatten().is_some());
            if complete {
                cache.pack(
                    &all,
                    code,
                    &version,
                    &self.config.sophon_region,
                    current.as_deref().unwrap_or(""),
                )?;
                card.cache_complete = Some(true);
                if is_pre {
                    card.available = false;
                    card.title = "已下载".into();
                    card.reason.push_str(" · 资源已缓存，尚未安装")
                } else {
                    card.title = "资源已下载 · 待安装".into();
                }
            }
        }
        sink(refined.clone());
        Ok(vec![refined])
    }
    fn filter_installed(&self, c: &mut Content, dir: &Path) {
        let selected: HashSet<_> = c
            .assets
            .iter()
            .filter(|a| a.category != "game" && dir.join(&a.name).is_file())
            .map(|a| a.category.clone())
            .collect();
        c.assets.retain(|a| {
            a.category == "game" || a.category == "asb" || selected.contains(&a.category)
        });
    }
    fn reusable(&self, c: &Content, dir: &Path) -> Result<ReusableChunks> {
        let mut result = HashMap::new();
        let root = Directory::open(dir)?;
        for a in c.previous_assets.iter().chain(&c.assets) {
            if a.directory {
                continue;
            }
            let Ok(file) = root.read(Path::new(&a.name)) else {
                continue;
            };
            use std::os::unix::fs::FileExt;
            for ch in &a.chunks {
                let mut data = vec![0; ch.size as usize];
                if file.read_exact_at(&mut data, ch.offset).is_ok()
                    && hex::encode(Md5::digest(&data)) == ch.md5
                {
                    result.insert(ch.md5.clone(), (PathBuf::from(&a.name), ch.offset, ch.size));
                }
            }
        }
        Ok(result)
    }
    async fn with_previous(&self, c: &mut Content, _dir: &Path) -> Result<()> {
        let version = self.config.version(&c.code)?;
        if version != c.version {
            c.previous_assets = self
                .catalog
                .content(&c.code, Some(&version), false)
                .await?
                .assets;
        }
        Ok(())
    }
    fn remove_reusable_chunks(&self, c: &mut Content, dir: &Path) -> Result<()> {
        let reusable = self.reusable(c, dir)?;
        for a in &mut c.assets {
            a.chunks.retain(|ch| !reusable.contains_key(&ch.md5));
        }
        Ok(())
    }
    async fn fetch_all(&self, cache: &Cache, chunks: &[Chunk]) -> Result<()> {
        use futures_util::{StreamExt, TryStreamExt, stream};
        stream::iter(chunks.iter().cloned().map(|c| {
            let cache = cache.clone();
            async move { cache.fetch(&c).await.map(|_| ()) }
        }))
        .buffer_unordered(self.config.threads)
        .try_collect::<Vec<_>>()
        .await?;
        Ok(())
    }
    pub async fn deploy(&self, c: &Content, dir: &Path, sink: Sink, repair: bool) -> Result<()> {
        self.deploy_with_spool(c, dir, sink, repair, None).await
    }
    async fn deploy_with_spool(
        &self,
        c: &Content,
        dir: &Path,
        sink: Sink,
        repair: bool,
        spool: Option<PathBuf>,
    ) -> Result<()> {
        let root = Directory::open(dir)?;
        let reusable = self.reusable(c, dir)?;
        let mut cache = self.cache(c, sink.clone())?;
        cache.install_spool = spool;
        let mut damaged = c.clone();
        damaged.assets.retain(|a| !a.directory && !valid(&root, a));
        let all = chunks(&damaged);
        // A single unlinked snapshot keeps old bytes stable without retaining every source handle.
        let mut source = tempfile::tempfile_in(dir)?;
        let mut stable = HashMap::new();
        let mut position = 0;
        use std::os::unix::fs::FileExt;
        for ch in &all {
            if stable.contains_key(&ch.md5) {
                continue;
            }
            if let Some((path, offset, size)) = reusable.get(&ch.md5) {
                let file = root.read(path)?;
                let mut data = vec![0; *size as usize];
                file.read_exact_at(&mut data, *offset)?;
                source.write_all(&data)?;
                stable.insert(ch.md5.clone(), (position, *size));
                position += size;
            }
        }
        for ch in &all {
            if reusable.contains_key(&ch.md5) {
                cache.set_completed(
                    ch,
                    if ch.compressed {
                        ch.compressed_size
                    } else {
                        ch.size
                    },
                );
                cache.credited.lock().unwrap().insert(ch.url.clone());
                cache.reused.fetch_add(
                    if ch.compressed {
                        ch.compressed_size
                    } else {
                        ch.size
                    },
                    Ordering::Relaxed,
                );
            }
        }
        let needed: Vec<_> = all
            .into_iter()
            .filter(|ch| !reusable.contains_key(&ch.md5))
            .collect();
        self.fetch_all(&cache, &needed).await?;
        let total: u64 = c.assets.iter().map(|a| a.size).sum();
        let mut done = 0;
        for a in &c.assets {
            cache.check_cancel()?;
            if a.directory {
                root.mkdir(Path::new(&a.name))?;
                continue;
            }
            if valid(&root, a) {
                done += a.size;
                sink(Event {
                    kind: "progress".into(),
                    phase: Some(if repair { "repair" } else { "install" }.into()),
                    completed: Some(done),
                    total: Some(total),
                    unit: Some("bytes".into()),
                    ..Default::default()
                });
                continue;
            }
            let mut staged = root.stage(Path::new(&a.name))?;
            use std::io::{Seek, SeekFrom};
            for ch in &a.chunks {
                let data = if let Some((offset, size)) = stable.get(&ch.md5) {
                    use std::os::unix::fs::FileExt;
                    let mut data = vec![0; *size as usize];
                    source.read_exact_at(&mut data, *offset)?;
                    if data.len() as u64 != ch.size || hex::encode(Md5::digest(&data)) != ch.md5 {
                        cache.fetch(ch).await?
                    } else {
                        data
                    }
                } else {
                    cache.fetch(ch).await?
                };
                staged.file.seek(SeekFrom::Start(ch.offset))?;
                staged.file.write_all(&data)?;
            }
            staged.file.set_len(a.size)?;
            staged.file.seek(SeekFrom::Start(0))?;
            let (size, hash) = hash_file(staged.file.try_clone()?)?;
            if size != a.size || hash != a.md5 {
                bail!("目标文件校验失败: {}", a.name)
            }
            staged.commit()?;
            done += a.size;
            sink(Event {
                kind: "progress".into(),
                phase: Some(if repair { "repair" } else { "install" }.into()),
                completed: Some(done),
                total: Some(total),
                unit: Some("bytes".into()),
                ..Default::default()
            });
        }
        for a in &c.assets {
            if !a.directory && !valid(&root, a) {
                bail!("最终文件校验失败: {}", a.name)
            }
        }
        Ok(())
    }
    async fn preview(&self, code: &str, target: &Path) -> Result<Event> {
        if self.config.region != "cn" || !matches!(code, "hk4e" | "hyg") {
            bail!("暂不支持此游戏的首次安装；可接入已有安装或预下载资源")
        }
        let parent = fs::canonicalize(target.parent().context("目标目录无父目录")?)?;
        let target = parent.join(target.file_name().context("目标目录无效")?);
        let initial = if target.exists() {
            if fs::read_dir(&target)?.next().is_some() {
                bail!("目标目录非空，请选择其他位置或恢复原安装任务")
            }
            Some(identity(&target)?)
        } else {
            None
        };
        let content = self.catalog.content(code, None, false).await?;
        let (required, version, build) = if code == "hyg" {
            (
                vec![
                    "PetitPlanet.exe",
                    "GameAssembly.dll",
                    "UnityPlayer.dll",
                    "PetitPlanet_Data/globalgamemanagers",
                    "PetitPlanet_Data/boot.config",
                ],
                "1.0.0",
                "MGbZdCUERe2N",
            )
        } else {
            (
                vec![
                    "YuanShen.exe",
                    "YuanShen_Data/globalgamemanagers",
                    "YuanShen_Data/boot.config",
                    "pkg_version",
                ],
                "7.2.0",
                "asDgc67wRUeO",
            )
        };
        if content.version != version
            || content.build_id != build
            || ["game", "zh-cn", "en-us", "ja-jp", "ko-kr"]
                .iter()
                .any(|category| !content.categories.iter().any(|c| c == category))
            || required
                .iter()
                .any(|name| !content.assets.iter().any(|a| &a.name == name))
        {
            bail!("当前版本完整安装依据不匹配，未生成安装计划")
        }
        let id = uuid::Uuid::new_v4().to_string();
        let installed: u64 = content.assets.iter().map(|a| a.size).sum();
        let network = amount(&chunks(&content));
        let peak = installed
            + network
            + content.assets.iter().map(|a| a.size).max().unwrap_or(0)
            + 128 * 1024 * 1024;
        let available = free_space(&parent)?;
        if peak > available {
            bail!(
                "目标磁盘空间不足：需要 {:.1} GiB，可用 {:.1} GiB",
                peak as f64 / 1073741824.,
                available as f64 / 1073741824.
            )
        }
        let mut plan = json!({"registration_snapshot":self.config.entry(code)?,"schema_version":2,"plan_id":id,"code":code,"region":self.config.region,"version":content.version,"categories":content.categories,"target":{"absolute":target,"parent":parent,"parent_identity":identity(&parent)?,"initial_identity":initial},"content":content,"space_by_fs":[{"network_bytes":network,"installed_bytes":installed,"cache_bytes":network,"additional_peak_bytes":peak,"available_bytes":available}]});
        plan["plan_digest"] = json!(plan_digest(&plan)?);
        let v = json!({"plan":plan,"journal":{"state":"planned"}});
        atomic_json(&self.jobs().join(format!("{id}.json")), &v)?;
        Ok(self.install_event(&v, "install_plan"))
    }
    async fn install(&self, command: &Command, sink: Sink) -> Result<Event> {
        let id = command.plan_id.as_ref().context("请先确认安装计划")?;
        uuid::Uuid::parse_str(id)?;
        let file = self.jobs().join(format!("{id}.json"));
        let mut record: Value = serde_json::from_slice(&fs::read(&file)?)?;
        let p = record["plan"].clone();
        let digest = p["plan_digest"].as_str().context("计划摘要缺失")?;
        if Some(digest) != command.plan_digest.as_deref()
            || plan_digest(&p)? != digest
            || p["code"].as_str() != command.code.as_deref()
        {
            bail!("安装计划已改变，请重新预览")
        }
        let target = PathBuf::from(p["target"]["absolute"].as_str().context("目标路径缺失")?);
        let parent = target.parent().context("目标路径无效")?;
        if identity(parent)? != p["target"]["parent_identity"] {
            bail!("安装位置已改变，拒绝覆盖")
        }
        let code = command.code.as_deref().context("游戏代码缺失")?;
        let c = if p["schema_version"] == 2 {
            serde_json::from_value(p["content"].clone())?
        } else {
            self.legacy_content(&p)?
        };
        let state = record["journal"]["state"]
            .as_str()
            .unwrap_or("planned")
            .to_string();
        if state == "registered" {
            return Ok(self.install_event(&record, "install_result"));
        }
        if !p["registration_snapshot"].is_null() {
            let entry = self.config.entry(code)?;
            let snapshot = &p["registration_snapshot"];
            let current = if p["schema_version"] == 1 {
                json!({"code":entry["code"],"dir":entry["dir"],"config":entry["config"]})
            } else {
                entry
            };
            let mut registered = snapshot.clone();
            if registered.is_object() {
                registered["dir"] = json!(target);
                registered["config"] = json!(target.join("config.ini"));
            }
            let own_registration = current == registered
                && target.exists()
                && record["journal"]["payload_identity"] == identity(&target)?;
            if snapshot.is_object() && current != *snapshot && !own_registration {
                bail!("游戏路径配置已改变，请重新预览安装计划")
            }
        }
        let parent_root = Directory::open(parent)?;
        let job = parent.join(format!(".hoyo-install-{id}"));
        if !job.exists() {
            parent_root.mkdir(Path::new(&format!(".hoyo-install-{id}")))?;
            atomic_json(
                &job.join("identity.json"),
                &json!({"plan_id":id,"plan_digest":digest}),
            )?;
        } else {
            let marker = job.join("identity.json");
            if marker.exists() {
                let m: Value = serde_json::from_slice(&fs::read(marker)?)?;
                if m["plan_digest"] != digest {
                    bail!("暂存任务不匹配")
                }
            } else if record["journal"]["job_identity"] == identity(&job)?
                || fs::read_dir(&job)?.next().is_none()
            {
                atomic_json(&marker, &json!({"plan_id":id,"plan_digest":digest}))?;
            } else {
                bail!("暂存目录缺少身份，资源已保留")
            }
        }
        if !record["journal"]["job_identity"].is_null()
            && record["journal"]["job_identity"] != identity(&job)?
        {
            bail!("暂存目录身份改变，拒绝修改")
        }
        record["journal"]["job_identity"] = identity(&job)?;
        atomic_json(&file, &record)?;
        let payload = job.join("payload");
        let published =
            target.exists() && record["journal"]["payload_identity"] == identity(&target)?;
        if !published {
            if !target.exists()
                && !p["target"]["initial_identity"].is_null()
                && record["journal"]["empty_removal_intent"] != true
            {
                bail!("原目标目录已移除，请重新预览")
            }
            if target.exists() && identity(&target)? != p["target"]["initial_identity"] {
                bail!("目标目录已改变，拒绝覆盖")
            }
            if !record["journal"]["payload_identity"].is_null()
                && (!payload.exists()
                    || record["journal"]["payload_identity"] != identity(&payload)?)
            {
                bail!("暂存内容身份改变，拒绝覆盖")
            }
            parent_root.mkdir(Path::new(&format!(".hoyo-install-{id}/payload")))?;
            record["journal"]["payload_identity"] = identity(&payload)?;
            record["journal"]["state"] = json!("downloading");
            atomic_json(&file, &record)?;
            let root = Directory::open(&payload)?;
            let complete = c.assets.iter().all(|a| a.directory || valid(&root, a));
            if !complete {
                let missing: u64 = c
                    .assets
                    .iter()
                    .filter(|a| !a.directory && !valid(&root, a))
                    .map(|a| a.size)
                    .sum();
                if free_space(parent)? < missing + 16 * 1024 * 1024 {
                    bail!("目标磁盘剩余空间不足，暂存资源已保留")
                }
                self.deploy_with_spool(&c, &payload, sink.clone(), false, Some(job.join("spool")))
                    .await?;
                write_version(&payload, &c.version)?;
            } else {
                write_version(&payload, &c.version)?
            }
            verify_payload(&payload, &c)?;
            if identity(parent)? != p["target"]["parent_identity"]
                || identity(&job)? != record["journal"]["job_identity"]
                || identity(&payload)? != record["journal"]["payload_identity"]
            {
                bail!("发布目录身份改变，未登记完成")
            }
            record["journal"]["state"] = json!("publishing");
            atomic_json(&file, &record)?;
            if target.exists() {
                if fs::read_dir(&target)?.next().is_some() {
                    bail!("目标不再为空")
                }
                record["journal"]["empty_removal_intent"] = json!(true);
                atomic_json(&file, &record)?;
                parent_root.remove_empty(Path::new(target.file_name().context("目标名缺失")?))?;
            }
            parent_root.publish(
                Path::new(&format!(".hoyo-install-{id}/payload")),
                Path::new(target.file_name().context("目标名缺失")?),
            )?;
            record["journal"]["state"] = json!("published_unregistered");
            atomic_json(&file, &record)?;
        }
        let root = Directory::open(&target)?;
        for a in &c.assets {
            if !a.directory && !valid(&root, a) {
                bail!("已发布内容校验失败，未登记成功")
            }
        }
        if installed_version(&target)? != c.version {
            bail!("安装版本配置未通过校验")
        }
        if identity(&target)? != record["journal"]["payload_identity"] {
            bail!("已发布目录身份改变，未登记完成")
        }
        verify_payload(&target, &c)?;
        self.config.register(code, &target)?;
        record["journal"]["state"] = json!("registered");
        atomic_json(&file, &record)?;
        Ok(self.install_event(&record, "install_result"))
    }
    fn legacy_content(&self, p: &Value) -> Result<Content> {
        let mut assets = Vec::new();
        for a in p["assets"].as_array().context("旧计划资源无效")? {
            let mut chunks = Vec::new();
            for c in a["chunks"].as_array().context("旧计划分片无效")? {
                chunks.push(Chunk {
                    name: String::new(),
                    md5: c["md5"].as_str().context("旧计划校验值缺失")?.into(),
                    offset: c["offset"].as_u64().unwrap_or(0),
                    size: c["size"].as_u64().context("旧计划大小缺失")?,
                    compressed_size: c["compressed_size"].as_u64().unwrap_or(0),
                    url: c["url"].as_str().context("旧计划地址缺失")?.into(),
                    compressed: c["encoding"].as_str() == Some("zstd"),
                });
            }
            assets.push(Asset {
                name: a["path"].as_str().context("旧计划路径缺失")?.into(),
                md5: a["md5"].as_str().context("旧计划文件校验缺失")?.into(),
                size: a["size"].as_u64().context("旧计划文件大小缺失")?,
                directory: false,
                category: "game".into(),
                chunks,
            });
        }
        Ok(Content {
            code: p["code"].as_str().unwrap_or("").into(),
            version: p["version"].as_str().context("旧计划版本缺失")?.into(),
            branch: "main".into(),
            build_id: p["build_id"].as_str().unwrap_or("").into(),
            assets,
            categories: vec!["game".into()],
            previous_assets: vec![],
        })
    }
}
