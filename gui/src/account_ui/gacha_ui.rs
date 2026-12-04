use super::*;
use hoyo_center_core::account::gacha::{self, Client, Qr, Session, State};

enum Reply {
    Qr(Result<Qr, String>),
    Poll(Result<State, String>),
    Roles(Result<Vec<gacha::Role>, String>),
    Access(Result<gacha::Access, String>),
}
#[derive(Default)]
pub(super) struct GachaUi {
    initialized: bool,
    session: Option<Session>,
    qr: Option<Arc<Qr>>,
    modules: Option<Arc<qrcode::QrCode>>,
    next_poll: Option<Instant>,
    inbox: Option<mpsc::Receiver<Reply>>,
    keyring_busy: bool,
    consent: bool,
    roles: Vec<gacha::Role>,
    selected: usize,
    menu: bool,
    message: String,
}
impl GachaUi {
    pub(super) fn active(&self) -> bool {
        self.inbox.is_some() || self.keyring_busy || self.qr.is_some()
    }
    fn request(&mut self, run: impl Future<Output = Reply> + Send + 'static) {
        let (tx, rx) = mpsc::channel();
        self.inbox = Some(rx);
        self.menu = false;
        SERVICES.get().unwrap().runtime.spawn(async move {
            let _ = tx.send(run.await);
        });
    }
    fn roles(&mut self) {
        let Some(s) = self.session.clone() else {
            return;
        };
        self.message = "正在获取已授权的原神／星铁国服角色…".into();
        self.request(async move {
            Reply::Roles(
                async { Client::new()?.roles(&s).await }
                    .await
                    .map_err(|e: anyhow::Error| e.to_string()),
            )
        });
    }
}
impl Updater {
    pub(super) fn gacha_poll(&mut self, cx: &mut Context<Self>) {
        if !self.account.gacha.initialized && self.account.show && !self.account.keyring_busy {
            self.account.gacha.initialized = true;
            self.account.gacha.keyring_busy = true;
            let read = cx.read_credentials(gacha::KEYRING);
            cx.spawn(async move |this, cx| {
                let r = read.await;
                let _ = this.update(cx, |this, cx| {
                    let ui = &mut this.account.gacha;
                    ui.keyring_busy = false;
                    match r {
                        Ok(Some((_, bytes))) => match serde_json::from_slice::<Session>(&bytes) {
                            Ok(s) => {
                                ui.session = Some(s);
                                ui.message =
                                    "逐抽授权已从系统密钥环恢复，刷新角色后可验证访问".into();
                            }
                            Err(_) => ui.message = "逐抽授权无法读取，请撤销后重新扫码".into(),
                        },
                        Ok(None) => {}
                        Err(_) => ui.message = "系统密钥环不可用，逐抽授权不会保存到文件".into(),
                    }
                    cx.notify();
                });
            })
            .detach();
        }
        let reply = self
            .account
            .gacha
            .inbox
            .as_ref()
            .and_then(|rx| rx.try_recv().ok());
        if let Some(reply) = reply {
            let ui = &mut self.account.gacha;
            ui.inbox = None;
            match reply {
                Reply::Qr(Ok(qr)) => match qrcode::QrCode::new(qr.url.as_bytes()) {
                    Ok(code) => {
                        ui.modules = Some(Arc::new(code));
                        ui.qr = Some(Arc::new(qr));
                        ui.next_poll = Some(Instant::now());
                        ui.message = "使用米游社 App 扫码并确认账号授权；不会启动本机游戏。".into();
                    }
                    Err(_) => ui.message = "二维码生成失败，请重试".into(),
                },
                Reply::Poll(Ok(State::Waiting | State::Scanned)) => {
                    if matches!(reply, Reply::Poll(Ok(State::Scanned))) {
                        ui.message =
                            "已扫码，请核对手机上的授权提示并确认；确认后将获取 SToken".into();
                    }
                    ui.next_poll = Some(Instant::now() + Duration::from_secs(2));
                }
                Reply::Poll(Ok(State::Confirmed(s))) => {
                    ui.qr = None;
                    ui.modules = None;
                    ui.next_poll = None;
                    ui.consent = false;
                    if self
                        .account
                        .credential
                        .as_ref()
                        .is_some_and(|c| c.aid != s.aid)
                    {
                        ui.message =
                            "扫码账号与当前米哈游账号不一致，未保存逐抽授权；请使用同一账号扫码"
                                .into();
                    } else {
                        ui.keyring_busy = true;
                        ui.message = "已取得 SToken，正在写入系统密钥环…".into();
                        let bytes = serde_json::to_vec(&s).unwrap();
                        let write = cx.write_credentials(gacha::KEYRING, "mihoyo-cn", &bytes);
                        cx.spawn(async move |this, cx| {
                            let r = write.await;
                            let _ = this.update(cx, |this, cx| {
                                let ui = &mut this.account.gacha;
                                ui.keyring_busy = false;
                                if r.is_ok() {
                                    ui.session = Some(s);
                                    ui.roles.clear();
                                    ui.selected = 0;
                                    ui.roles();
                                } else {
                                    ui.message =
                                        "逐抽授权保存失败，未更改原授权；请解锁密钥环后重试".into();
                                }
                                cx.notify();
                            });
                        })
                        .detach();
                    }
                }
                Reply::Poll(Ok(State::Expired)) => {
                    ui.qr = None;
                    ui.modules = None;
                    ui.next_poll = None;
                    ui.message = "逐抽授权二维码已过期，请重新生成".into();
                }
                Reply::Roles(Ok(roles)) => {
                    ui.roles = roles;
                    ui.selected = 0;
                    ui.message = if ui.roles.is_empty() {
                        "授权成功，但未获取到原神／星铁国服角色"
                    } else {
                        "角色已获取，请选角色并点击「验证逐抽访问」；尚未验证抽卡接口权限"
                    }
                    .into();
                }
                Reply::Access(Ok(access)) => {
                    ui.message = format!(
                        "逐抽访问验证成功：已申请 authkey，并读取限定角色池首页（{} 条）。密钥不落盘；这不是全量同步，也不代表历史完整。",
                        access.count
                    );
                }
                Reply::Qr(Err(e))
                | Reply::Poll(Err(e))
                | Reply::Roles(Err(e))
                | Reply::Access(Err(e)) => {
                    ui.next_poll = None;
                    ui.qr = None;
                    ui.modules = None;
                    ui.message = e;
                }
            }
            cx.notify();
        }
        let ui = &mut self.account.gacha;
        if ui.inbox.is_none()
            && ui.next_poll.is_some_and(|t| Instant::now() >= t)
            && let Some(qr) = ui.qr.clone()
        {
            ui.next_poll = None;
            ui.request(async move {
                Reply::Poll(
                    async { Client::new()?.poll(&qr).await }
                        .await
                        .map_err(|e: anyhow::Error| e.to_string()),
                )
            });
        }
    }
    fn gacha_create(&mut self, cx: &mut Context<Self>) {
        let ui = &mut self.account.gacha;
        ui.inbox = None;
        ui.qr = None;
        ui.modules = None;
        ui.next_poll = None;
        ui.message = "正在请求米游社 App 授权二维码…".into();
        ui.request(async {
            Reply::Qr(
                async { Client::new()?.create().await }
                    .await
                    .map_err(|e: anyhow::Error| e.to_string()),
            )
        });
        cx.notify();
    }
    fn gacha_revoke(&mut self, cx: &mut Context<Self>) {
        let ui = &mut self.account.gacha;
        ui.inbox = None;
        ui.qr = None;
        ui.modules = None;
        ui.next_poll = None;
        ui.keyring_busy = true;
        let task = cx.delete_credentials(gacha::KEYRING);
        cx.spawn(async move |this,cx| {
            let r=task.await;
            let _=this.update(cx,|this,cx|{let ui=&mut this.account.gacha;ui.keyring_busy=false;
                if r.is_ok(){ui.session=None;ui.roles.clear();ui.consent=false;ui.message="已删除本机逐抽凭据；这不是服务端令牌吊销，如需撤销所有设备，请在官方账号安全中心操作".into();}
                else {ui.message="逐抽凭据删除失败，原授权仍保留，请解锁密钥环后重试".into();}cx.notify();
            });
        }).detach();
    }
    fn gacha_verify(&mut self, cx: &mut Context<Self>) {
        let ui = &mut self.account.gacha;
        let (Some(s), Some(role)) = (ui.session.clone(), ui.roles.get(ui.selected).cloned()) else {
            return;
        };
        ui.message = "正在申请 authkey 并读取限定角色池首页…".into();
        ui.request(async move {
            Reply::Access(
                async { Client::new()?.verify_access(&s, &role).await }
                    .await
                    .map_err(|e: anyhow::Error| e.to_string()),
            )
        });
        cx.notify();
    }
    pub(super) fn gacha_panel(&self, cx: &mut Context<Self>) -> gpui::Div {
        let ui = &self.account.gacha;
        let blocked =
            self.account.keyring_busy || self.account.inbox.is_some() || self.account.qr.is_some();
        let busy = ui.active() || blocked;
        let mut panel=div().p_5().rounded(px(28.)).bg(self.color(0x162234)).flex().flex_col().gap_3()
            .child(div().text_lg().child("原神／星铁 · 逐抽授权验证"))
            .child(div().text_sm().text_color(self.color(0x92a6bb)).child("实验入口，仅验证国服免启动游戏读取逐抽记录；不会启动游戏，不会替换绝区零统计登录。"))
            .child(div().text_sm().text_color(self.color(0x92a6bb)).child("需要额外的米游社 App 账号授权。SToken 并非抽卡专用只读凭据；只保存在系统密钥环，不通过游戏登录获取 Game Token。"));
        if let Some(s) = &ui.session {
            panel = panel.child(div().text_sm().child(format!(
                    "逐抽授权账号 {}{}",
                    s.aid,
                    if self
                        .account
                        .credential
                        .as_ref()
                        .is_some_and(|c| c.aid != s.aid)
                    {
                        " · 与统计登录不同，请清除后使用同一账号"
                    } else {
                        ""
                    }
                )));
        }
        let usable = ui.session.as_ref().is_some_and(|s| {
            self.account
                .credential
                .as_ref()
                .is_none_or(|c| c.aid == s.aid)
        });
        panel = panel.child(
            div()
                .flex()
                .flex_wrap()
                .gap_3()
                .child(
                    self.button("gacha-consent", "授权逐抽记录…", !busy, 0x79e2cf)
                        .when(!busy, |el| {
                            el.on_click(cx.listener(|this, _, _, cx| {
                                this.account.gacha.consent = true;
                                cx.notify();
                            }))
                        }),
                )
                .when(ui.session.is_some(), |el| {
                    el.child(
                        self.button(
                            "gacha-revoke",
                            "删除本机逐抽凭据",
                            !ui.keyring_busy && !blocked,
                            0xe8b695,
                        )
                        .when(!ui.keyring_busy && !blocked, |el| {
                            el.on_click(cx.listener(|this, _, _, cx| this.gacha_revoke(cx)))
                        }),
                    )
                })
                .when(usable, |el| {
                    el.child(
                        self.button("gacha-roles", "刷新授权角色", !busy, 0xaabce7)
                            .when(!busy, |el| {
                                el.on_click(cx.listener(|this, _, _, cx| {
                                    this.account.gacha.roles();
                                    cx.notify();
                                }))
                            }),
                    )
                }),
        );
        if ui.consent && !ui.active() {
            panel=panel.child(div().flex().flex_col().gap_3()
            .child(div().text_sm().child("确认授予账号级令牌用于原神／星铁抽卡访问？仅在同意后生成二维码，仍需在手机确认。"))
            .child(div().flex().gap_3().child(self.button("gacha-confirm","我了解权限，生成二维码",!blocked,0x79e2cf).when(!blocked,|el|el.on_click(cx.listener(|this,_,_,cx|this.gacha_create(cx)))))
                .child(self.button("gacha-cancel-consent","取消",true,0xaabce7).on_click(cx.listener(|this,_,_,cx|{this.account.gacha.consent=false;cx.notify();})))));
        }
        if let Some(code) = ui.modules.clone() {
            panel = panel.child(
                div()
                    .flex()
                    .flex_col()
                    .items_center()
                    .gap_3()
                    .child(qr_canvas(code))
                    .child(
                        div()
                            .text_sm()
                            .child("米游社 App 扫码确认 · 不启动本机游戏"),
                    )
                    .child(
                        self.button("gacha-cancel", "取消本次扫码", !ui.keyring_busy, 0xaabce7)
                            .when(!ui.keyring_busy, |el| {
                                el.on_click(cx.listener(|this, _, _, cx| {
                                    let ui = &mut this.account.gacha;
                                    ui.inbox = None;
                                    ui.qr = None;
                                    ui.modules = None;
                                    ui.next_poll = None;
                                    ui.consent = false;
                                    ui.message = "已取消本次扫码，未更改已保存授权".into();
                                    cx.notify();
                                }))
                            }),
                    ),
            );
        }
        if !ui.message.is_empty() {
            panel = panel.child(
                div()
                    .text_sm()
                    .text_color(self.color(0x92a6bb))
                    .child(ui.message.clone()),
            );
        }
        if !ui.roles.is_empty() && usable {
            panel = panel.child(
                div()
                    .flex()
                    .flex_wrap()
                    .gap_3()
                    .child(
                        div()
                            .id("gacha-role-menu")
                            .px_4()
                            .py_3()
                            .rounded(px(18.))
                            .bg(self.color(0x22374a))
                            .child(
                                ui.roles
                                    .get(ui.selected)
                                    .map(|r| {
                                        format!(
                                            "{} · {} · UID {} ▾",
                                            r.game_name(),
                                            r.nickname,
                                            r.game_uid
                                        )
                                    })
                                    .unwrap_or_default(),
                            )
                            .when(!busy, |el| {
                                el.cursor_pointer().on_click(cx.listener(|this, _, _, cx| {
                                    this.account.gacha.menu = !this.account.gacha.menu;
                                    cx.notify();
                                }))
                            }),
                    )
                    .child(
                        self.button("gacha-verify", "验证逐抽访问", !busy, 0x79e2cf)
                            .when(!busy, |el| {
                                el.on_click(cx.listener(|this, _, _, cx| this.gacha_verify(cx)))
                            }),
                    ),
            );
            if ui.menu {
                panel = panel.child(div().flex().flex_col().gap_2().children(
                    ui.roles.iter().enumerate().map(|(i, r)| {
                        div()
                            .id(("gacha-role", i))
                            .p_3()
                            .rounded(px(18.))
                            .bg(self.color(0x22374a))
                            .cursor_pointer()
                            .text_sm()
                            .child(format!(
                                "{} · {} · {} · UID {}",
                                r.game_name(),
                                r.nickname,
                                r.region_name,
                                r.game_uid
                            ))
                            .on_click(cx.listener(move |this, _, _, cx| {
                                let ui = &mut this.account.gacha;
                                ui.selected = i;
                                ui.menu = false;
                                ui.message = "已切换角色，需重新验证逐抽访问".into();
                                cx.notify();
                            }))
                    }),
                ));
            }
        }
        panel
    }
}
