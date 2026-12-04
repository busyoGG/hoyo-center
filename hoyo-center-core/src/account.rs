//! CN account QR login and the official ZZZ signal-search statistics service.
//! Credentials intentionally do not implement Debug or Serialize.
pub mod gacha;
use anyhow::{Context, Result, bail};
use reqwest::{Client, Response, header};
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};
use std::{collections::BTreeMap, time::Duration};

const PASSPORT: &str = "https://passport-api.miyoushe.com";
const APP_ID: &str = "bll8iq97cem8";
const STATS: &str = "https://act-api-takumi.mihoyo.com/event/nap_gacha_record";
pub const KEYRING: &str = "https://hoyo-center.local/accounts/mihoyo-cn";
#[derive(Clone)]
pub struct Credential {
    pub aid: String,
    pub cookie: String,
}
pub struct QrLogin {
    pub url: String,
    ticket: String,
    device: String,
}
pub enum QrState {
    Waiting,
    Scanned,
    Confirmed(Credential),
    Expired,
    Cancelled,
}
#[derive(Clone, Debug, Serialize, Deserialize, PartialEq, Eq)]
pub struct Role {
    pub game_uid: String,
    pub region: String,
    #[serde(default)]
    pub nickname: String,
    #[serde(default)]
    pub region_name: String,
}
#[derive(Clone)]
pub struct AccountClient {
    http: Client,
    passport: String,
    stats: String,
}
impl Default for AccountClient {
    fn default() -> Self {
        Self::new().expect("无法初始化账号服务")
    }
}
impl AccountClient {
    pub fn new() -> Result<Self> {
        Ok(Self {
            http: Client::builder()
                .timeout(Duration::from_secs(25))
                .redirect(reqwest::redirect::Policy::none())
                .user_agent("Mozilla/5.0 HoyoCenter/0.1")
                .build()?,
            passport: PASSPORT.into(),
            stats: STATS.into(),
        })
    }
    pub async fn create_qr(&self) -> Result<QrLogin> {
        let device = uuid::Uuid::new_v4().to_string();
        let r = self
            .http
            .post(format!(
                "{}/account/ma-cn-passport/web/createQRLogin",
                self.passport
            ))
            .header("x-rpc-app_id", APP_ID)
            .header("x-rpc-device_id", &device)
            .json(&json!({}))
            .send()
            .await
            .map_err(|_| anyhow::anyhow!("无法连接官方登录服务，请检查网络"))?;
        let v = payload(r).await?;
        let url = v["url"].as_str().context("官方未返回二维码")?.to_string();
        let parsed = reqwest::Url::parse(&url)?;
        if parsed.scheme() != "https" || parsed.host_str() != Some("user.mihoyo.com") {
            bail!("官方二维码地址无法识别")
        }
        Ok(QrLogin {
            url,
            ticket: v["ticket"].as_str().context("官方未返回扫码会话")?.into(),
            device,
        })
    }
    pub async fn poll_qr(&self, qr: &QrLogin) -> Result<QrState> {
        let r = self
            .http
            .post(format!(
                "{}/account/ma-cn-passport/web/queryQRLoginStatus",
                self.passport
            ))
            .header("x-rpc-app_id", APP_ID)
            .header("x-rpc-device_id", &qr.device)
            .json(&json!({"ticket":qr.ticket}))
            .send()
            .await
            .map_err(|_| anyhow::anyhow!("查询扫码状态失败，请检查网络"))?;
        let cookies = r
            .headers()
            .get_all(header::SET_COOKIE)
            .iter()
            .filter_map(|h| h.to_str().ok())
            .map(str::to_string)
            .collect::<Vec<_>>();
        let v: Value = r
            .json()
            .await
            .map_err(|_| anyhow::anyhow!("官方登录响应无法解析"))?;
        match v["retcode"].as_i64() {
            Some(-3501) => return Ok(QrState::Expired),
            Some(-3505) => return Ok(QrState::Cancelled),
            Some(0) => {}
            _ => bail!(
                "官方登录暂不可用（代码 {}），请刷新二维码或在米游社完成验证",
                v["retcode"]
            ),
        }
        match v["data"]["status"].as_str() {
            Some("Created") => Ok(QrState::Waiting),
            Some("Scanned") => Ok(QrState::Scanned),
            Some("Confirmed") => {
                if v["data"]["need_realperson"].as_bool() == Some(true)
                    || v["data"]["realname_info"]["required"].as_bool() == Some(true)
                {
                    bail!("请先在米游社完成官方身份验证，再重新扫码")
                }
                Ok(QrState::Confirmed(credential(
                    &cookies,
                    &v["data"]["user_info"],
                )?))
            }
            _ => bail!("官方返回未知扫码状态，请重新生成二维码"),
        }
    }
    pub async fn roles(&self, c: &Credential) -> Result<Vec<Role>> {
        let r = self
            .http
            .get(format!(
                "{}/binding/api/getUserGameRolesByCookieToken",
                self.passport
            ))
            .header(header::COOKIE, &c.cookie)
            .query(&[("game_biz", "nap_cn")])
            .send()
            .await
            .map_err(|_| anyhow::anyhow!("无法获取绝区零角色，请检查网络"))?;
        serde_json::from_value(payload(r).await?["list"].clone()).context("官方角色列表无法解析")
    }
    async fn stats(
        &self,
        c: &Credential,
        role: &Role,
        path: &str,
        extra: &[(&str, String)],
    ) -> Result<Value> {
        let mut q = vec![
            ("uid", role.game_uid.clone()),
            ("region", role.region.clone()),
        ];
        q.extend_from_slice(extra);
        let r = self
            .http
            .get(format!("{}{path}", self.stats))
            .header(header::COOKIE, &c.cookie)
            .header(
                header::REFERER,
                "https://act.mihoyo.com/zzz/event/gacha-record/index.html",
            )
            .query(&q)
            .send()
            .await
            .map_err(|_| anyhow::anyhow!("调频数据获取失败，请检查网络后重试"))?;
        payload(r).await
    }
    pub async fn sync(&self, c: &Credential, role: &Role) -> Result<Snapshot> {
        let mut next = self.fetch_snapshot(c, role).await?;
        if let Ok(old) = Snapshot::load(&c.aid, role) {
            next.merge_history(&old);
        }
        next.save(&c.aid)?;
        Ok(next)
    }
    async fn fetch_snapshot(&self, c: &Credential, role: &Role) -> Result<Snapshot> {
        let index = self.stats(c, role, "/api/zzz/index", &[]).await?;
        let mut pools = Vec::new();
        for stat in index["type_stats"].as_array().into_iter().flatten() {
            let Some(kind) = pool_type(&stat["gacha_type"]) else {
                continue;
            };
            let current = self
                .stats(
                    c,
                    role,
                    "/api/zzz/cur_pool_stat",
                    &[("gacha_type", kind.to_string())],
                )
                .await?;
            pools.extend(current["list"].as_array().into_iter().flatten().cloned());
            let versions = stat["has_data_vers"]
                .as_array()
                .into_iter()
                .flatten()
                .filter(|v| **v != index["cur_ver"])
                .filter_map(Value::as_str)
                .collect::<Vec<_>>();
            for chunk in versions.chunks(4) {
                let historic = self
                    .stats(
                        c,
                        role,
                        "/api/zzz/hist_pool_stat",
                        &[("gacha_type", kind.to_string()), ("vers", chunk.join(","))],
                    )
                    .await?;
                pools.extend(historic["list"].as_array().into_iter().flatten().cloned());
            }
        }
        Ok(Snapshot {
            version: 1,
            role: role.clone(),
            updated: chrono::Utc::now().timestamp(),
            index,
            pools,
        })
    }
}
async fn payload(r: Response) -> Result<Value> {
    payload_with_auth_error(r, "登录凭据已失效或缺少权限，请重新扫码登录").await
}
async fn payload_with_auth_error(r: Response, auth_error: &str) -> Result<Value> {
    if !r.status().is_success() {
        bail!("官方服务暂不可用（HTTP {}）", r.status().as_u16())
    }
    let v: Value = r
        .json()
        .await
        .map_err(|_| anyhow::anyhow!("官方响应无法解析"))?;
    match v["retcode"].as_i64() {
        Some(0) => Ok(v["data"].clone()),
        Some(code @ (-100 | -101 | -10001)) => bail!("{auth_error}（代码 {code}）"),
        Some(code) => bail!("官方接口暂不可用（代码 {code}），请稍后重试或在官方页面完成验证"),
        None => bail!("官方响应缺少状态码"),
    }
}
fn credential(headers: &[String], user: &Value) -> Result<Credential> {
    let allowed = [
        "account_id",
        "account_id_v2",
        "account_mid_v2",
        "cookie_token",
        "cookie_token_v2",
        "ltoken",
        "ltoken_v2",
        "ltuid",
        "ltuid_v2",
        "ltmid_v2",
    ];
    let mut pairs = BTreeMap::new();
    for h in headers {
        if let Some((k, v)) = h.split(';').next().and_then(|s| s.split_once('='))
            && allowed.contains(&k)
            && !v.is_empty()
        {
            pairs.insert(k, v);
        }
    }
    let aid = user["aid"]
        .as_str()
        .or_else(|| pairs.get("account_id_v2").copied())
        .or_else(|| pairs.get("account_id").copied())
        .context("登录确认未返回账号标识")?
        .to_string();
    if !pairs.contains_key("cookie_token_v2") && !pairs.contains_key("cookie_token") {
        bail!("已扫码，但官方未授予 Cookie Token；请重新扫码，不会将其标记为登录成功")
    }
    if !pairs.contains_key("account_id_v2") && !pairs.contains_key("account_id") {
        pairs.insert("account_id_v2", &aid);
    }
    let cookie = pairs
        .iter()
        .map(|(k, v)| format!("{k}={v}"))
        .collect::<Vec<_>>()
        .join("; ");
    Ok(Credential { aid, cookie })
}
pub fn pool_type(v: &Value) -> Option<u32> {
    v.as_u64().and_then(|n| u32::try_from(n).ok()).or_else(|| {
        v.as_str().and_then(|s| {
            Some(match s {
                "GACHA_TYPE_PERMANENT" => 1,
                "GACHA_TYPE_CHARACTER_UP" => 2,
                "GACHA_TYPE_WEAPON_UP" => 3,
                "GACHA_TYPE_BANGBOO" => 5,
                "GACHA_TYPE_CHARACTER_RETURN" => 102,
                "GACHA_TYPE_WEAPON_RETURN" => 103,
                _ => return s.parse().ok(),
            })
        })
    })
}
pub const POOLS: [(u32, &str); 6] = [
    (2, "独家频段"),
    (3, "音擎频段"),
    (102, "独家重映"),
    (103, "音擎回响"),
    (1, "常驻频段"),
    (5, "邦布频段"),
];
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Snapshot {
    pub version: u32,
    pub role: Role,
    pub updated: i64,
    pub index: Value,
    pub pools: Vec<Value>,
}
impl Snapshot {
    fn path(aid: &str, role: &Role) -> Result<std::path::PathBuf> {
        for s in [aid, &role.game_uid, &role.region] {
            if s.is_empty() || !s.bytes().all(|c| c.is_ascii_alphanumeric() || c == b'_') {
                bail!("账号或角色标识无效")
            }
        }
        Ok(crate::launch::state_dir()
            .join("accounts")
            .join(aid)
            .join("zzz")
            .join(format!("{}-{}.json", role.region, role.game_uid)))
    }
    pub fn load(aid: &str, role: &Role) -> Result<Self> {
        let s: Self = serde_json::from_slice(&std::fs::read(Self::path(aid, role)?)?)?;
        if s.role.game_uid != role.game_uid || s.role.region != role.region {
            bail!("本地调频数据角色不匹配")
        }
        Ok(s)
    }
    fn save(&self, aid: &str) -> Result<()> {
        let path = Self::path(aid, &self.role)?;
        std::fs::create_dir_all(path.parent().unwrap())?;
        crate::filesystem::atomic_json(&path, &serde_json::to_value(self)?)
    }
    fn merge_history(&mut self, old: &Self) {
        if self.role.game_uid != old.role.game_uid || self.role.region != old.role.region {
            return;
        }
        let key = |p: &Value| {
            format!(
                "{}|{}|{}|{}",
                p["gacha_type"], p["version"], p["start_ts"], p["end_ts"]
            )
        };
        let mut merged: BTreeMap<String, Value> = BTreeMap::new();
        for p in old.pools.iter().chain(self.pools.iter()) {
            let k = key(p);
            let mut p = p.clone();
            if let Some(previous) = merged.get(&k) {
                merge_records(&mut p, previous);
            }
            merged.insert(k, p);
        }
        self.pools = merged.into_values().collect();
    }
}
fn merge_records(new: &mut Value, old: &Value) {
    let key = |r: &Value| {
        serde_json::to_string(&[
            &r["item_id"],
            &r["record_time"],
            &r["sort"],
            &r["count"],
            &r["is_up"],
            &r["up_tag"],
        ])
        .unwrap()
    };
    let mut counts = BTreeMap::<String, usize>::new();
    let mut records = old["cur_records"].as_array().cloned().unwrap_or_default();
    for r in &records {
        *counts.entry(key(r)).or_default() += 1;
    }
    for r in new["cur_records"].as_array().into_iter().flatten() {
        let n = counts.entry(key(r)).or_default();
        if *n > 0 {
            *n -= 1;
        } else {
            records.push(r.clone());
        }
    }
    new["cur_records"] = Value::Array(records);
}
#[cfg(test)]
mod tests {
    use super::*;
    #[tokio::test]
    async fn qr_cookies_roles_and_statistics_share_only_the_authorized_session() {
        use std::{
            io::{Read, Write},
            net::TcpListener,
        };
        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let base = format!("http://{}", listener.local_addr().unwrap());
        let server = std::thread::spawn(move || {
            let cases = [
                (
                    "POST /account/ma-cn-passport/web/createQRLogin",
                    json!({"url":"https://user.mihoyo.com/login-platform/mobile.html?tk=test#/login/qr","ticket":"test"}),
                ),
                (
                    "POST /account/ma-cn-passport/web/queryQRLoginStatus",
                    json!({"status":"Confirmed","user_info":{"aid":"123"}}),
                ),
                (
                    "GET /binding/api/getUserGameRolesByCookieToken?game_biz=nap_cn",
                    json!({"list":[{"game_uid":"100","region":"prod_gf_cn","nickname":"测试"}]}),
                ),
                (
                    "GET /api/zzz/index?uid=100&region=prod_gf_cn",
                    json!({"cur_ver":"2.0","total_gacha_count":"90","type_stats":[{"gacha_type":"GACHA_TYPE_CHARACTER_UP","has_data_vers":["2.0","1.0"],"total_count":90,"s_count":2}]}),
                ),
                (
                    "GET /api/zzz/cur_pool_stat?uid=100&region=prod_gf_cn&gacha_type=2",
                    json!({"list":[{"gacha_type":2,"version":"2.0","cur_records":[{"item_id":123,"record_time":1000,"count":50}]}]}),
                ),
                (
                    "GET /api/zzz/hist_pool_stat?uid=100&region=prod_gf_cn&gacha_type=2&vers=1.0",
                    json!({"list":[{"gacha_type":2,"version":"1.0","cur_records":[{"item_id":456,"record_time":500,"count":30}]}]}),
                ),
                ("GET /api/zzz/index?uid=100&region=prod_gf_cn", Value::Null),
            ];
            for (i, (expected, data)) in cases.into_iter().enumerate() {
                let (mut stream, _) = listener.accept().unwrap();
                stream
                    .set_read_timeout(Some(Duration::from_secs(3)))
                    .unwrap();
                let mut bytes = Vec::new();
                let mut buf = [0u8; 4096];
                loop {
                    let n = stream.read(&mut buf).unwrap();
                    if n == 0 {
                        break;
                    }
                    bytes.extend_from_slice(&buf[..n]);
                    if let Some(end) = bytes.windows(4).position(|w| w == b"\r\n\r\n") {
                        let head = String::from_utf8_lossy(&bytes[..end]);
                        let len = head
                            .lines()
                            .find_map(|s| {
                                s.to_lowercase()
                                    .strip_prefix("content-length:")
                                    .and_then(|n| n.trim().parse::<usize>().ok())
                            })
                            .unwrap_or(0);
                        if bytes.len() >= end + 4 + len {
                            break;
                        }
                    }
                }
                let request = String::from_utf8(bytes).unwrap();
                assert!(request.starts_with(expected), "unexpected request {i}");
                if i < 2 {
                    assert!(!request.to_lowercase().contains("cookie:"));
                    assert!(request.contains("x-rpc-device_id:"));
                } else {
                    assert!(request.contains("cookie_token_v2=test-secret"));
                }
                let body = if i == 6 {
                    json!({"retcode":-100,"message":"do-not-display-test-secret","data":null})
                } else {
                    json!({"retcode":0,"data":data})
                }
                .to_string();
                let cookies = if i == 1 {
                    "Set-Cookie: cookie_token_v2=test-secret; Secure; HttpOnly\r\nSet-Cookie: account_id_v2=123; Secure\r\n"
                } else {
                    ""
                };
                write!(stream,"HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n{}\r\n{}",body.len(),cookies,body).unwrap();
            }
        });
        let mut client = AccountClient::new().unwrap();
        client.passport = base.clone();
        client.stats = base;
        let qr = client.create_qr().await.unwrap();
        let QrState::Confirmed(c) = client.poll_qr(&qr).await.unwrap() else {
            panic!("not confirmed")
        };
        let role = client.roles(&c).await.unwrap().remove(0);
        let snapshot = client.fetch_snapshot(&c, &role).await.unwrap();
        assert_eq!(snapshot.pools.len(), 2);
        assert_eq!(snapshot.role.game_uid, "100");
        let error = client
            .fetch_snapshot(&c, &role)
            .await
            .unwrap_err()
            .to_string();
        assert!(error.contains("重新扫码"));
        assert!(!error.contains("test-secret"));
        server.join().unwrap();
    }
    #[test]
    fn cookie_authorization_and_history_are_not_confused_with_login_confirmation() {
        let headers = vec![
            "cookie_token_v2=test-secret; HttpOnly; Secure".into(),
            "account_id_v2=123; Secure".into(),
            "tracking=never-keep; Secure".into(),
        ];
        let c = credential(&headers, &json!({"aid":"123"})).unwrap();
        assert!(c.cookie.contains("cookie_token_v2=test-secret"));
        assert!(!c.cookie.contains("tracking"));
        assert!(credential(&[], &json!({"aid":"123"})).is_err());
        let role = Role {
            game_uid: "100".into(),
            region: "prod_gf_cn".into(),
            nickname: "测试".into(),
            region_name: "国服".into(),
        };
        let mut old = Snapshot {
            version: 1,
            role: role.clone(),
            updated: 0,
            index: json!({}),
            pools: vec![
                json!({"gacha_type":2,"version":"1.0","start_ts":1,"end_ts":2,"cur_records":[{"item_id":1,"count":50}]}),
            ],
        };
        let mut new = old.clone();
        new.pools[0]["cur_records"][0]["item_id"] = json!(2);
        new.role.nickname = "新昵称".into();
        new.merge_history(&old);
        new.merge_history(&old);
        assert_eq!(new.pools.len(), 1);
        assert_eq!(new.pools[0]["cur_records"].as_array().unwrap().len(), 2);
        old.role.game_uid = "200".into();
        new.merge_history(&old);
        assert_eq!(new.pools.len(), 1);
        assert_eq!(pool_type(&json!("GACHA_TYPE_CHARACTER_RETURN")), Some(102));
    }
}
