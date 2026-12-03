use anyhow::Result;
use hoyo_center_core::{
    cache::{Cache, Entry, Index, key},
    manifest::{Asset, Chunk, Content},
    *,
};
use md5::{Digest, Md5};
use serde_json::json;
use sha2::Sha256;
use std::{
    collections::HashMap,
    fs,
    io::{Read, Write},
    net::TcpListener,
    sync::{
        Arc, Mutex,
        atomic::{AtomicBool, Ordering},
    },
    thread,
};
fn md5(b: &[u8]) -> String {
    hex::encode(Md5::digest(b))
}
fn sink() -> Sink {
    Arc::new(|_| {})
}
struct Server {
    url: String,
    routes: Arc<Mutex<HashMap<String, Vec<u8>>>>,
    requests: Arc<Mutex<Vec<String>>>,
    stop: Arc<AtomicBool>,
    join: Option<thread::JoinHandle<()>>,
    ignore_range: Arc<AtomicBool>,
    interrupt_once: Arc<AtomicBool>,
}
impl Server {
    fn new() -> Self {
        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        listener.set_nonblocking(true).unwrap();
        let url = format!("http://{}", listener.local_addr().unwrap());
        let routes = Arc::new(Mutex::new(HashMap::<String, Vec<u8>>::new()));
        let requests = Arc::new(Mutex::new(vec![]));
        let stop = Arc::new(AtomicBool::new(false));
        let ignore_range = Arc::new(AtomicBool::new(false));
        let interrupt_once = Arc::new(AtomicBool::new(false));
        let interrupt = interrupt_once.clone();
        let (r, q, s, ignore) = (
            routes.clone(),
            requests.clone(),
            stop.clone(),
            ignore_range.clone(),
        );
        let join = thread::spawn(move || {
            while !s.load(Ordering::Relaxed) {
                match listener.accept() {
                    Ok((mut c, _)) => {
                        c.set_read_timeout(Some(std::time::Duration::from_secs(1)))
                            .unwrap();
                        let mut data = vec![];
                        let mut b = [0; 4096];
                        while let Ok(n) = c.read(&mut b) {
                            if n == 0 {
                                break;
                            }
                            data.extend_from_slice(&b[..n]);
                            if data.windows(4).any(|w| {
                                w == b"

"
                            }) {
                                break;
                            }
                        }
                        let text = String::from_utf8_lossy(&data);
                        let path = text
                            .split_whitespace()
                            .nth(1)
                            .unwrap_or("/")
                            .split('?')
                            .next()
                            .unwrap()
                            .to_string();
                        q.lock().unwrap().push(text.to_string());
                        let body = r.lock().unwrap().get(&path).cloned();
                        let mut code = "200 OK";
                        let mut extra = String::new();
                        let mut body = body.unwrap_or_else(|| b"not found".to_vec());
                        if path.ends_with("/getBuild")
                            && let Ok(mut response) =
                                serde_json::from_slice::<serde_json::Value>(&body)
                            && response["data"]["tag"] == "echo-request"
                        {
                            let tag = text
                                .split_whitespace()
                                .nth(1)
                                .unwrap_or("")
                                .split(['?', '&'])
                                .find_map(|p| p.strip_prefix("tag="))
                                .unwrap_or("1.0.0");
                            response["data"]["tag"] = json!(tag);
                            body = serde_json::to_vec(&response).unwrap();
                        }
                        if !r.lock().unwrap().contains_key(&path) {
                            code = "404 Not Found"
                        }
                        if !ignore.load(Ordering::Relaxed)
                            && let Some(offset) = text.lines().find_map(|l| {
                                l.to_lowercase()
                                    .strip_prefix("range: bytes=")
                                    .and_then(|s| s.split('-').next()?.parse::<usize>().ok())
                            })
                        {
                            if offset >= body.len() {
                                code = "416 Range Not Satisfiable";
                                body.clear();
                            } else {
                                code = "206 Partial Content";
                                extra = format!(
                                    "Content-Range: bytes {offset}-{}/{}
",
                                    body.len() - 1,
                                    body.len()
                                );
                                body = body[offset..].to_vec();
                            }
                        }
                        let head = format!(
                            "HTTP/1.1 {code}
Content-Length: {}
{extra}Connection: close

",
                            body.len()
                        );
                        let _ = c.write_all(head.as_bytes());
                        if interrupt.swap(false, Ordering::Relaxed) {
                            let _ = c.write_all(&body[..body.len() / 2]);
                        } else {
                            let _ = c.write_all(&body);
                        }
                    }
                    Err(_) => thread::sleep(std::time::Duration::from_millis(2)),
                }
            }
        });
        Self {
            url,
            routes,
            requests,
            stop,
            join: Some(join),
            ignore_range,
            interrupt_once,
        }
    }
    fn put(&self, p: &str, b: Vec<u8>) {
        self.routes.lock().unwrap().insert(p.into(), b);
    }
    fn chunk_requests(&self) -> usize {
        self.requests
            .lock()
            .unwrap()
            .iter()
            .filter(|s| s.starts_with("GET /chunks/"))
            .count()
    }
}
impl Drop for Server {
    fn drop(&mut self) {
        self.stop.store(true, Ordering::Relaxed);
        self.join.take().unwrap().join().unwrap();
    }
}
fn setup() -> (tempfile::TempDir, Engine) {
    let t = tempfile::tempdir().unwrap();
    fs::write(
        t.path().join("games.json"),
        json!([{"code":"hyg","name":"星布谷地","dir":null,"custom":"keep"}]).to_string(),
    )
    .unwrap();
    fs::write(
        t.path().join("config.json"),
        json!({"cacheDir":"cache"}).to_string(),
    )
    .unwrap();
    let e = Engine::open(t.path().into()).unwrap();
    (t, e)
}
fn content(url: &str, bytes: &[u8]) -> Content {
    Content {
        code: "hyg".into(),
        version: "1.0.0".into(),
        branch: "main".into(),
        build_id: "fixture".into(),
        categories: vec!["game".into()],
        previous_assets: vec![],
        assets: vec![Asset {
            name: "PetitPlanet.exe".into(),
            size: bytes.len() as u64,
            md5: md5(bytes),
            directory: false,
            category: "game".into(),
            chunks: vec![Chunk {
                name: "payload".into(),
                md5: md5(bytes),
                offset: 0,
                size: bytes.len() as u64,
                compressed_size: bytes.len() as u64,
                url: format!("{url}/chunks/payload"),
                compressed: false,
            }],
        }],
    }
}
#[derive(Clone, PartialEq, prost::Message)]
struct Proto {
    #[prost(message, repeated, tag = "1")]
    assets: Vec<PA>,
}
#[derive(Clone, PartialEq, prost::Message)]
struct PA {
    #[prost(string, tag = "1")]
    name: String,
    #[prost(message, repeated, tag = "2")]
    chunks: Vec<PC>,
    #[prost(uint64, tag = "4")]
    size: u64,
    #[prost(string, tag = "5")]
    md5: String,
}
#[derive(Clone, PartialEq, prost::Message)]
struct PC {
    #[prost(string, tag = "1")]
    name: String,
    #[prost(string, tag = "2")]
    md5: String,
    #[prost(uint64, tag = "3")]
    offset: u64,
    #[prost(uint64, tag = "4")]
    compressed_size: u64,
    #[prost(uint64, tag = "5")]
    size: u64,
}
fn official(e: &mut Engine, s: &Server, bytes: &[u8]) {
    use prost::Message;
    e.catalog.api = s.url.clone();
    e.catalog.sophon = s.url.clone();
    s.put(
        "/hyp/hyp-connect/api/getGames",
        serde_json::to_vec(&json!({"data":{"games":[{"id":"fixture","biz":"hyg_cn"}]}})).unwrap(),
    );
    s.put("/hyp/hyp-connect/api/getGameBranches",serde_json::to_vec(&json!({"data":{"game_branches":[{"game":{"id":"fixture"},"main":{"tag":"1.0.0","package_id":"fixture","password":""},"pre_download":null}]}})).unwrap());
    let compressed = zstd::stream::encode_all(bytes, 1).unwrap();
    let mut manifest = Proto {
        assets: vec![PA {
            name: "PetitPlanet.exe".into(),
            size: bytes.len() as u64,
            md5: md5(bytes),
            chunks: vec![PC {
                name: "payload".into(),
                md5: md5(bytes),
                offset: 0,
                compressed_size: compressed.len() as u64,
                size: bytes.len() as u64,
            }],
        }],
    };
    let main = manifest.assets[0].clone();
    for name in [
        "GameAssembly.dll",
        "UnityPlayer.dll",
        "PetitPlanet_Data/globalgamemanagers",
        "PetitPlanet_Data/boot.config",
    ] {
        let mut a = main.clone();
        a.name = name.into();
        manifest.assets.push(a);
    }
    let manifest = manifest.encode_to_vec();
    s.put(
        "/manifests/main",
        zstd::stream::encode_all(manifest.as_slice(), 1).unwrap(),
    );
    s.put("/chunks/payload", compressed);
    let manifests: Vec<_> = ["game", "zh-cn", "en-us", "ja-jp", "ko-kr"].iter().map(|category| json!({"matching_field":category,"manifest":{"id":"main","checksum":md5(&manifest)},"manifest_download":{"url_prefix":format!("{}/manifests",s.url),"compression":1,"encryption":0},"chunk_download":{"url_prefix":format!("{}/chunks",s.url),"compression":"1","encryption":"0"}})).collect();
    s.put(
        "/downloader/sophon_chunk/api/getBuild",
        serde_json::to_vec(
            &json!({"data":{"tag":"echo-request","build_id":"MGbZdCUERe2N","manifests":manifests}}),
        )
        .unwrap(),
    );
}
#[tokio::test]
async fn official_manifest_predownload_install_and_repair_chain() -> Result<()> {
    let (t, mut e) = setup();
    let s = Server::new();
    let bytes = b"a complete synthetic executable";
    official(&mut e, &s, bytes);
    let events = e
        .execute(
            Command::new(Operation::Availability, Some("hyg".into())),
            sink(),
        )
        .await?;
    assert!(events[0].predownload.as_ref().unwrap().available);
    e.execute(
        Command::new(Operation::Precheck, Some("hyg".into())),
        sink(),
    )
    .await?;
    e.execute(
        Command::new(Operation::Predownload, Some("hyg".into())),
        sink(),
    )
    .await?;
    assert_eq!(s.chunk_requests(), 1);
    let mut preview = Command::new(Operation::SetPath, Some("hyg".into()));
    preview.path = Some(t.path().into());
    let target = e.execute(preview, sink()).await?.pop().unwrap();
    assert_eq!(target.kind, "install_target");
    assert!(!t.path().join("PetitPlanet Game").exists());
    let build_path = "/downloader/sophon_chunk/api/getBuild";
    let build = s.routes.lock().unwrap()[build_path].clone();
    for invalid in ["version", "build", "categories"] {
        let mut changed: serde_json::Value = serde_json::from_slice(&build)?;
        match invalid {
            "version" => changed["data"]["tag"] = json!("9.9.9"),
            "build" => changed["data"]["build_id"] = json!("wrong-build"),
            _ => changed["data"]["manifests"]
                .as_array_mut()
                .unwrap()
                .truncate(1),
        }
        s.put(build_path, serde_json::to_vec(&changed)?);
        let mut rejected = Command::new(Operation::InstallPreview, Some("hyg".into()));
        rejected.path = Some(t.path().join("invalid-target"));
        assert!(
            e.execute(rejected, sink()).await.is_err(),
            "incomplete or mismatched official content must not be accepted"
        );
        assert!(!t.path().join("invalid-target").exists());
    }
    s.put(build_path, build);
    let mut preview = Command::new(Operation::InstallPreview, Some("hyg".into()));
    preview.path = Some(t.path().join("PetitPlanet Game"));
    let p = e.execute(preview, sink()).await?.pop().unwrap();
    let mut install = Command::new(Operation::InstallApply, Some("hyg".into()));
    install.plan_id = p.plan_id;
    install.plan_digest = p.plan_digest;
    e.execute(install, sink()).await?;
    assert_eq!(s.chunk_requests(), 1, "cached install must not re-download");
    let dir = t.path().join("PetitPlanet Game");
    assert_eq!(fs::read(dir.join("PetitPlanet.exe"))?, bytes);
    assert_eq!(hoyo_center_core::config::installed_version(&dir)?, "1.0.0");
    fs::write(dir.join("extra.txt"), b"keep")?;
    fs::write(dir.join("PetitPlanet.exe"), b"bad")?;
    let checked = e
        .execute(
            Command::new(Operation::RepairCheck, Some("hyg".into())),
            sink(),
        )
        .await?;
    assert_eq!(checked[0].repair_needed, Some(true));
    assert_eq!(fs::read(dir.join("PetitPlanet.exe"))?, b"bad");
    e.execute(
        Command::new(Operation::RepairApply, Some("hyg".into())),
        sink(),
    )
    .await?;
    assert_eq!(fs::read(dir.join("PetitPlanet.exe"))?, bytes);
    assert_eq!(fs::read(dir.join("extra.txt"))?, b"keep");
    assert_eq!(s.chunk_requests(), 1);
    assert_eq!(e.config.entry("hyg")?["custom"], "keep");
    let config = t.path().join("external-version.ini");
    fs::rename(dir.join("config.ini"), &config)?;
    let mut entries = e.config.entries()?;
    entries[0]["config"] = json!("external-version.ini");
    fs::write(&e.config.games_file, serde_json::to_vec(&entries)?)?;
    fs::write(&config, "[General]\ngame_version=0.9.0\n")?;
    e.execute(Command::new(Operation::Check, Some("hyg".into())), sink())
        .await?;
    e.execute(Command::new(Operation::Apply, Some("hyg".into())), sink())
        .await?;
    assert_eq!(e.config.version("hyg")?, "1.0.0");
    assert!(!dir.join("config.ini").exists());
    assert!(
        fs::read_to_string(t.path().join("external-version.ini.bak"))?
            .contains("game_version=0.9.0")
    );
    assert_eq!(
        s.chunk_requests(),
        1,
        "official update must reuse complete files"
    );
    fs::rename(&config, dir.join("config.ini"))?;
    entries[0]["config"] = json!("");
    fs::write(&e.config.games_file, serde_json::to_vec(&entries)?)?;
    e.config.write_version("hyg", "1.0.1")?;
    assert_eq!(e.config.version("hyg")?, "1.0.1");
    assert!(fs::read_to_string(dir.join("config.ini.bak"))?.contains("game_version=1.0.0"));
    Ok(())
}
#[tokio::test]
async fn range_resume_ignored_range_and_corrupt_cache() -> Result<()> {
    let (t, e) = setup();
    let s = Server::new();
    let bytes = b"synthetic transfer body";
    s.put("/chunks/payload", bytes.to_vec());
    let c = content(&s.url, bytes);
    let ch = &c.assets[0].chunks[0];
    for ignore in [false, true] {
        let cache = Cache::new(
            &e.config,
            "hyg",
            if ignore { "2.0.0" } else { "1.0.0" },
            e.catalog.client.clone(),
            Arc::new(AtomicBool::new(false)),
            sink(),
            bytes.len() as u64,
        )?;
        fs::create_dir_all(&cache.scope)?;
        fs::write(
            cache.scope.join(format!("{}.part", key(&ch.url))),
            &bytes[..5],
        )?;
        s.ignore_range.store(ignore, Ordering::Relaxed);
        assert_eq!(cache.fetch(ch).await?, bytes);
        let reused = cache.reused.load(Ordering::Relaxed);
        assert_eq!(cache.fetch(ch).await?, bytes);
        assert_eq!(
            cache.reused.load(Ordering::Relaxed),
            reused,
            "fresh network bytes must not count as cache reuse on deployment"
        );
        assert_eq!(
            cache.network.load(Ordering::Relaxed) + reused,
            bytes.len() as u64
        );
        assert!(
            s.requests
                .lock()
                .unwrap()
                .last()
                .unwrap()
                .to_ascii_lowercase()
                .contains("range: bytes=5-")
        );
        assert_eq!(
            cache.network.load(Ordering::Relaxed),
            if ignore {
                bytes.len() as u64
            } else {
                bytes.len() as u64 - 5
            }
        );
    }
    let cache = Cache::new(
        &e.config,
        "hyg",
        "3.0.0",
        e.catalog.client.clone(),
        Arc::new(AtomicBool::new(false)),
        sink(),
        bytes.len() as u64,
    )?;
    fs::create_dir_all(&cache.scope)?;
    fs::write(cache.scope.join(key(&ch.url)), b"corrupt")?;
    fs::write(cache.scope.join(format!("{}.part", key(&ch.url))), bytes)?;
    let requests = s.chunk_requests();
    assert_eq!(cache.fetch(ch).await?, bytes);
    assert_eq!(cache.fetch(ch).await?, bytes);
    assert_eq!(
        s.chunk_requests(),
        requests,
        "complete partial file must be promoted without downloading"
    );
    assert_eq!(cache.network.load(Ordering::Relaxed), 0);
    assert_eq!(cache.reused.load(Ordering::Relaxed), bytes.len() as u64);
    let cache = Cache::new(
        &e.config,
        "hyg",
        "4.0.0",
        e.catalog.client.clone(),
        Arc::new(AtomicBool::new(false)),
        sink(),
        bytes.len() as u64,
    )?;
    fs::create_dir_all(&cache.scope)?;
    fs::write(
        cache.scope.join(format!("{}.part", key(&ch.url))),
        vec![0; bytes.len()],
    )?;
    assert_eq!(cache.fetch(ch).await?, bytes);
    assert_eq!(cache.fetch(ch).await?, bytes);
    assert_eq!(
        cache.reused.load(Ordering::Relaxed),
        0,
        "corrupt full partial is not reusable data"
    );
    assert_eq!(cache.network.load(Ordering::Relaxed), bytes.len() as u64);
    // A single fetch may disconnect and resume; only pre-task bytes are reused.
    for (version, prefix, ignore) in [
        ("retry-fresh", 0, false),
        ("retry-prefix", 4, false),
        ("retry-restart", 4, true),
    ] {
        let events = Arc::new(Mutex::new(Vec::<Event>::new()));
        let captured = events.clone();
        let cache = Cache::new(
            &e.config,
            "hyg",
            version,
            e.catalog.client.clone(),
            Arc::new(AtomicBool::new(false)),
            Arc::new(move |event| captured.lock().unwrap().push(event)),
            bytes.len() as u64,
        )?;
        fs::create_dir_all(&cache.scope)?;
        if prefix > 0 {
            fs::write(
                cache.scope.join(format!("{}.part", key(&ch.url))),
                &bytes[..prefix],
            )?;
        }
        s.ignore_range.store(ignore, Ordering::Relaxed);
        s.interrupt_once.store(true, Ordering::Relaxed);
        assert_eq!(cache.fetch(ch).await?, bytes);
        assert_eq!(cache.fetch(ch).await?, bytes);
        assert_eq!(
            cache.reused.load(Ordering::Relaxed),
            if ignore { 0 } else { prefix as u64 }
        );
        std::thread::sleep(std::time::Duration::from_millis(110));
        cache.progress();
        let events = events.lock().unwrap();
        assert_eq!(events.last().unwrap().completed, Some(bytes.len() as u64));
        assert!(
            events
                .iter()
                .all(|e| e.completed.unwrap_or(0) <= e.total.unwrap_or(u64::MAX))
        );
    }
    drop(t);
    Ok(())
}
#[tokio::test]
async fn reordered_chunks_truncation_and_failed_write_preserve_original() -> Result<()> {
    let (t, e) = setup();
    let s = Server::new();
    let dir = t.path().join("game");
    fs::create_dir(&dir)?;
    let mut c = content(&s.url, b"BA");
    c.assets[0].chunks = vec![
        Chunk {
            name: "B".into(),
            md5: md5(b"B"),
            offset: 0,
            size: 1,
            compressed_size: 1,
            url: format!("{}/chunks/B", s.url),
            compressed: false,
        },
        Chunk {
            name: "A".into(),
            md5: md5(b"A"),
            offset: 1,
            size: 1,
            compressed_size: 1,
            url: format!("{}/chunks/A", s.url),
            compressed: false,
        },
    ];
    s.put("/chunks/B", b"B".to_vec());
    s.put("/chunks/A", b"A".to_vec());
    fs::write(dir.join("PetitPlanet.exe"), b"AB")?;
    let mut old = c.assets[0].clone();
    old.chunks[0].offset = 1;
    old.chunks[1].offset = 0;
    c.previous_assets = vec![old];
    e.deploy(&c, &dir, sink(), false).await?;
    assert_eq!(fs::read(dir.join("PetitPlanet.exe"))?, b"BA");
    assert_eq!(
        s.chunk_requests(),
        0,
        "reordered existing chunks must be reusable"
    );
    // Cross-file swap must keep the original source inode alive after A is replaced.
    let mut swap = content(&s.url, b"Y");
    swap.assets[0].name = "A".into();
    let mut other = content(&s.url, b"X").assets.remove(0);
    other.name = "B".into();
    swap.assets[0].chunks[0].url = format!("{}/chunks/Y", s.url);
    other.chunks[0].url = format!("{}/chunks/X", s.url);
    swap.assets.push(other);
    swap.previous_assets = swap.assets.iter().rev().cloned().collect();
    swap.previous_assets[0].name = "A".into();
    swap.previous_assets[1].name = "B".into();
    for i in 0..150 {
        let bytes = (i as u64).to_le_bytes();
        let mut source = content(&s.url, &bytes).assets.remove(0);
        source.name = format!("source-{i}");
        fs::write(dir.join(&source.name), bytes)?;
        swap.previous_assets.push(source);
    }
    fs::write(dir.join("A"), b"X")?;
    fs::write(dir.join("B"), b"Y")?;
    e.deploy(&swap, &dir, sink(), false).await?;
    assert_eq!(fs::read(dir.join("A"))?, b"Y");
    assert_eq!(fs::read(dir.join("B"))?, b"X");
    assert_eq!(
        s.chunk_requests(),
        0,
        "cross-file reuse must not fall back to network"
    );
    fs::write(dir.join("PetitPlanet.exe"), b"B")?;
    e.deploy(&c, &dir, sink(), false).await?;
    assert_eq!(fs::read(dir.join("PetitPlanet.exe"))?, b"BA");
    c.assets[0].md5 = md5(b"invalid");
    assert!(e.deploy(&c, &dir, sink(), false).await.is_err());
    assert_eq!(fs::read(dir.join("PetitPlanet.exe"))?, b"BA");
    Ok(())
}
#[tokio::test]
async fn go_bundle_and_partial_legacy_cache_are_reusable() -> Result<()> {
    use std::os::unix::fs::MetadataExt;
    let (t, e) = setup();
    let s = Server::new();
    let bytes = b"old Go bundle data";
    let c = content(&s.url, bytes);
    let ch = &c.assets[0].chunks[0];
    let scope = e.config.scope("hyg", "1.0.0")?;
    fs::create_dir_all(&scope)?;
    let pack = scope.join("resources-fixture.pack");
    fs::write(&pack, bytes)?;
    let m = fs::metadata(&pack)?;
    let index = Index {
        schema: 1,
        game: "hyg".into(),
        game_name: "星布谷地".into(),
        region: "CNREL".into(),
        from: String::new(),
        version: "1.0.0".into(),
        file: "resources-fixture.pack".into(),
        fingerprint: String::new(),
        manifest_key: String::new(),
        complete: true,
        size: m.len(),
        mtime_ns: m.mtime() * 1_000_000_000 + m.mtime_nsec(),
        ctime_ns: m.ctime() * 1_000_000_000 + m.ctime_nsec(),
        inode: m.ino(),
        entries: std::collections::BTreeMap::from([(
            ch.url.clone(),
            Entry {
                offset: 0,
                size: bytes.len() as u64,
                decoded_size: bytes.len() as u64,
                md5: md5(bytes),
                compressed: false,
            },
        )]),
    };
    fs::write(scope.join("index.json"), serde_json::to_vec(&index)?)?;
    let cache = Cache::new(
        &e.config,
        "hyg",
        "1.0.0",
        e.catalog.client.clone(),
        Arc::new(AtomicBool::new(false)),
        sink(),
        bytes.len() as u64,
    )?;
    assert!(cache.fast_complete());
    assert_eq!(cache.fetch(ch).await?, bytes);
    assert_eq!(s.chunk_requests(), 0);
    fs::write(&pack, b"bad")?;
    assert!(!cache.fast_complete());
    assert!(cache.local(ch)?.is_none());
    fs::remove_file(&pack)?;
    assert!(cache.local(ch)?.is_none());
    let full = scope.join("full");
    fs::create_dir(&full)?;
    let mut old_partial = ch.clone();
    old_partial.url = format!("{}/chunks/old-partial", s.url);
    s.put("/chunks/old-partial", bytes.to_vec());
    let partial_path = full.join(format!("{}.part", key(&old_partial.url)));
    fs::write(&partial_path, &bytes[..5])?;
    assert_eq!(cache.fetch(&old_partial).await?, bytes);
    assert!(
        s.requests
            .lock()
            .unwrap()
            .last()
            .unwrap()
            .to_ascii_lowercase()
            .contains("range: bytes=5-")
    );
    assert_eq!(fs::read(partial_path)?, &bytes[..5]);
    s.requests.lock().unwrap().clear();
    let spool = t.path().join("old-install-spool");
    fs::create_dir(&spool)?;
    let mut install_cache = cache.clone();
    install_cache.install_spool = Some(spool.clone());
    let mut spool_chunk = ch.clone();
    spool_chunk.url = format!("{}/chunks/old-spool", s.url);
    s.put("/chunks/old-spool", bytes.to_vec());
    let spool_path = spool.join(format!(
        "{}.chunk.partial",
        hex::encode(Sha256::digest(
            format!("{}:{}", spool_chunk.url, spool_chunk.md5).as_bytes()
        ))
    ));
    fs::write(&spool_path, &bytes[..5])?;
    assert_eq!(install_cache.fetch(&spool_chunk).await?, bytes);
    assert!(
        s.requests
            .lock()
            .unwrap()
            .last()
            .unwrap()
            .to_ascii_lowercase()
            .contains("range: bytes=5-")
    );
    assert_eq!(fs::read(spool_path)?, &bytes[..5]);
    s.requests.lock().unwrap().clear();
    fs::write(full.join(key(&ch.url)), bytes)?;
    assert_eq!(
        cache.fetch(ch).await?,
        bytes,
        "legacy full loose chunk without index must be reused"
    );
    assert_eq!(s.chunk_requests(), 0);
    fs::remove_file(full.join(key(&ch.url)))?;
    s.put("/chunks/payload", bytes.to_vec());
    assert_eq!(
        cache.fetch(ch).await?,
        bytes,
        "missing pack must allow network fallback"
    );
    assert_eq!(s.chunk_requests(), 1);
    drop(t);
    Ok(())
}
