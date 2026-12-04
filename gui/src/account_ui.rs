mod gacha_ui;
use super::*;
use hoyo_center_core::account::{
    self, AccountClient, Credential, QrLogin, QrState, Role, Snapshot,
};
use serde_json::Value;
use std::{
    sync::mpsc,
    time::{Duration, Instant},
};

enum Reply {
    Qr(Result<QrLogin, String>),
    Poll(Result<QrState, String>),
    Roles(Result<Vec<Role>, String>),
    Sync(Result<Snapshot, String>),
}
#[derive(Default)]
pub struct AccountUi {
    pub show: bool,
    gacha: gacha_ui::GachaUi,
    initialized: bool,
    keyring_busy: bool,
    credential: Option<Credential>,
    qr: Option<Arc<QrLogin>>,
    modules: Option<Arc<qrcode::QrCode>>,
    inbox: Option<mpsc::Receiver<Reply>>,
    next_poll: Option<Instant>,
    roles: Vec<Role>,
    selected: usize,
    role_menu: bool,
    snapshot: Option<Snapshot>,
    pool: u32,
    message: String,
}
impl AccountUi {
    fn request(&mut self, run: impl Future<Output = Reply> + Send + 'static) {
        let (tx, rx) = mpsc::channel();
        self.role_menu = false;
        self.inbox = Some(rx);
        SERVICES.get().unwrap().runtime.spawn(async move {
            let r = run.await;
            let _ = tx.send(r);
        });
    }
    fn roles(&mut self) {
        let Some(c) = self.credential.clone() else {
            return;
        };
        self.message = "正在读取绝区零角色…".into();
        self.request(async move {
            Reply::Roles(
                async { AccountClient::new()?.roles(&c).await }
                    .await
                    .map_err(|e: anyhow::Error| e.to_string()),
            )
        });
    }
    fn select_role(&mut self, index: usize) {
        self.selected = index;
        self.role_menu = false;
        self.snapshot = self.credential.as_ref().and_then(|c| {
            self.roles
                .get(index)
                .and_then(|r| Snapshot::load(&c.aid, r).ok())
        });
        self.pool = 2;
    }
}
impl Updater {
    pub fn account_poll(&mut self, cx: &mut Context<Self>) {
        self.gacha_poll(cx);
        if !self.account.initialized {
            self.account.initialized = true;
            self.account.keyring_busy = true;
            let read = cx.read_credentials(account::KEYRING);
            cx.spawn(async move |this, cx| {
                let result = read.await;
                let _ = this.update(cx, |this, cx| {
                    this.account.keyring_busy = false;
                    match result {
                        Ok(Some((_, bytes))) => match decode_credential(&bytes) {
                            Some(c) => {
                                this.account.credential = Some(c);
                                this.account.roles();
                            }
                            None => {
                                this.account.message =
                                    "密钥环中的登录凭据无法读取，请重新扫码".into()
                            }
                        },
                        Ok(None) => {}
                        Err(_) => {
                            this.account.message =
                                "系统密钥环不可用，请解锁密钥环后重试；凭据不会保存到文件".into()
                        }
                    }
                    cx.notify();
                });
            })
            .detach();
        }
        let reply = self
            .account
            .inbox
            .as_ref()
            .and_then(|rx| rx.try_recv().ok());
        if let Some(reply) = reply {
            self.account.inbox = None;
            match reply {
                Reply::Qr(Ok(qr)) => match qrcode::QrCode::new(qr.url.as_bytes()) {
                    Ok(code) => {
                        self.account.modules = Some(Arc::new(code));
                        self.account.qr = Some(Arc::new(qr));
                        self.account.next_poll = Some(Instant::now());
                        self.account.message = "请使用米游社 App 扫码，并在手机上确认登录".into();
                    }
                    Err(_) => self.account.message = "无法生成二维码，请重试".into(),
                },
                Reply::Poll(Ok(QrState::Waiting | QrState::Scanned)) => {
                    if matches!(reply, Reply::Poll(Ok(QrState::Scanned))) {
                        self.account.message = "已扫码，请在手机上确认登录".into();
                    }
                    self.account.next_poll = Some(Instant::now() + Duration::from_secs(2));
                }
                Reply::Poll(Ok(QrState::Confirmed(c))) => {
                    self.account.qr = None;
                    self.account.modules = None;
                    self.account.next_poll = None;
                    self.account.keyring_busy = true;
                    self.account.message = "已授权，正在保存到系统密钥环…".into();
                    let secret =
                        serde_json::to_vec(&serde_json::json!({"aid":c.aid,"cookie":c.cookie}))
                            .unwrap();
                    let write = cx.write_credentials(account::KEYRING, "mihoyo-cn", &secret);
                    cx.spawn(async move |this, cx| {
                        let result = write.await;
                        let _ = this.update(cx, |this, cx| {
                            this.account.keyring_busy = false;
                            if result.is_ok() {
                                this.account.roles.clear();
                                this.account.snapshot = None;
                                this.account.credential = Some(c);
                                this.account.roles();
                            } else {
                                this.account.message =
                                    "新登录凭据未能保存到系统密钥环；原登录状态未更改，请解锁后重试"
                                        .into();
                            }
                            cx.notify();
                        });
                    })
                    .detach();
                }
                Reply::Poll(Ok(QrState::Expired | QrState::Cancelled)) => {
                    self.account.qr = None;
                    self.account.modules = None;
                    self.account.next_poll = None;
                    self.account.message = "二维码已过期或登录已取消，请重新扫码".into();
                }
                Reply::Roles(Ok(roles)) => {
                    self.account.roles = roles;
                    self.account.select_role(0);
                    self.account.message = if self.account.roles.is_empty() {
                        "已登录，但账号未返回绝区零国服角色；扫码成功不代表调频授权可用"
                    } else {
                        "角色已获取，点击同步读取官方调频数据"
                    }
                    .into();
                }
                Reply::Sync(Ok(s)) => {
                    self.account.snapshot = Some(s);
                    self.account.message = "调频数据已同步并保存在本机".into();
                }
                Reply::Qr(Err(e))
                | Reply::Poll(Err(e))
                | Reply::Roles(Err(e))
                | Reply::Sync(Err(e)) => {
                    self.account.next_poll = None;
                    self.account.qr = None;
                    self.account.modules = None;
                    self.account.message = e;
                }
            }
            cx.notify();
        }
        if self.account.inbox.is_none()
            && self.account.next_poll.is_some_and(|t| Instant::now() >= t)
            && let Some(qr) = self.account.qr.clone()
        {
            self.account.next_poll = None;
            self.account.request(async move {
                Reply::Poll(
                    async { AccountClient::new()?.poll_qr(&qr).await }
                        .await
                        .map_err(|e: anyhow::Error| e.to_string()),
                )
            });
        }
    }
    pub fn account_open(&mut self, cx: &mut Context<Self>) {
        self.account.show = true;
        self.launch.playtime.show = false;
        cx.notify();
    }
    fn account_login(&mut self, cx: &mut Context<Self>) {
        self.account.inbox = None;
        self.account.qr = None;
        self.account.modules = None;
        self.account.next_poll = None;
        self.account.message = "正在向米游社请求二维码…".into();
        self.account.request(async {
            Reply::Qr(
                async { AccountClient::new()?.create_qr().await }
                    .await
                    .map_err(|e: anyhow::Error| e.to_string()),
            )
        });
        cx.notify();
    }
    fn account_logout(&mut self, cx: &mut Context<Self>) {
        self.account.keyring_busy = true;
        self.account.inbox = None;
        self.account.next_poll = None;
        self.account.qr = None;
        self.account.modules = None;
        let delete = cx.delete_credentials(account::KEYRING);
        cx.spawn(async move |this, cx| {
            let r = delete.await;
            let _ = this.update(cx, |this, cx| {
                this.account.keyring_busy = false;
                if r.is_ok() {
                    this.account.credential = None;
                    this.account.roles.clear();
                    this.account.snapshot = None;
                    this.account.message =
                        "已退出登录；本地调频历史保留，下次登录同一账号可查看".into();
                } else {
                    this.account.message = "系统密钥环删除失败，尚未退出；请解锁后重试".into();
                }
                cx.notify();
            });
        })
        .detach();
    }
    fn account_sync(&mut self, cx: &mut Context<Self>) {
        let (Some(c), Some(role)) = (
            self.account.credential.clone(),
            self.account.roles.get(self.account.selected).cloned(),
        ) else {
            return;
        };
        self.account.message = "正在同步官方卡池汇总与出 S 记录…".into();
        self.account.request(async move {
            Reply::Sync(
                async { AccountClient::new()?.sync(&c, &role).await }
                    .await
                    .map_err(|e: anyhow::Error| e.to_string()),
            )
        });
        cx.notify();
    }
    pub fn account_sidebar(&self, cx: &mut Context<Self>) -> gpui::Stateful<gpui::Div> {
        div()
            .id("mihoyo-account")
            .p_3()
            .rounded(px(20.))
            .bg(self.color(0x162234))
            .cursor_pointer()
            .child(div().text_sm().child(if self.account.credential.is_some() {
                "米哈游账号 · 已登录"
            } else {
                "登录米哈游账号"
            }))
            .on_click(cx.listener(|this, _, _, cx| this.account_open(cx)))
    }
    pub fn zzz_entry(&self, cx: &mut Context<Self>) -> gpui::Stateful<gpui::Div> {
        div()
            .id("zzz-stats-entry")
            .px_4()
            .py_2()
            .rounded(px(18.))
            .bg(self.color(0x22374a))
            .cursor_pointer()
            .text_sm()
            .child("调频统计")
            .on_click(cx.listener(|this, _, _, cx| this.account_open(cx)))
    }
    pub fn account_panel(&self, cx: &mut Context<Self>) -> gpui::Stateful<gpui::Div> {
        let busy =
            self.account.inbox.is_some() || self.account.keyring_busy || self.account.qr.is_some();
        let signed = self.account.credential.is_some();
        let mut panel = div()
            .id("account-content")
            .size_full()
            .overflow_y_scroll()
            .p_6()
            .flex()
            .flex_col()
            .gap_4()
            .child(
                div()
                    .flex()
                    .items_center()
                    .justify_between()
                    .child(div().text_xl().child("米哈游账号 · 抽卡查询"))
                    .child(
                        div()
                            .id("account-back")
                            .cursor_pointer()
                            .child("返回游戏详情")
                            .on_click(cx.listener(|this, _, _, cx| {
                                this.account.show = false;
                                cx.notify();
                            })),
                    ),
            )
            .child(
                div().text_sm().text_color(self.color(0x92a6bb)).child(
                    "统一米游社账号 · 仅支持国服 · 凭据只保存在系统密钥环，不读取浏览器 Cookie",
                ),
            )
            .child(
                div()
                    .flex()
                    .gap_3()
                    .child(
                        self.button(
                            "account-login",
                            if signed {
                                "重新扫码"
                            } else {
                                "扫码登录 / 刷新"
                            },
                            !self.account.keyring_busy && !self.account.gacha.active(),
                            0x79e2cf,
                        )
                        .when(
                            !self.account.keyring_busy && !self.account.gacha.active(),
                            |el| el.on_click(cx.listener(|this, _, _, cx| this.account_login(cx))),
                        ),
                    )
                    .when(signed, |el| {
                        el.child(
                            self.button(
                                "account-logout",
                                "退出登录",
                                !self.account.keyring_busy && !self.account.gacha.active(),
                                0xe8b695,
                            )
                            .when(
                                !self.account.keyring_busy && !self.account.gacha.active(),
                                |el| {
                                    el.on_click(
                                        cx.listener(|this, _, _, cx| this.account_logout(cx)),
                                    )
                                },
                            ),
                        )
                    }),
            )
            .when(!self.account.message.is_empty(), |el| {
                el.child(
                    div()
                        .text_sm()
                        .text_color(self.color(0x92a6bb))
                        .child(self.account.message.clone()),
                )
            });
        if let Some(code) = self.account.modules.clone() {
            panel = panel.child(
                div()
                    .flex()
                    .flex_col()
                    .items_center()
                    .gap_3()
                    .p_5()
                    .rounded(px(28.))
                    .bg(self.color(0x162234))
                    .child(qr_canvas(code))
                    .child(
                        div()
                            .text_sm()
                            .child("使用米游社 App 扫码 · 不在 Hoyo Center 输入密码"),
                    ),
            );
        }
        if signed {
            panel = panel.child(
                div()
                    .flex()
                    .flex_col()
                    .gap_3()
                    .child(div().text_sm().child(format!(
                        "账号 {}",
                        self.account.credential.as_ref().unwrap().aid
                    )))
                    .child(
                        div()
                            .flex()
                            .gap_3()
                            .items_center()
                            .child(
                                div()
                                    .id("zzz-role")
                                    .px_4()
                                    .py_3()
                                    .rounded(px(18.))
                                    .bg(self.color(0x22374a))
                                    .child(
                                        self.account
                                            .roles
                                            .get(self.account.selected)
                                            .map(|r| {
                                                format!(
                                                    "{} · {} · UID {} ▾",
                                                    r.nickname, r.region_name, r.game_uid
                                                )
                                            })
                                            .unwrap_or("暂无绝区零角色 ▾".into()),
                                    )
                                    .when(!busy, |el| {
                                        el.cursor_pointer().on_click(cx.listener(
                                            |this, _, _, cx| {
                                                this.account.role_menu = !this.account.role_menu;
                                                cx.notify();
                                            },
                                        ))
                                    }),
                            )
                            .child(
                                self.button(
                                    "zzz-sync",
                                    "同步调频",
                                    !busy && !self.account.roles.is_empty(),
                                    0x79e2cf,
                                )
                                .when(
                                    !busy && !self.account.roles.is_empty(),
                                    |el| {
                                        el.on_click(
                                            cx.listener(|this, _, _, cx| this.account_sync(cx)),
                                        )
                                    },
                                ),
                            )
                            .child(
                                self.button("zzz-refresh-roles", "刷新角色", !busy, 0xaabce7)
                                    .when(!busy, |el| {
                                        el.on_click(cx.listener(|this, _, _, cx| {
                                            this.account.roles();
                                            cx.notify();
                                        }))
                                    }),
                            ),
                    ),
            );
            if self.account.role_menu {
                panel = panel.child(
                    div()
                        .p_3()
                        .rounded(px(20.))
                        .bg(self.color(0x162234))
                        .flex()
                        .flex_col()
                        .gap_2()
                        .children(self.account.roles.iter().enumerate().map(|(i, r)| {
                            div()
                                .id(("zzz-role-choice", i))
                                .p_3()
                                .rounded(px(18.))
                                .cursor_pointer()
                                .child(format!(
                                    "{} · {} · UID {}",
                                    r.nickname, r.region_name, r.game_uid
                                ))
                                .on_click(cx.listener(move |this, _, _, cx| {
                                    this.account.select_role(i);
                                    cx.notify();
                                }))
                        })),
                );
            }
        }
        panel = panel.child(self.gacha_panel(cx));
        if let Some(s) = &self.account.snapshot {
            panel = panel
                .child(
                    div()
                        .text_sm()
                        .text_color(self.color(0x92a6bb))
                        .child(format!(
                            "本地快照 · UID {} · 最近同步 {}",
                            s.role.game_uid,
                            format_time(s.updated)
                        )),
                )
                .child(
                    div()
                        .flex()
                        .gap_4()
                        .child(metric("累计调频", &s.index["total_gacha_count"]))
                        .child(metric("S 级信号", &s.index["total_s_count"])),
                )
                .child(
                    div()
                        .flex()
                        .flex_wrap()
                        .gap_2()
                        .children(account::POOLS.iter().map(|&(kind, name)| {
                            div()
                                .id(("zzz-pool", kind as usize))
                                .px_4()
                                .py_2()
                                .rounded(px(18.))
                                .bg(self.color(if self.account.pool == kind {
                                    0x22374a
                                } else {
                                    0x162234
                                }))
                                .cursor_pointer()
                                .text_sm()
                                .child(name)
                                .on_click(cx.listener(move |this, _, _, cx| {
                                    this.account.pool = kind;
                                    cx.notify();
                                }))
                        })),
                );
            if let Some(stat) = s.index["type_stats"].as_array().and_then(|a| {
                a.iter()
                    .find(|x| account::pool_type(&x["gacha_type"]) == Some(self.account.pool))
            }) {
                panel = panel.child(
                    div()
                        .p_5()
                        .rounded(px(28.))
                        .bg(self.color(0x162234))
                        .flex()
                        .flex_wrap()
                        .gap_5()
                        .child(metric("调频次数", &stat["total_count"]))
                        .child(metric("S 级数量", &stat["s_count"]))
                        .child(metric("UP 数量", &stat["up_count"]))
                        .child(metric("平均 UP 抽数", &stat["avr_up_count"]))
                        .child(metric("距上次 S 后抽数", &stat["next_s_cur_times"])),
                );
            }
            panel=panel.child(div().text_sm().text_color(self.color(0x92a6bb)).child("以下为官方卡池汇总和出 S 记录，不是完整逐抽明细；缺失字段显示 —，不推算官方保底。数据可能延迟。"));
            let mut pools = s
                .pools
                .iter()
                .filter(|p| account::pool_type(&p["gacha_type"]) == Some(self.account.pool))
                .collect::<Vec<_>>();
            pools.sort_by_key(|p| {
                std::cmp::Reverse(
                    p["start_ts"]
                        .as_i64()
                        .or_else(|| p["start_ts"].as_str().and_then(|s| s.parse().ok()))
                        .unwrap_or(0),
                )
            });
            if pools.is_empty() {
                panel = panel.child(div().text_sm().child("暂无该频段的官方记录"));
            }
            for p in pools {
                let mut card = div()
                    .p_5()
                    .rounded(px(28.))
                    .bg(self.color(0x162234))
                    .flex()
                    .flex_col()
                    .gap_3()
                    .child(div().text_sm().child(format!(
                        "版本 {} · {}",
                        display(&p["version"]),
                        pool_state(&p["gacha_state"])
                    )))
                    .child(div().text_sm().child(format!(
                        "距上次 S 后 {} 抽",
                        display(&p["next_s_cur_times"])
                    )));
                for rec in p["cur_records"].as_array().into_iter().flatten() {
                    if display(&rec["item_id"]) == "0" {
                        continue;
                    }
                    let item = p["cur_item_list"].as_array().and_then(|items| {
                        items.iter().find(|item| item["item_id"] == rec["item_id"])
                    });
                    let name = rec["name"]
                        .as_str()
                        .or_else(|| item.and_then(|i| i["name"].as_str()))
                        .map(str::to_string)
                        .unwrap_or_else(|| format!("信号 #{}", display(&rec["item_id"])));
                    let stamp = rec["record_time"]
                        .as_i64()
                        .or_else(|| rec["record_time"].as_str().and_then(|s| s.parse().ok()));
                    card = card.child(div().flex().justify_between().text_sm().child(name).child(
                        format!(
                            "{} 抽 · {}",
                            display(&rec["count"]),
                            stamp.map(format_time).unwrap_or("时间未知".into())
                        ),
                    ));
                }
                panel = panel.child(card);
            }
        }
        panel
    }
}
fn display(v: &Value) -> String {
    match v {
        Value::String(s) => s.clone(),
        Value::Number(n) => n.to_string(),
        _ => "—".into(),
    }
}
fn pool_state(v: &Value) -> &'static str {
    match v.as_str() {
        Some("GACHA_STATE_IN_PROGRESS") => "进行中",
        Some("GACHA_STATE_ENDED") => "已结束",
        Some("GACHA_STATE_NOT_START") => "未开始",
        _ => match v.as_u64() {
            Some(1) => "进行中",
            Some(2) => "已结束",
            Some(3) => "未开始",
            _ => "官方记录",
        },
    }
}
fn metric(label: &str, v: &Value) -> gpui::Div {
    div()
        .flex()
        .flex_col()
        .gap_2()
        .child(div().text_sm().child(label.to_string()))
        .child(div().text_xl().child(display(v)))
}
fn decode_credential(bytes: &[u8]) -> Option<Credential> {
    let v: Value = serde_json::from_slice(bytes).ok()?;
    Some(Credential {
        aid: v["aid"].as_str()?.into(),
        cookie: v["cookie"].as_str()?.into(),
    })
}
fn format_time(stamp: i64) -> String {
    chrono::DateTime::from_timestamp(stamp, 0)
        .map(|t| {
            t.with_timezone(&chrono::Local)
                .format("%Y-%m-%d %H:%M")
                .to_string()
        })
        .unwrap_or("时间未知".into())
}
fn qr_canvas(code: Arc<qrcode::QrCode>) -> impl IntoElement {
    gpui::canvas(
        |_, _, _| (),
        move |bounds, _, window, _| {
            window.paint_quad(gpui::fill(bounds, rgb(0xffffff)));
            let width = code.width();
            let cell = (f32::from(bounds.size.width) / (width + 8) as f32).floor();
            let offset = ((f32::from(bounds.size.width) - cell * (width + 8) as f32) / 2.).floor();
            for y in 0..width {
                for x in 0..width {
                    if code[(x, y)] == qrcode::Color::Dark {
                        window.paint_quad(gpui::fill(
                            gpui::Bounds {
                                origin: gpui::point(
                                    bounds.left() + px(offset + (x + 4) as f32 * cell),
                                    bounds.top() + px(offset + (y + 4) as f32 * cell),
                                ),
                                size: gpui::size(px(cell), px(cell)),
                            },
                            rgb(0x000000),
                        ));
                    }
                }
            }
        },
    )
    .size(px(264.))
}
