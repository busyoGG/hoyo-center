//! Explicit opt-in CN App SToken QR authorization. Tokens never enter diagnostics.
#[cfg(test)]
#[path = "gacha_tests.rs"]
mod tests;
use super::{APP_ID, AccountClient, payload};
use anyhow::{Context, Result, bail};
use md5::{Digest, Md5};
use reqwest::header;
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};

pub const KEYRING: &str = "https://hoyo-center.local/accounts/gacha-cn";

const BINDING: &str = "https://api-takumi.miyoushe.com";
// Public client protocol constants; not user credentials. See docs/gacha-auth.md.
const APP_VERSION: &str = "2.119.2";
const APP_SALT: &str = "24cf11fb14a84f0683e7cadf7c788ba2";

// Serializable only for the caller's system keyring; deliberately no Debug.
#[derive(Clone, Serialize, Deserialize)]
pub struct Session {
    pub aid: String,
    pub mid: String,
    token: String,
    device: String,
}
pub struct Qr {
    pub url: String,
    ticket: String,
    device: String,
}
pub enum State {
    Waiting,
    Scanned,
    Confirmed(Session),
    Expired,
}
#[derive(Clone, Debug, Deserialize)]
pub struct Role {
    pub game_biz: String,
    pub game_uid: String,
    pub region: String,
    #[serde(default)]
    pub nickname: String,
    #[serde(default)]
    pub region_name: String,
}
impl Role {
    pub fn game_name(&self) -> &'static str {
        match self.game_biz.as_str() {
            "hk4e_cn" => "原神",
            "hkrpg_cn" => "崩坏：星穹铁道",
            _ => "未支持",
        }
    }
    fn endpoint(&self) -> Result<(&'static str, u32)> {
        match self.game_biz.as_str() {
            "hk4e_cn" => Ok((
                "https://public-operation-hk4e.mihoyo.com/gacha_info/api/getGachaLog",
                301,
            )),
            "hkrpg_cn" => Ok((
                "https://public-operation-hkrpg.mihoyo.com/common/gacha_record/api/getGachaLog",
                11,
            )),
            _ => bail!("本次仅验证原神与星铁国服角色"),
        }
    }
}
pub struct Access {
    pub count: usize,
}
#[derive(Clone)]
pub struct Client {
    api: AccountClient,

    binding: String,
}
impl Client {
    pub fn new() -> Result<Self> {
        Ok(Self {
            api: AccountClient::new()?,

            binding: BINDING.into(),
        })
    }
    fn passport_request(&self, path: &str, device: &str) -> reqwest::RequestBuilder {
        self.api
            .http
            .post(format!(
                "{}/account/ma-cn-passport/app/{path}",
                self.api.passport
            ))
            .header("x-rpc-app_id", APP_ID)
            .header("x-rpc-device_id", device)
            .header("x-rpc-device_name", "Hoyo Center")
            .header("x-rpc-device_model", "Linux PC")
    }
    pub async fn create(&self) -> Result<Qr> {
        let device = uuid::Uuid::new_v4().to_string();
        let r = self
            .passport_request("createQRLogin", &device)
            .json(&json!({}))
            .send()
            .await
            .map_err(|_| anyhow::anyhow!("无法连接官方扫码服务"))?;
        let v = payload(r).await?;
        let url = v["url"].as_str().context("官方未返回扫码地址")?.to_string();
        let u = reqwest::Url::parse(&url).map_err(|_| anyhow::anyhow!("官方扫码地址无法解析"))?;
        if u.scheme() != "https"
            || u.host_str() != Some("user.mihoyo.com")
            || u.path() != "/login-platform/mobile.html"
            || !u.query_pairs().any(|(k, v)| k == "token_types" && v == "1")
        {
            bail!("官方未返回 SToken 授权二维码，未开始扫码")
        }
        let ticket = v["ticket"]
            .as_str()
            .filter(|s| !s.is_empty())
            .context("二维码缺少会话标识")?
            .into();
        Ok(Qr {
            url,
            ticket,
            device,
        })
    }
    pub async fn poll(&self, qr: &Qr) -> Result<State> {
        let r = self
            .passport_request("queryQRLoginStatus", &qr.device)
            .json(&json!({"ticket":qr.ticket}))
            .send()
            .await
            .map_err(|_| anyhow::anyhow!("无法查询扫码状态，请重试"))?;
        let v: Value = r
            .json()
            .await
            .map_err(|_| anyhow::anyhow!("官方扫码响应无法解析"))?;
        match v["retcode"].as_i64() {
            Some(-3501) => return Ok(State::Expired),
            Some(-3505) => bail!("已在手机取消授权，未保存新凭据"),
            Some(0) => {}
            _ => bail!("官方扫码返回代码 {}，未取得授权，请重试", v["retcode"]),
        }
        match v["data"]["status"].as_str() {
            Some("Created") => Ok(State::Waiting),
            Some("Scanned") => Ok(State::Scanned),
            Some("Confirmed") => Ok(State::Confirmed(session(&v["data"], &qr.device)?)),
            _ => bail!("未知扫码状态，请重新生成二维码"),
        }
    }
    fn authorized(
        &self,
        method: reqwest::Method,
        url: &str,
        s: &Session,
    ) -> reqwest::RequestBuilder {
        // Match the CN App DS1/client_type=2 profile used by Starward's role API.
        let t = chrono::Utc::now().timestamp();
        let r = uuid::Uuid::new_v4().simple().to_string()[..6].to_string();
        let hash = hex::encode(Md5::digest(format!("salt={APP_SALT}&t={t}&r={r}")));
        self.api
            .http
            .request(method, url)
            .header(
                header::COOKIE,
                format!("stuid={}; stoken={}; mid={}", s.aid, s.token, s.mid),
            )
            .header("DS", format!("{t},{r},{hash}"))
            .header("x-rpc-client_type", "2")
            .header("x-rpc-app_version", APP_VERSION)
            .header("x-rpc-device_id", &s.device)
            .header("x-rpc-app_id", APP_ID)
            .header(header::REFERER, "https://app.mihoyo.com")
            .header(header::USER_AGENT,format!("Mozilla/5.0 (Linux; Android 17) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Mobile Safari/537.36 miHoYoBBS/{APP_VERSION}"))
    }
    pub async fn roles(&self, s: &Session) -> Result<Vec<Role>> {
        let r = self
            .authorized(
                reqwest::Method::GET,
                &format!("{}/binding/api/getUserGameRolesByStoken", self.binding),
                s,
            )
            .send()
            .await
            .map_err(|_| anyhow::anyhow!("无法获取授权账号的角色"))?;
        let roles: Vec<Role> = serde_json::from_value(payload(r).await?["list"].clone())
            .map_err(|_| anyhow::anyhow!("官方角色列表无法解析"))?;
        Ok(roles
            .into_iter()
            .filter(|r| matches!(r.game_biz.as_str(), "hk4e_cn" | "hkrpg_cn"))
            .collect())
    }
    async fn authkey(&self, s: &Session, role: &Role) -> Result<String> {
        role.endpoint()?;
        let uid = role
            .game_uid
            .parse::<u64>()
            .map_err(|_| anyhow::anyhow!("角色 UID 无效"))?;
        let r=self.authorized(reqwest::Method::POST,&format!("{}/binding/api/genAuthKey",self.binding),s).json(&json!({"auth_appid":"webview_gacha","game_biz":role.game_biz,"game_uid":uid,"region":role.region})).send().await.map_err(|_|anyhow::anyhow!("无法申请抽卡记录访问密钥"))?;
        let data = payload(r).await?;
        if data["authkey_ver"].as_u64() != Some(1) || data["sign_type"].as_u64() != Some(2) {
            bail!("官方返回未知访问密钥格式")
        }
        let raw = data["authkey"]
            .as_str()
            .filter(|s| !s.is_empty())
            .context("官方未返回抽卡记录访问密钥")?;
        // Some responses percent-encode authkey already; decode once before query serialization.
        Ok(percent_encoding::percent_decode_str(raw)
            .decode_utf8()
            .map_err(|_| anyhow::anyhow!("官方访问密钥编码无法识别"))?
            .into_owned())
    }
    pub async fn verify_access(&self, s: &Session, role: &Role) -> Result<Access> {
        let (url, kind) = role.endpoint()?;
        self.verify_at(s, role, url, kind).await
    }
    async fn verify_at(&self, s: &Session, role: &Role, url: &str, kind: u32) -> Result<Access> {
        let key = self.authkey(s, role).await?;
        self.read_page(url, role, &key, kind).await
    }
    async fn read_page(&self, url: &str, role: &Role, key: &str, kind: u32) -> Result<Access> {
        let r = self
            .api
            .http
            .get(url)
            .query(&[
                ("authkey", key),
                ("authkey_ver", "1"),
                ("sign_type", "2"),
                ("auth_appid", "webview_gacha"),
                ("region", &role.region),
                ("lang", "zh-cn"),
                ("game_biz", &role.game_biz),
                ("gacha_type", &kind.to_string()),
                ("size", "20"),
                ("page", "1"),
                ("end_id", "0"),
            ])
            .send()
            .await
            .map_err(|_| anyhow::anyhow!("密钥已申请，但逐抽接口连接失败，请重试"))?;
        let auth_error = if role.game_biz == "hkrpg_cn" {
            "星铁跃迁接口拒绝了扫码申请的密钥；当前免启动读取尚未打通，可使用游戏内跃迁记录链接的工具读取，无需再次授权账号"
        } else {
            "密钥已申请，但逐抽接口拒绝该密钥；尚未验证此游戏的逐抽访问，这不代表账号登录失效"
        };
        let data = super::payload_with_auth_error(r, auth_error).await?;
        let records = data["list"]
            .as_array()
            .context("密钥已申请，但未返回可识别的逐抽记录")?;
        for rec in records {
            if rec["uid"].as_str() != Some(role.game_uid.as_str()) {
                bail!("逐抽接口返回的 UID 与所选角色不一致")
            }
        }
        Ok(Access {
            count: records.len(),
        })
    }
}

fn session(data: &Value, device: &str) -> Result<Session> {
    if data["need_realperson"].as_bool() == Some(true)
        || data["realname_info"]["required"].as_bool() == Some(true)
    {
        bail!("请先在官方客户端完成身份验证，再重新授权")
    }
    let token = data["tokens"]
        .as_array()
        .and_then(|tokens| tokens.iter().find(|t| t["token_type"].as_u64() == Some(1)))
        .or_else(|| (data["token"]["token_type"].as_u64() == Some(1)).then_some(&data["token"]))
        .context("扫码已确认，但官方未返回 SToken；未保存凭据")?;
    Ok(Session {
        aid: data["user_info"]["aid"]
            .as_str()
            .filter(|s| !s.is_empty())
            .context("扫码已确认，但账号标识缺失，未保存凭据")?
            .into(),
        mid: data["user_info"]["mid"]
            .as_str()
            .filter(|s| !s.is_empty())
            .context("扫码已确认，但账号 mid 缺失，未保存凭据")?
            .into(),
        token: token["token"]
            .as_str()
            .filter(|s| !s.is_empty())
            .context("官方 SToken 为空，未保存凭据")?
            .into(),
        device: device.into(),
    })
}
