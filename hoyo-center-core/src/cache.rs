use crate::{Event, Sink, config::Config, manifest::Chunk};
use anyhow::{Context, Result, bail};
use md5::{Digest, Md5};
use serde::{Deserialize, Serialize};
use sha2::Sha256;
use std::{
    collections::BTreeMap,
    fs::{self, File, OpenOptions},
    io::{Read, Seek, SeekFrom, Write},
    os::unix::fs::MetadataExt,
    path::{Path, PathBuf},
    sync::{
        Arc,
        atomic::{AtomicBool, AtomicU64, Ordering},
    },
    time::Instant,
};
#[derive(Clone, Serialize, Deserialize)]
pub struct Entry {
    pub offset: u64,
    pub size: u64,
    pub decoded_size: u64,
    pub md5: String,
    pub compressed: bool,
}
#[derive(Clone, Serialize, Deserialize)]
pub struct Index {
    pub schema: u32,
    pub game: String,
    #[serde(default)]
    pub game_name: String,
    pub region: String,
    #[serde(default)]
    pub from: String,
    pub version: String,
    pub file: String,
    #[serde(default)]
    pub fingerprint: String,
    #[serde(default)]
    pub manifest_key: String,
    pub complete: bool,
    pub size: u64,
    pub mtime_ns: i64,
    pub ctime_ns: i64,
    pub inode: u64,
    pub entries: BTreeMap<String, Entry>,
}
#[derive(Clone)]
pub struct Cache {
    pub scope: PathBuf,
    pub legacy: PathBuf,
    pub client: reqwest::Client,
    pub cancelled: Arc<AtomicBool>,
    pub network: Arc<AtomicU64>,
    pub reused: Arc<AtomicU64>,
    completed: Arc<AtomicU64>,
    acquired: Arc<std::sync::Mutex<BTreeMap<String, u64>>>,
    pub install_spool: Option<PathBuf>,
    pub sink: Sink,
    pub total: u64,
    pub speed_window: Arc<std::sync::Mutex<(Instant, u64)>>,
    pub transfers:
        Arc<tokio::sync::Mutex<std::collections::HashMap<String, Arc<tokio::sync::Mutex<()>>>>>,
    pub credited: Arc<std::sync::Mutex<std::collections::HashSet<String>>>,
    pub bundle: Arc<std::sync::Mutex<Option<Arc<Index>>>>,
}
pub fn key(url: &str) -> String {
    format!("{}.chunk", hex::encode(Md5::digest(url.as_bytes())))
}
pub fn decoded(bytes: &[u8], c: &Chunk) -> Result<Vec<u8>> {
    let b = if c.compressed {
        zstd::stream::decode_all(bytes)?
    } else {
        bytes.to_vec()
    };
    if b.len() as u64 != c.size || hex::encode(Md5::digest(&b)) != c.md5.to_ascii_lowercase() {
        bail!("资源分片校验失败")
    }
    Ok(b)
}
impl Cache {
    pub fn new(
        config: &Config,
        code: &str,
        version: &str,
        client: reqwest::Client,
        cancelled: Arc<AtomicBool>,
        sink: Sink,
        total: u64,
    ) -> Result<Self> {
        let scope = config.scope(code, version)?;
        Ok(Self {
            scope,
            legacy: config.spool.clone(),
            client,
            cancelled,
            network: Arc::new(AtomicU64::new(0)),
            reused: Arc::new(AtomicU64::new(0)),
            completed: Arc::new(AtomicU64::new(0)),
            acquired: Default::default(),
            install_spool: None,
            sink,
            total,
            speed_window: Arc::new(std::sync::Mutex::new((Instant::now(), 0))),
            transfers: Default::default(),
            credited: Default::default(),
            bundle: Default::default(),
        })
    }
    pub fn check_cancel(&self) -> Result<()> {
        if self.cancelled.load(Ordering::Relaxed) {
            bail!("任务已中断，资源和恢复记录已保留")
        }
        Ok(())
    }
    pub fn index(&self) -> Option<Arc<Index>> {
        if let Some(i) = self.bundle.lock().unwrap().as_ref() {
            return Some(i.clone());
        }
        let i: Index =
            serde_json::from_slice(&fs::read(self.scope.join("index.json")).ok()?).ok()?;
        if i.schema != 1
            || !i.file.starts_with("resources-")
            || !i.file.ends_with(".pack")
            || Path::new(&i.file).components().count() != 1
        {
            return None;
        }
        let i = Arc::new(i);
        *self.bundle.lock().unwrap() = Some(i.clone());
        Some(i)
    }
    pub fn trusted(&self, i: &Index) -> bool {
        fs::metadata(self.scope.join(&i.file)).is_ok_and(|m| {
            m.is_file()
                && m.len() == i.size
                && m.ino() == i.inode
                && m.mtime() * 1_000_000_000 + m.mtime_nsec() == i.mtime_ns
                && m.ctime() * 1_000_000_000 + m.ctime_nsec() == i.ctime_ns
        })
    }
    pub fn fast_complete_for(
        &self,
        code: &str,
        version: &str,
        region: &str,
        from: Option<&str>,
    ) -> bool {
        let accept = |cache: &Self, i: &Index| {
            i.complete
                && cache.trusted(i)
                && i.game == code
                && i.version == version
                && i.region == region
                && (i.from.is_empty() || from.is_some_and(|v| v == i.from))
        };
        if self.index().is_some_and(|i| accept(self, &i)) {
            return true;
        }
        let mut full = self.clone();
        full.scope = self.scope.join("full");
        full.bundle = Default::default();
        full.index()
            .is_some_and(|i| accept(&full, &i) && i.from.is_empty())
    }
    pub fn fast_complete(&self) -> bool {
        self.index().is_some_and(|i| i.complete && self.trusted(&i)) || {
            let mut full = self.clone();
            full.scope = self.scope.join("full");
            full.bundle = Default::default();
            full.index().is_some_and(|i| i.complete && full.trusted(&i))
        }
    }
    fn packed(&self, c: &Chunk) -> Result<Option<Vec<u8>>> {
        let Some(i) = self.index() else {
            return Ok(None);
        };
        let Some(e) = i
            .entries
            .get(&key(&c.url))
            .or_else(|| i.entries.get(&c.url))
        else {
            return Ok(None);
        };
        if e.decoded_size != c.size || e.md5 != c.md5 || e.compressed != c.compressed {
            return Ok(None);
        }
        let mut f = match File::open(self.scope.join(&i.file)) {
            Ok(f) => f,
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => return Ok(None),
            Err(e) => return Err(e.into()),
        };
        if e.offset
            .checked_add(e.size)
            .is_none_or(|end| end > f.metadata().map(|m| m.len()).unwrap_or(0))
        {
            return Ok(None);
        }
        f.seek(SeekFrom::Start(e.offset))?;
        let mut b = Vec::new();
        f.take(e.size).read_to_end(&mut b)?;
        Ok(decoded(&b, c).ok().map(|_| b))
    }
    pub fn local(&self, c: &Chunk) -> Result<Option<Vec<u8>>> {
        if self.scope.join("full").is_dir() {
            let mut full = self.clone();
            full.scope = self.scope.join("full");
            full.bundle = Default::default();
            if let Some(b) = full.packed(c)? {
                return Ok(Some(b));
            }
            if let Ok(b) = fs::read(full.scope.join(key(&c.url)))
                && decoded(&b, c).is_ok()
            {
                return Ok(Some(b));
            }
        }
        if let Some(b) = self.packed(c)? {
            return Ok(Some(b));
        }
        if let Some(spool) = &self.install_spool {
            let name = format!(
                "{}.chunk",
                hex::encode(Sha256::digest(format!("{}:{}", c.url, c.md5).as_bytes()))
            );
            if let Ok(b) = fs::read(spool.join(name))
                && decoded(&b, c).is_ok()
            {
                return Ok(Some(b));
            }
        }
        for base in [&self.scope, &self.legacy] {
            let p = base.join(key(&c.url));
            if let Ok(b) = fs::read(p)
                && decoded(&b, c).is_ok()
            {
                return Ok(Some(b));
            }
        }
        Ok(None)
    }
    pub(crate) fn set_completed(&self, c: &Chunk, bytes: u64) {
        let mut acquired = self.acquired.lock().unwrap();
        let old = acquired.insert(c.url.clone(), bytes).unwrap_or(0);
        if bytes >= old {
            self.completed.fetch_add(bytes - old, Ordering::Relaxed);
        } else {
            self.completed.fetch_sub(old - bytes, Ordering::Relaxed);
        }
    }
    pub fn progress(&self) {
        let bytes = self.network.load(Ordering::Relaxed);
        let mut window = self.speed_window.lock().unwrap();
        let elapsed = window.0.elapsed().as_secs_f64();
        if elapsed < 0.1 {
            return;
        }
        let speed = bytes.saturating_sub(window.1) as f64 / elapsed;
        *window = (Instant::now(), bytes);
        (self.sink)(Event {
            kind: "progress".into(),
            phase: Some("download".into()),
            completed: Some(self.completed.load(Ordering::Relaxed)),
            total: Some(self.total),
            unit: Some("bytes".into()),
            speed_bps: Some(speed),
            reused_bytes: Some(self.reused.load(Ordering::Relaxed)),
            ..Default::default()
        });
    }
    pub async fn fetch(&self, c: &Chunk) -> Result<Vec<u8>> {
        self.check_cancel()?;
        let lock = {
            let mut transfers = self.transfers.lock().await;
            transfers.entry(c.url.clone()).or_default().clone()
        };
        let _guard = lock.lock().await;
        if let Some(b) = self.local(c)? {
            if self.credited.lock().unwrap().insert(c.url.clone()) {
                self.reused.fetch_add(b.len() as u64, Ordering::Relaxed);
            }
            self.set_completed(c, b.len() as u64);
            self.progress();
            return decoded(&b, c);
        }
        fs::create_dir_all(&self.scope)?;
        let dest = self.scope.join(key(&c.url));
        let part = dest.with_extension("chunk.part");
        let mut candidates = vec![
            self.scope
                .join("full")
                .join(format!("{}.part", key(&c.url))),
            self.legacy.join(format!("{}.part", key(&c.url))),
        ];
        if let Some(spool) = &self.install_spool {
            candidates.push(spool.join(format!(
                "{}.chunk.partial",
                hex::encode(Sha256::digest(format!("{}:{}", c.url, c.md5).as_bytes()))
            )));
        }
        if !part.exists()
            && let Some(old) = candidates.iter().find(|p| p.is_file())
        {
            fs::copy(old, &part)?;
        }
        let expected = if c.compressed {
            c.compressed_size
        } else {
            c.size
        };
        let mut prefix = fs::metadata(&part).map(|m| m.len()).unwrap_or(0);
        if prefix > expected {
            prefix = 0;
        }
        let mut last = None;
        for _ in 0..3 {
            self.check_cancel()?;
            match self.transfer(c, &part, expected, &mut prefix).await {
                Ok(()) => {
                    let b = fs::read(&part)?;
                    match decoded(&b, c) {
                        Ok(data) => {
                            fs::rename(&part, &dest)?;
                            let first_credit = self.credited.lock().unwrap().insert(c.url.clone());
                            if first_credit {
                                self.reused.fetch_add(prefix, Ordering::Relaxed);
                            }
                            self.set_completed(c, expected);
                            self.progress();
                            return Ok(data);
                        }
                        Err(e) => {
                            let _ = fs::remove_file(&part);
                            prefix = 0;
                            self.set_completed(c, 0);
                            last = Some(e)
                        }
                    }
                }
                Err(e) => last = Some(e),
            }
        }
        Err(last.unwrap_or_else(|| anyhow::anyhow!("资源下载失败")))
    }
    async fn transfer(
        &self,
        c: &Chunk,
        part: &Path,
        expected: u64,
        prefix: &mut u64,
    ) -> Result<()> {
        use futures_util::StreamExt;
        let offset = fs::metadata(part).map(|m| m.len()).unwrap_or(0);
        if offset == expected && expected > 0 {
            return Ok(());
        }
        let offset = if offset > expected && expected > 0 {
            fs::remove_file(part)?;
            0
        } else {
            offset
        };
        let mut req = self
            .client
            .get(&c.url)
            .header(reqwest::header::ACCEPT_ENCODING, "identity");
        if offset > 0 {
            req = req.header(reqwest::header::RANGE, format!("bytes={offset}-"));
        }
        let response = req.send().await?;
        if response.status() == reqwest::StatusCode::RANGE_NOT_SATISFIABLE {
            fs::remove_file(part)?;
            *prefix = 0;
            self.set_completed(c, 0);
            bail!("服务器拒绝断点，重新下载此分片")
        }
        let response = response.error_for_status()?;
        let append = offset > 0 && response.status() == reqwest::StatusCode::PARTIAL_CONTENT;
        if append {
            let range = response
                .headers()
                .get(reqwest::header::CONTENT_RANGE)
                .and_then(|s| s.to_str().ok())
                .context("缺少续传范围")?;
            if !range.starts_with(&format!("bytes {offset}-")) {
                bail!("续传范围不匹配")
            }
        }
        let mut file = OpenOptions::new()
            .create(true)
            .write(true)
            .append(append)
            .truncate(!append)
            .open(part)?;
        let mut size = if append { offset } else { 0 };
        if !append {
            *prefix = 0;
        }
        self.set_completed(c, size);
        let mut stream = response.bytes_stream();
        while let Some(b) = stream.next().await {
            self.check_cancel()?;
            let b = b?;
            size += b.len() as u64;
            if expected > 0 && size > expected {
                bail!("响应超过清单大小")
            }
            file.write_all(&b)?;
            self.network.fetch_add(b.len() as u64, Ordering::Relaxed);
            self.set_completed(c, size);
            self.progress();
        }
        file.sync_all()?;
        if expected > 0 && size != expected {
            bail!("下载未完成，断点已保留")
        }
        Ok(())
    }
    pub fn pack(
        &self,
        chunks: &[Chunk],
        code: &str,
        version: &str,
        region: &str,
        from: &str,
    ) -> Result<()> {
        self.check_cancel()?;
        let mut unique = BTreeMap::new();
        for c in chunks {
            unique.insert(key(&c.url), c);
        }
        if unique.len() < 128 {
            return Ok(());
        }
        if self.index().is_some_and(|i| {
            i.complete
                && self.trusted(&i)
                && unique.values().all(|c| {
                    i.entries.get(&c.url).is_some_and(|e| {
                        e.decoded_size == c.size && e.md5 == c.md5 && e.compressed == c.compressed
                    })
                })
        }) {
            return Ok(());
        }
        fs::create_dir_all(&self.scope)?;
        let name = format!("resources-{}.pack", uuid::Uuid::new_v4());
        let temp = self.scope.join(format!("{name}.tmp"));
        let mut out = OpenOptions::new()
            .create_new(true)
            .write(true)
            .open(&temp)?;
        let mut entries = BTreeMap::new();
        let mut fingerprint = Sha256::new();
        let mut offset = 0;
        for c in unique.values() {
            self.check_cancel()?;
            let b = self.local(c)?.context("部分分片尚未完成，无法打包")?;
            decoded(&b, c)?;
            out.write_all(&b)?;
            entries.insert(
                c.url.clone(),
                Entry {
                    offset,
                    size: b.len() as u64,
                    decoded_size: c.size,
                    md5: c.md5.clone(),
                    compressed: c.compressed,
                },
            );
            offset += b.len() as u64;
            fingerprint.update(format!(
                "{}\0{}\0{}\0{}
",
                c.url, c.size, c.md5, c.compressed
            ));
        }
        out.sync_all()?;
        drop(out);
        fs::rename(&temp, self.scope.join(&name))?;
        let m = fs::metadata(self.scope.join(&name))?;
        let index = Index {
            schema: 1,
            game: code.into(),
            game_name: crate::config::info(code)?.0.into(),
            region: region.into(),
            from: from.into(),
            version: version.into(),
            file: name,
            fingerprint: hex::encode(fingerprint.finalize()),
            manifest_key: String::new(),
            complete: true,
            size: m.len(),
            mtime_ns: m.mtime() * 1_000_000_000 + m.mtime_nsec(),
            ctime_ns: m.ctime() * 1_000_000_000 + m.ctime_nsec(),
            inode: m.ino(),
            entries,
        };
        crate::filesystem::atomic_json(
            &self.scope.join("index.json"),
            &serde_json::to_value(&index)?,
        )?;
        *self.bundle.lock().unwrap() = Some(Arc::new(index));
        for key in unique.keys() {
            let _ = fs::remove_file(self.scope.join(key));
        }
        Ok(())
    }
}
