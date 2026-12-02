use crate::config::Config;
use anyhow::{Context, Result, bail};
use md5::{Digest, Md5};
use serde::{Deserialize, Serialize};
use serde_json::Value;
use std::time::Duration;
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Chunk {
    pub name: String,
    pub md5: String,
    pub offset: u64,
    pub size: u64,
    pub compressed_size: u64,
    pub url: String,
    pub compressed: bool,
}
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Asset {
    pub name: String,
    pub md5: String,
    pub size: u64,
    pub directory: bool,
    pub category: String,
    pub chunks: Vec<Chunk>,
}
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Content {
    pub code: String,
    pub version: String,
    pub branch: String,
    pub build_id: String,
    pub assets: Vec<Asset>,
    pub categories: Vec<String>,
    #[serde(default)]
    pub previous_assets: Vec<Asset>,
}
#[derive(Clone)]
pub struct Catalog {
    pub client: reqwest::Client,
    pub api: String,
    pub launcher: String,
    pub sophon: String,
    pub plat_app: String,
    pub region: String,
}
fn n(v: &Value) -> u64 {
    v.as_u64().or_else(|| v.as_str()?.parse().ok()).unwrap_or(0)
}
fn flag(v: &Value) -> bool {
    v.as_bool().unwrap_or_else(|| {
        v.as_i64().is_some_and(|n| n != 0) || matches!(v.as_str(), Some("true" | "1" | "yes"))
    })
}
#[derive(Clone, PartialEq, prost::Message)]
struct ProtoManifest {
    #[prost(message, repeated, tag = "1")]
    assets: Vec<ProtoAsset>,
}
#[derive(Clone, PartialEq, prost::Message)]
struct ProtoAsset {
    #[prost(string, tag = "1")]
    name: String,
    #[prost(message, repeated, tag = "2")]
    chunks: Vec<ProtoChunk>,
    #[prost(int32, tag = "3")]
    kind: i32,
    #[prost(uint64, tag = "4")]
    size: u64,
    #[prost(string, tag = "5")]
    md5: String,
}
#[derive(Clone, PartialEq, prost::Message)]
struct ProtoChunk {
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
impl Catalog {
    pub fn new(config: &Config) -> Result<Self> {
        let cn = config.region == "cn";
        Ok(Self {
            client: reqwest::Client::builder()
                .connect_timeout(Duration::from_secs(20))
                .read_timeout(Duration::from_secs(30))
                .build()?,
            api: if cn {
                "https://hyp-api.mihoyo.com"
            } else {
                "https://sg-hyp-api.hoyoverse.com"
            }
            .into(),
            launcher: if cn { "jGHBHlcOq1" } else { "VYTpXlbWo8" }.into(),
            sophon: if cn {
                "https://api-takumi.mihoyo.com"
            } else {
                "https://sg-public-api.hoyoverse.com"
            }
            .into(),
            plat_app: if cn { "ddxf5qt290cg" } else { "ddxf6vlr1reo" }.into(),
            region: config.sophon_region.clone(),
        })
    }
    pub async fn json(&self, url: &str) -> Result<Value> {
        let v: Value = self
            .client
            .get(url)
            .timeout(Duration::from_secs(30))
            .send()
            .await?
            .error_for_status()?
            .json()
            .await?;
        if v["retcode"].as_i64().unwrap_or(0) != 0 {
            bail!("官方接口未返回可用数据: {}", v["message"])
        }
        Ok(v)
    }
    pub async fn game_id(&self, code: &str) -> Result<String> {
        let v = self
            .json(&format!(
                "{}/hyp/hyp-connect/api/getGames?launcher_id={}&language=zh-cn",
                self.api, self.launcher
            ))
            .await?;
        v["data"]["games"]
            .as_array()
            .context("官方游戏列表无效")?
            .iter()
            .find(|g| {
                g["biz"]
                    .as_str()
                    .is_some_and(|s| s.split('_').next() == Some(code))
            })
            .and_then(|g| g["id"].as_str())
            .map(str::to_owned)
            .context("官方目录中没有此游戏")
    }
    pub async fn branches(&self, code: &str) -> Result<(String, Value)> {
        let id = self.game_id(code).await?;
        let v = self
            .json(&format!(
                "{}/hyp/hyp-connect/api/getGameBranches?launcher_id={}&game_ids[]={}",
                self.api, self.launcher, id
            ))
            .await?;
        let branch = v["data"]["game_branches"]
            .as_array()
            .and_then(|a| a.iter().find(|g| g["game"]["id"] == id))
            .cloned()
            .context("官方版本分支不可用")?;
        Ok((id, branch))
    }
    pub async fn content(
        &self,
        code: &str,
        version: Option<&str>,
        predownload: bool,
    ) -> Result<Content> {
        let (id, b) = self.branches(code).await?;
        let key = if predownload { "pre_download" } else { "main" };
        let branch = &b[key];
        let tag = version
            .or_else(|| branch["tag"].as_str())
            .context("此游戏当前没有预下载版本")?;
        let password = branch["password"].as_str().unwrap_or("");
        let package = branch["package_id"]
            .as_str()
            .context("游戏不提供 Sophon 完整清单")?;
        let url = format!(
            "{}/downloader/sophon_chunk/api/getBuild?game_id={}&branch={}&package_id={}&password={}&plat_app={}&tag={}",
            self.sophon,
            id,
            if predownload { "predownload" } else { "main" },
            package,
            password,
            self.plat_app,
            tag
        );
        let build = self.json(&url).await?;
        if build["data"]["tag"].as_str() != Some(tag) {
            bail!("官方资源版本与请求版本不一致，未接受清单")
        }
        let manifests = build["data"]["manifests"]
            .as_array()
            .context("缺少官方资源清单")?;
        let mut assets = Vec::new();
        let mut categories = Vec::new();
        for m in manifests {
            let category = m["matching_field"].as_str().unwrap_or("game");
            if flag(&m["manifest_download"]["encryption"])
                || flag(&m["chunk_download"]["encryption"])
            {
                bail!("官方资源采用不支持的加密格式")
            };
            let prefix = m["manifest_download"]["url_prefix"]
                .as_str()
                .context("缺少清单地址")?;
            let manifest_id = m["manifest"]["id"].as_str().context("缺少清单标识")?;
            let bytes = self
                .client
                .get(format!(
                    "{}/{}{}",
                    prefix.trim_end_matches('/'),
                    manifest_id,
                    m["manifest_download"]["url_suffix"].as_str().unwrap_or("")
                ))
                .timeout(Duration::from_secs(30))
                .send()
                .await?
                .error_for_status()?
                .bytes()
                .await?;
            let decoded = if flag(&m["manifest_download"]["compression"]) {
                zstd::stream::decode_all(bytes.as_ref())?
            } else {
                bytes.to_vec()
            };
            let expected = m["manifest"]["checksum"]
                .as_str()
                .context("缺少清单校验值")?;
            if hex::encode(Md5::digest(&decoded)) != expected.to_ascii_lowercase() {
                bail!(
                    "官方清单 MD5 校验失败: got {} expected {} compression={} bytes={} decoded={}",
                    hex::encode(Md5::digest(&decoded)),
                    expected,
                    m["manifest_download"]["compression"],
                    bytes.len(),
                    decoded.len()
                )
            };
            use prost::Message;
            let proto = ProtoManifest::decode(decoded.as_slice())?;
            let base = m["chunk_download"]["url_prefix"]
                .as_str()
                .context("缺少资源地址")?;
            let compressed = flag(&m["chunk_download"]["compression"]);
            for a in proto.assets {
                crate::filesystem::relative(std::path::Path::new(&a.name))?;
                let chunks = a
                    .chunks
                    .into_iter()
                    .map(|c| Chunk {
                        url: format!(
                            "{}/{}{}",
                            base.trim_end_matches('/'),
                            c.name,
                            m["chunk_download"]["url_suffix"].as_str().unwrap_or("")
                        ),
                        name: c.name,
                        md5: c.md5,
                        offset: c.offset,
                        size: c.size,
                        compressed_size: c.compressed_size,
                        compressed,
                    })
                    .collect();
                assets.push(Asset {
                    directory: a.kind != 0 || a.md5.is_empty(),
                    name: a.name,
                    md5: a.md5,
                    size: a.size,
                    category: category.into(),
                    chunks,
                });
            }
            categories.push(category.into());
            let _ = n(&m["stats"]["file_count"]);
        }
        let mut seen = std::collections::HashMap::<String, (u64, String)>::new();
        for a in &assets {
            if let Some((size, hash)) = seen.insert(a.name.clone(), (a.size, a.md5.clone()))
                && (size != a.size || hash != a.md5)
            {
                bail!("官方清单包含冲突文件")
            }
            if !a.directory {
                let mut offset = 0;
                for c in &a.chunks {
                    if c.offset != offset
                        || c.size == 0
                        || c.md5.len() != 32
                        || c.name.contains(['/', '\\', '?'])
                    {
                        bail!("官方分片布局无效")
                    }
                    offset = offset.checked_add(c.size).context("官方分片大小溢出")?;
                }
                if offset != a.size || a.md5.len() != 32 {
                    bail!("官方文件布局无效")
                }
            }
        }
        let mut names = std::collections::HashSet::new();
        assets.retain(|a| names.insert(a.name.clone()));
        if !assets.iter().any(|a| a.category == "game") {
            bail!("官方完整清单缺少本体")
        }
        Ok(Content {
            code: code.into(),
            version: tag.into(),
            branch: key.into(),
            build_id: build["data"]["build_id"].as_str().unwrap_or("").into(),
            assets,
            categories,
            previous_assets: vec![],
        })
    }
}
