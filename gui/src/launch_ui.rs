use super::*;
use crate::text_input::TextInput;
use gpui::{Bounds, ClipboardItem, Entity, Window, WindowBounds, WindowOptions, size};
use hoyo_center_core::launch::*;
use std::collections::BTreeMap;

fn launch_icon(kind: &'static str, color: u32) -> impl IntoElement {
    gpui::canvas(
        |_, _, _| (),
        move |bounds, _, window, _| {
            let p = |x: f32, y: f32| bounds.origin + gpui::point(px(x), px(y));
            let mut path = if kind == "play" {
                gpui::PathBuilder::fill()
            } else {
                gpui::PathBuilder::stroke(px(1.5))
            };
            match kind {
                "play" => {
                    path.move_to(p(6., 3.5));
                    path.line_to(p(15.5, 10.));
                    path.line_to(p(6., 16.5));
                    path.close();
                }
                "settings" => {
                    for i in 0..=64 {
                        let a = i as f32 / 64. * std::f32::consts::TAU;
                        let q = p(10. + 5. * a.cos(), 10. + 5. * a.sin());
                        if i == 0 {
                            path.move_to(q)
                        } else {
                            path.line_to(q)
                        }
                    }
                    for i in 0..8 {
                        let a = i as f32 / 8. * std::f32::consts::TAU;
                        path.move_to(p(10. + 6. * a.cos(), 10. + 6. * a.sin()));
                        path.line_to(p(10. + 8. * a.cos(), 10. + 8. * a.sin()));
                    }
                    for i in 0..=32 {
                        let a = i as f32 / 32. * std::f32::consts::TAU;
                        let q = p(10. + 1.8 * a.cos(), 10. + 1.8 * a.sin());
                        if i == 0 {
                            path.move_to(q)
                        } else {
                            path.line_to(q)
                        }
                    }
                }
                _ => {
                    path.move_to(p(4., 3.));
                    path.line_to(p(16., 3.));
                    path.line_to(p(16., 17.));
                    path.line_to(p(4., 17.));
                    path.close();
                    for y in [7., 10., 13.] {
                        path.move_to(p(7., y));
                        path.line_to(p(13., y));
                    }
                }
            }
            if let Ok(path) = path.build() {
                window.paint_path(path, rgb(color));
            }
        },
    )
    .size(px(20.))
    .flex_shrink_0()
}

#[derive(Default)]
pub struct LaunchUi {
    pub playtime: super::playtime_ui::PlaytimeUi,
    pub log_windows: HashMap<String, gpui::AnyWindowHandle>,
    pub store: ProfileStore,
    pub sessions: Vec<LaunchSession>,
    pub available: bool,
    pub message: String,
    pub message_game: String,
    pub action_response: bool,
    pub poll_error: bool,
    pub menu: bool,
    pub confirming_stop: bool,
    pub confirming_unknown: bool,
    pub pending: bool,
    pub inbox: Option<std::sync::mpsc::Receiver<anyhow::Result<Vec<LaunchSession>>>>,
}
impl LaunchUi {
    pub fn session(&self, game: &str) -> Option<&LaunchSession> {
        self.sessions.iter().rev().find(|s| s.game == game)
    }
    pub fn blocked(&self, game: &str) -> bool {
        self.session(game)
            .is_some_and(|s| s.state.active() || s.state == LaunchState::Unknown)
    }
}
impl Updater {
    pub fn launch_poll(&mut self, cx: &mut Context<Self>) {
        self.account_poll(cx);
        self.playtime_poll(cx);
        if let Some(rx) = &self.launch.inbox
            && let Ok(result) = rx.try_recv()
        {
            self.launch.pending = false;
            self.launch.inbox = None;
            match result {
                Ok(s) => {
                    self.launch.sessions = s;
                    self.launch.available = true;
                    if self.launch.action_response || self.launch.poll_error {
                        self.launch.message.clear();
                    }
                    self.launch.poll_error = false;
                }
                Err(e) => {
                    self.launch.poll_error = !self.launch.action_response;
                    if self.launch.poll_error {
                        self.launch.message_game.clear();
                    }
                    self.launch.message = e.to_string();
                }
            }
            self.launch.action_response = false;
            cx.notify();
        }
        if self.launch.inbox.is_none() {
            if let Ok(store) = ProfileStore::load() {
                self.launch.store = store;
            }
            let (tx, rx) = std::sync::mpsc::channel();
            self.launch.inbox = Some(rx);
            SERVICES.get().unwrap().runtime.spawn(async move {
                let result = async {
                    LaunchManager::available().await?;
                    LaunchManager::default().refreshed().await
                }
                .await;
                let _ = tx.send(result);
            });
        }
    }
    fn launch_action(&mut self, action: &str, cx: &mut Context<Self>) {
        if self.launch.pending {
            return;
        }
        let manager = LaunchManager::default();
        let profile = self.launch.store.default_for(&self.page_key).cloned();
        let session = self.launch.session(&self.page_key).cloned();
        let action = action.to_owned();
        if action == "start" && profile.is_none() {
            self.launch_settings(cx);
            return;
        }
        let page_busy = self.pages.get(&self.page_key).is_some_and(|p| {
            p.busy
                && matches!(
                    p.active,
                    Some(
                        Operation::Apply
                            | Operation::InstallApply
                            | Operation::InstallRetry
                            | Operation::RepairCheck
                            | Operation::RepairApply
                            | Operation::SetPath
                    )
                )
        });
        if action == "start" && page_busy {
            self.launch.message_game = self.page_key.clone();
            self.launch.message = "正在修改游戏文件，请等待任务结束".into();
            cx.notify();
            return;
        }
        self.launch.message.clear();
        self.launch.message_game = self.page_key.clone();
        self.launch.action_response = true;
        self.launch.pending = true;
        self.launch.confirming_stop = false;
        self.launch.confirming_unknown = false;
        let (tx, rx) = std::sync::mpsc::channel();
        self.launch.inbox = Some(rx);
        SERVICES.get().unwrap().runtime.spawn(async move {
            let result = async {
                match action.as_str() {
                    "start" => {
                        let p = profile.context("请先配置启动方案")?;
                        manager.start(&p).await?;
                    }
                    "stop" => {
                        manager.stop(&session.context("没有运行会话")?.id).await?;
                    }
                    "cleanup" => {
                        manager
                            .stop_cleanup(&session.context("没有清理会话")?.id)
                            .await?;
                    }
                    "ack" => {
                        manager
                            .acknowledge_unknown(&session.context("没有待确认会话")?.game)
                            .await?;
                    }
                    _ => {}
                }
                manager.refreshed().await
            }
            .await;
            let _ = tx.send(result);
        });
        cx.notify();
    }
    fn launch_settings(&mut self, cx: &mut Context<Self>) {
        let game = self.page_key.clone();
        let light = self.theme.is_light();
        let data = self.root.clone();
        let bounds = Bounds::centered(None, size(px(780.), px(810.)), cx);
        let opened = cx.open_window(
            WindowOptions {
                window_bounds: Some(WindowBounds::Windowed(bounds)),
                titlebar: Some(gpui::TitlebarOptions {
                    title: Some("启动设置".into()),
                    ..Default::default()
                }),
                app_id: Some("hoyo-center".into()),
                ..Default::default()
            },
            move |_, cx| cx.new(|cx| LaunchEditor::new(game, light, data, cx)),
        );
        if let Ok(handle) = opened {
            let _ = handle.update(cx, |_, window, _| window.activate_window());
        }
    }
    fn launch_logs(&mut self, cx: &mut Context<Self>) {
        let game = self.page_key.clone();
        if let Some(handle) = self.launch.log_windows.get(&game)
            && handle
                .update(cx, |_, window, _| window.activate_window())
                .is_ok()
        {
            return;
        }
        let text = self
            .launch
            .session(&self.page_key)
            .and_then(|s| LaunchManager::default().log(&s.id).ok())
            .unwrap_or_else(|| "尚无启动日志".into());
        let text = if text.len() > 128 * 1024 {
            let mut start = text.len() - 128 * 1024;
            while !text.is_char_boundary(start) {
                start += 1;
            }
            let header = text.lines().take(5).collect::<Vec<_>>().join("\n");
            format!("{header}\n（输出仅显示最近 128 KiB）\n{}", &text[start..])
        } else {
            text
        };
        let light = self.theme.is_light();
        let opened = cx.open_window(
            WindowOptions {
                titlebar: Some(gpui::TitlebarOptions {
                    title: Some("启动日志 · 原始输出可能包含敏感信息".into()),
                    ..Default::default()
                }),
                app_id: Some("hoyo-center".into()),
                ..Default::default()
            },
            move |_, cx| cx.new(|cx| LogView::new(game, text, light, cx)),
        );
        if let Ok(handle) = opened {
            self.launch
                .log_windows
                .insert(self.page_key.clone(), handle.into());
            let _ = handle.update(cx, |_, window, _| window.activate_window());
        }
    }
    pub fn launch_bar(&self, cx: &Context<Self>) -> impl IntoElement {
        let session = self.launch.session(&self.page_key);
        let active = session.is_some_and(|s| s.state.active());
        let unknown = session.is_some_and(|s| s.state == LaunchState::Unknown);
        let configured = self.launch.store.default_for(&self.page_key).is_some();
        let profiles = self.launch.store.for_game(&self.page_key);
        let message = if !self.launch.message.is_empty()
            && (self.launch.message_game.is_empty() || self.launch.message_game == self.page_key)
        {
            self.launch.message.clone()
        } else {
            session
                .map(|s| format!("{} · {}", s.state.label(), s.message))
                .unwrap_or_else(|| {
                    if self.launch.available {
                        "请选择启动方案；首次使用请配置已有环境".into()
                    } else {
                        "正在检查启动环境；需要 systemd 用户服务".into()
                    }
                })
        };
        let enabled = !active && !self.launch.pending && self.launch.available;
        let surface = self.color(0x162234);
        let border = self.color(0x263243);
        let foreground = self.color(0xe5edf7);
        let profile_name = self
            .launch
            .store
            .default_for(&self.page_key)
            .map(|p| p.name.clone())
            .unwrap_or_else(|| "选择启动方案".into());
        div().flex().flex_col().gap_2()
            .child(div().flex().flex_wrap().items_center().gap_2()
                .child(div().id("game-launch").h(px(44.)).min_w(px(148.)).px_5().rounded(px(18.)).flex().items_center().justify_center().gap_2().text_sm()
                    .bg(if enabled {rgb(0x79e2cf)}else{border}).text_color(if enabled{rgb(0x0c1724)}else{self.color(0x8996a8)})
                    .when(enabled,|el|el.cursor_pointer().hover(|s|s.opacity(0.85)))
                    .child(launch_icon("play",if enabled{0x0c1724}else{self.theme.color(0x8996a8)}))
                    .child(if active{"游戏运行中"}else if configured{"开始游戏"}else{"配置启动"})
                    .on_click(cx.listener(move|this,_,_,cx|{if enabled { if this.launch.blocked(&this.page_key){this.launch.confirming_unknown=true;cx.notify()}else{this.launch_action("start",cx)} }})))
                .child(div().relative().w(px(210.)).child(div().id("launch-profiles").h(px(44.)).px_4().rounded(px(18.)).border_1().border_color(border).bg(surface).flex().items_center().justify_between().gap_3().text_sm().cursor_pointer()
                    .child(div().truncate().child(profile_name.clone())).child("⌄")
                    .on_click(cx.listener(|this,_,_,cx|{this.launch.menu= !this.launch.menu;cx.notify();})))
                    .when(self.launch.menu,|el|el.child(gpui::deferred(div().id("launch-profile-popup").absolute().top(px(50.)).left_0().w(px(260.)).p_2().rounded(px(20.)).border_1().border_color(border).bg(surface).shadow_lg()
                        .on_mouse_down_out(cx.listener(|this,_,_,cx|{this.launch.menu=false;cx.notify();}))
                        .when(profiles.is_empty(),|el|el.child(div().p_3().text_sm().child("暂无方案，请打开启动设置")))
                        .children(profiles.into_iter().map(|p|{let id=p.id.clone();div().id(gpui::ElementId::Name(p.id.into())).p_3().rounded(px(14.)).cursor_pointer().text_sm().hover(|s|s.bg(border)).child(p.name).on_click(cx.listener(move|this,_,_,cx|{this.launch.store.defaults.insert(this.page_key.clone(),id.clone());if let Err(e)=this.launch.store.save(){this.launch.message=e.to_string();}this.launch.menu=false;cx.notify();}))}))).with_priority(2))))
                .child(div().id("launch-settings").size(px(44.)).rounded(px(18.)).bg(surface).border_1().border_color(border).flex().items_center().justify_center().cursor_pointer().hover(|s|s.bg(border)).child(launch_icon("settings",self.theme.color(0xe5edf7))).on_click(cx.listener(|this,_,_,cx|this.launch_settings(cx))))
                .child(div().id("launch-log").size(px(44.)).rounded(px(18.)).flex().items_center().justify_center().text_color(foreground).cursor_pointer().hover(|s|s.bg(border)).child(launch_icon("log",self.theme.color(0x9aabba))).on_click(cx.listener(|this,_,_,cx|this.launch_logs(cx))))
                .when(active||unknown,|el|el.child(self.button("launch-stop",if session.is_some_and(|s|s.state==LaunchState::Preparing){"取消启动"}else if session.is_some_and(|s|s.state==LaunchState::Cleaning){"停止清理"}else{"强制停止"},!self.launch.pending,0xf4ac9f).on_click(cx.listener(|this,_,_,cx|{this.launch.confirming_stop=true;cx.notify()})))))
            .child(div().text_xs().text_color(self.color(0x9aabba)).child(message))
            .child(div().id("playtime-open").text_sm().cursor_pointer().text_color(self.color(0x9aabba))
                .child(if self.launch.playtime.errors.contains_key(&self.page_key) { "统计不可用 · 游玩记录".into() } else { format!("累计游玩 {} · 游玩记录 ›", self.launch.playtime.totals.get(&self.page_key).map(|ms|hoyo_center_core::launch::playtime::format_time(*ms)).unwrap_or_else(||"—".into())) })
                .on_click(cx.listener(|this,_,_,cx|this.playtime_open(cx))))
            .when(self.launch.confirming_stop,|el|el.child(div().p_3().rounded(px(20.)).bg(self.color(0x162234)).flex().flex_col().gap_2().child("确认强制停止本次受管进程？未保存进度可能丢失。共享 Prefix 可能影响其他程序；外部委托进程可能无法停止。")
                .child(div().flex().gap_3().child(self.button("launch-stop-yes","确认停止",true,0xf4ac9f).on_click(cx.listener(|this,_,_,cx|{let action=if this.launch.session(&this.page_key).is_some_and(|s|s.state==LaunchState::Cleaning){"cleanup"}else{"stop"};this.launch_action(action,cx)})))
                    .child(self.button("launch-stop-no","取消",true,0xa7b5c8).on_click(cx.listener(|this,_,_,cx|{this.launch.confirming_stop=false;cx.notify()}))))))
            .when(unknown||self.launch.confirming_unknown,|el|el.child(div().flex().gap_3().items_center().child("请确认游戏已退出，再解除状态未知限制。")
                .child(self.button("launch-ack","确认已退出",true,0xa7b5c8).on_click(cx.listener(|this,_,_,cx|this.launch_action("ack",cx))))))
    }
}
use anyhow::Context as _;
struct LogView {
    text: String,
    light: bool,
    follow: bool,
    scroll: gpui::ScrollHandle,
    inbox: Option<mpsc::Receiver<anyhow::Result<String>>>,
    game: String,
}
impl LogView {
    fn new(game: String, text: String, light: bool, cx: &mut Context<Self>) -> Self {
        cx.spawn(async move |view, cx| {
            loop {
                gpui::Timer::after(Duration::from_millis(500)).await;
                if view.update(cx, |v, cx| v.poll(cx)).is_err() {
                    break;
                }
            }
        })
        .detach();
        Self {
            text,
            light,
            follow: true,
            scroll: gpui::ScrollHandle::new(),
            inbox: None,
            game,
        }
    }
    fn poll(&mut self, cx: &mut Context<Self>) {
        if let Some(rx) = &self.inbox
            && let Ok(result) = rx.try_recv()
        {
            self.inbox = None;
            let text = match result {
                Ok(text) => text,
                Err(_) => "暂时无法读取启动日志，正在重试。".into(),
            };
            if self.text != text {
                self.text = text;
                if self.follow {
                    self.scroll.scroll_to_bottom();
                }
                cx.notify();
            }
        }
        if self.inbox.is_none() {
            let (tx, rx) = mpsc::channel();
            self.inbox = Some(rx);
            let game = self.game.clone();
            SERVICES.get().unwrap().runtime.spawn_blocking(move || {
                let _ = tx.send((|| {
                    let manager = LaunchManager::default();
                    match manager.sessions()?.iter().rev().find(|s| s.game == game) {
                        Some(s) => manager.log(&s.id).map(log_tail),
                        None => Ok("尚无启动日志".into()),
                    }
                })());
            });
        }
    }
}
fn log_tail(text: String) -> String {
    if text.len() <= 128 * 1024 {
        return text;
    }
    let mut start = text.len() - 128 * 1024;
    while !text.is_char_boundary(start) {
        start += 1;
    }
    let header = text.lines().take(5).collect::<Vec<_>>().join("\n");
    format!("{header}\n（输出仅显示最近 128 KiB）\n{}", &text[start..])
}
impl Render for LogView {
    fn render(&mut self, _: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let text = self.text.clone();
        div()
            .font_family(super::system_font::family())
            .size_full()
            .bg(rgb(if self.light { 0xf5f7fb } else { 0x0c1420 }))
            .text_color(rgb(if self.light { 0x182638 } else { 0xe5edf8 }))
            .p_5()
            .flex()
            .flex_col()
            .gap_3()
            .child(
                div()
                    .id("copy-log")
                    .p_3()
                    .cursor_pointer()
                    .child("复制原始日志（可能包含敏感信息）")
                    .on_click(cx.listener(move |_, _, _, cx| {
                        cx.write_to_clipboard(ClipboardItem::new_string(text.clone()))
                    })),
            )
            .child(
                div()
                    .id("follow-log")
                    .cursor_pointer()
                    .child(if self.follow {
                        "✓ 实时更新 · 跟随最新输出"
                    } else {
                        "实时更新 · 已暂停自动滚动"
                    })
                    .on_click(cx.listener(|this, _, _, cx| {
                        this.follow = !this.follow;
                        if this.follow {
                            this.scroll.scroll_to_bottom();
                        }
                        cx.notify();
                    })),
            )
            .child(
                div()
                    .id("log-scroll")
                    .track_scroll(&self.scroll)
                    .min_h_0()
                    .overflow_y_scroll()
                    .flex_1()
                    .text_sm()
                    .child(self.text.clone()),
            )
    }
}

struct LaunchEditor {
    game: String,
    data: PathBuf,
    light: bool,
    store: ProfileStore,
    profile: LaunchProfile,
    fields: BTreeMap<&'static str, Entity<TextInput>>,
    environment_rows: Vec<(Entity<TextInput>, Entity<TextInput>)>,
    compatibility: bool,
    proton: bool,
    advanced: bool,
    wait: bool,
    gamemode: bool,
    mangohud: bool,
    message: String,
    import: Option<ImportPreview>,
    runner_menu: bool,
    tool_menu: bool,
    tools: Vec<Tool>,
    lutris_entries: Vec<LutrisEntry>,
    lutris_open: bool,
    lutris_menu: bool,
    lutris_selected: Option<PathBuf>,
}
const FIELDS: &[(&str, &str)] = &[
    ("name", "方案名称"),
    ("script", "启动脚本"),
    ("tool", "Wine 可执行文件 / Proton 目录"),
    ("umu", "umu-run（留空自动检测系统与 Lutris）"),
    (
        "mangohud_config",
        "MangoHud 配置文件（留空使用 MangoHud 默认配置）",
    ),
    ("prefix", "Prefix 路径（可选目录或填写新路径）"),
    ("exe", "入口程序"),
    ("args", "参数（支持引号，不执行 Shell）"),
    ("cwd", "工作目录（留空为入口目录）"),
    ("wrapper", "命令包装器"),
    ("gamescope", "Gamescope 命令与参数（留空禁用）"),
    (
        "dpi",
        "DPI（留空保持原值，96 = 100%，144 = 150%，192 = 200%）",
    ),
    ("dll", "DLL 覆盖"),
    ("gameid", "umu GAMEID"),
    ("pre", "启动前脚本"),
    ("post", "结束后脚本"),
];
impl LaunchEditor {
    fn new(game: String, light: bool, data: PathBuf, cx: &mut Context<Self>) -> Self {
        let store = ProfileStore::load().unwrap_or_default();
        let profile = store
            .default_for(&game)
            .cloned()
            .unwrap_or_else(|| LaunchProfile::script(&game));
        let mut this = Self {
            game,
            data,
            light,
            store,
            profile: profile.clone(),
            fields: BTreeMap::new(),
            environment_rows: Vec::new(),
            compatibility: false,
            proton: false,
            advanced: false,
            wait: true,
            gamemode: false,
            mangohud: false,
            message: String::new(),
            import: None,
            runner_menu: false,
            tool_menu: false,
            tools: discover_tools(),
            lutris_entries: Vec::new(),
            lutris_open: false,
            lutris_menu: false,
            lutris_selected: None,
        };
        for (key, _) in FIELDS {
            this.fields.insert(key, cx.new(|cx| TextInput::new("", cx)));
        }
        this.load(profile, cx);
        this
    }
    fn value(&self, key: &str, cx: &App) -> String {
        self.fields[key].read(cx).value()
    }
    fn set(&mut self, key: &str, value: impl AsRef<str>, cx: &mut Context<Self>) {
        self.fields[key].update(cx, |input, cx| input.set(value.as_ref(), cx));
    }
    fn fill_detected_umu(&mut self, cx: &mut Context<Self>) {
        if self.proton
            && self.value("umu", cx).is_empty()
            && let Some(path) = discover_umu()
        {
            self.set("umu", path.to_string_lossy(), cx);
        }
    }
    fn load(&mut self, p: LaunchProfile, cx: &mut Context<Self>) {
        self.runner_menu = false;
        self.tool_menu = false;
        self.environment_rows.clear();
        self.proton = false;
        self.wait = true;
        self.gamemode = false;
        self.mangohud = false;
        for (key, _) in FIELDS {
            self.set(key, "", cx)
        }
        self.set("name", &p.name, cx);
        self.compatibility = matches!(p.method, LaunchMethod::Compatibility(_));
        match &p.method {
            LaunchMethod::Script { script } => self.set("script", script.to_string_lossy(), cx),
            LaunchMethod::Compatibility(c) => {
                self.proton = c.runner == Runner::Proton;
                self.wait = c.wait_for_pre;
                self.gamemode = c.gamemode;
                self.mangohud = c.mangohud;
                self.set("dpi", c.dpi.map(|v| v.to_string()).unwrap_or_default(), cx);
                for (key, path) in [
                    ("tool", &c.tool),
                    ("umu", &c.umu),
                    ("mangohud_config", &c.mangohud_config),
                    ("prefix", &c.prefix),
                    ("exe", &c.executable),
                    ("cwd", &c.working_directory),
                ] {
                    self.set(key, path.to_string_lossy(), cx)
                }
                self.set("args", shell_words::join(&c.arguments), cx);
                self.set("wrapper", shell_words::join(&c.wrapper), cx);
                self.set("gamescope", shell_words::join(&c.gamescope), cx);
                self.set("dll", &c.dll_overrides, cx);
                self.set("gameid", &c.game_id, cx);
                for (key, value) in &c.environment {
                    self.environment_rows.push((
                        cx.new(|cx| TextInput::new(key, cx)),
                        cx.new(|cx| TextInput::new(value, cx)),
                    ));
                }
                if let Some(p) = &c.pre_script {
                    self.set("pre", p.to_string_lossy(), cx)
                }
                if let Some(p) = &c.post_script {
                    self.set("post", p.to_string_lossy(), cx)
                }
            }
        }
        self.fill_detected_umu(cx);
        self.profile = p;
        cx.notify();
    }
    fn draft(&self, cx: &App) -> anyhow::Result<LaunchProfile> {
        let method = if self.compatibility {
            let mut c = Compatibility::new();
            c.runner = if self.proton {
                Runner::Proton
            } else {
                Runner::Wine
            };
            c.tool = self.value("tool", cx).into();
            c.umu = self.value("umu", cx).into();
            c.prefix = self.value("prefix", cx).into();
            c.executable = self.value("exe", cx).into();
            c.working_directory = self.value("cwd", cx).into();
            c.arguments = shell_words::split(&self.value("args", cx))?;
            c.wrapper = shell_words::split(&self.value("wrapper", cx))?;
            c.gamescope = shell_words::split(&self.value("gamescope", cx))?;
            c.dll_overrides = self.value("dll", cx);
            c.game_id = self.value("gameid", cx);
            c.wait_for_pre = self.wait;
            c.gamemode = self.gamemode;
            c.mangohud = self.mangohud;
            let dpi = self.value("dpi", cx);
            c.dpi = if dpi.trim().is_empty() {
                None
            } else {
                Some(
                    dpi.trim()
                        .parse::<u32>()
                        .map_err(|_| anyhow::anyhow!("DPI 请输入 48–768 之间的整数"))?,
                )
            };
            c.mangohud_config = self.value("mangohud_config", cx).into();
            for (key, value) in &self.environment_rows {
                let key = key.read(cx).value();
                let value = value.read(cx).value();
                if key.is_empty() {
                    anyhow::bail!("环境变量名不能为空，请填写或删除空行")
                }
                if key.contains(['=', '\0']) || value.contains('\0') {
                    anyhow::bail!("环境变量名不能包含 =，名称和值不能包含空字符")
                }
                if c.environment.insert(key.clone(), value).is_some() {
                    anyhow::bail!("环境变量名重复：{key}")
                }
            }
            for (key, target) in [("pre", &mut c.pre_script), ("post", &mut c.post_script)] {
                let v = self.value(key, cx);
                *target = (!v.is_empty()).then(|| v.into());
            }
            LaunchMethod::Compatibility(Box::new(c))
        } else {
            LaunchMethod::Script {
                script: self.value("script", cx).into(),
            }
        };
        Ok(LaunchProfile {
            id: self.profile.id.clone(),
            game: self.game.clone(),
            name: self.value("name", cx),
            method,
        })
    }
    fn save(&mut self, cx: &mut Context<Self>) -> bool {
        let result = (|| -> anyhow::Result<()> {
            let p = self.draft(cx)?;
            build_snapshot(&p)?;
            self.store = ProfileStore::load()?;
            self.store.put(p.clone())?;
            self.store.save()?;
            self.profile = p;
            Ok(())
        })();
        let saved = result.is_ok();
        self.message = match result {
            Ok(()) => {
                self.import = None;
                "方案已保存，下次启动生效".into()
            }
            Err(e) => e.to_string(),
        };
        cx.notify();
        saved
    }
    fn shortcuts(&mut self, cx: &mut Context<Self>) {
        let result = (|| -> anyhow::Result<ShortcutDialog> {
            let store = ProfileStore::load()?;
            let profiles = store.for_game(&self.game);
            if profiles.is_empty() {
                anyhow::bail!("请先保存一个启动方案，再创建快捷方式")
            }
            Ok(ShortcutDialog {
                game: self.game.clone(),
                data: self.data.clone(),
                light: self.light,
                profiles,
                selected: None,
                menu_open: false,
                menu: true,
                desktop: false,
                locations: shortcut::Locations::discover(),
                message: String::new(),
            })
        })();
        match result {
            Ok(dialog) => {
                let bounds = Bounds::centered(None, size(px(640.), px(520.)), cx);
                match cx.open_window(
                    WindowOptions {
                        window_bounds: Some(WindowBounds::Windowed(bounds)),
                        titlebar: Some(gpui::TitlebarOptions {
                            title: Some("创建游戏快捷方式".into()),
                            ..Default::default()
                        }),
                        app_id: Some("hoyo-center".into()),
                        ..Default::default()
                    },
                    move |_, cx| cx.new(|_| dialog),
                ) {
                    Ok(handle) => {
                        let _ = handle.update(cx, |_, window, _| window.activate_window());
                    }
                    Err(e) => self.message = e.to_string(),
                }
            }
            Err(e) => self.message = e.to_string(),
        }
        cx.notify();
    }
    fn pick(&mut self, key: &'static str, cx: &mut Context<Self>) {
        let dirs = matches!(key, "prefix" | "cwd") || (key == "tool" && self.proton);
        let prompt = cx.prompt_for_paths(gpui::PathPromptOptions {
            files: !dirs,
            directories: dirs,
            multiple: false,
            prompt: Some("选择启动配置路径".into()),
        });
        cx.spawn(async move |this, cx| {
            if let Ok(Ok(Some(paths))) = prompt.await
                && let Some(p) = paths.first()
            {
                let _ = this.update(cx, |this, cx| this.set(key, p.to_string_lossy(), cx));
            }
        })
        .detach();
    }
    fn preview_lutris(&mut self, path: &std::path::Path, cx: &mut Context<Self>) {
        match import_lutris(path, &self.game) {
            Ok(mut preview) => {
                if let Some(entry) = self.lutris_entries.iter().find(|entry| entry.path == path) {
                    preview.profile.name = entry.name.clone();
                }
                self.load(preview.profile.clone(), cx);
                self.message = format!(
                    "导入预览：{}\n需补选：{}\n暂不支持：{}",
                    preview.recognized.join("；"),
                    preview.missing.join("、"),
                    preview.unsupported.join("；")
                );
                self.import = Some(preview);
                self.advanced = true;
                self.lutris_open = false;
            }
            Err(e) => self.message = e.to_string(),
        }
        cx.notify();
    }
    fn import_file(&mut self, cx: &mut Context<Self>) {
        let prompt = cx.prompt_for_paths(gpui::PathPromptOptions {
            files: true,
            directories: false,
            multiple: false,
            prompt: Some("选择 Lutris 游戏 YAML 配置".into()),
        });
        cx.spawn(async move |this, cx| {
            if let Ok(Ok(Some(paths))) = prompt.await
                && let Some(p) = paths.first()
            {
                let _ = this.update(cx, |this, cx| {
                    this.preview_lutris(p, cx);
                });
            }
        })
        .detach();
    }
    fn lutris_list(&self, cx: &mut Context<Self>) -> impl IntoElement {
        let border = rgb(if self.light { 0xdde5ef } else { 0x30405a });
        let surface = rgb(if self.light { 0xffffff } else { 0x162234 });
        let selected = self
            .lutris_selected
            .as_ref()
            .and_then(|path| self.lutris_entries.iter().find(|entry| &entry.path == path));
        let label = selected
            .map(|e| e.name.clone())
            .unwrap_or_else(|| format!("选择 Lutris 配置（{} 项） ▾", self.lutris_entries.len()));
        div()
            .flex()
            .flex_col()
            .gap_2()
            .p_3()
            .rounded(px(20.))
            .border_1()
            .border_color(border)
            .child("从 Lutris 导入 · 选择配置后预览，不修改原配置")
            .child(
                div()
                    .relative()
                    .child(
                        self.button("lutris-select", label)
                            .w_full()
                            .on_click(cx.listener(|this, _, _, cx| {
                                this.lutris_menu = !this.lutris_menu;
                                cx.notify();
                            })),
                    )
                    .when(self.lutris_menu, |el| {
                        el.child(
                            gpui::deferred(
                                div()
                                    .id("lutris-options")
                                    .absolute()
                                    .top(px(46.))
                                    .left_0()
                                    .w_full()
                                    .p_2()
                                    .rounded(px(14.))
                                    .border_1()
                                    .border_color(border)
                                    .bg(surface)
                                    .shadow_lg()
                                    .on_mouse_down_out(cx.listener(|this, _, _, cx| {
                                        this.lutris_menu = false;
                                        cx.notify();
                                    }))
                                    .child(
                                        div()
                                            .id("lutris-dropdown-scroll")
                                            .max_h(px(280.))
                                            .overflow_y_scroll()
                                            .when(self.lutris_entries.is_empty(), |el| {
                                                el.child("未发现配置，请刷新或手动选择文件")
                                            })
                                            .children(self.lutris_entries.iter().map(|entry| {
                                                let path = entry.path.clone();
                                                div()
                                                    .id(gpui::ElementId::Name(
                                                        entry
                                                            .path
                                                            .to_string_lossy()
                                                            .into_owned()
                                                            .into(),
                                                    ))
                                                    .p_2()
                                                    .rounded(px(10.))
                                                    .cursor_pointer()
                                                    .hover(|s| s.bg(border))
                                                    .child(format!(
                                                        "{}{}",
                                                        entry.name,
                                                        if entry.error.is_some() {
                                                            " · 不可导入"
                                                        } else {
                                                            ""
                                                        }
                                                    ))
                                                    .child(div().text_xs().child(
                                                        entry.path.to_string_lossy().into_owned(),
                                                    ))
                                                    .on_click(cx.listener(move |this, _, _, cx| {
                                                        this.lutris_selected = Some(path.clone());
                                                        this.lutris_menu = false;
                                                        let error = this
                                                            .lutris_entries
                                                            .iter()
                                                            .find(|entry| entry.path == path)
                                                            .and_then(|entry| entry.error.clone());
                                                        if let Some(error) = error {
                                                            this.message = error;
                                                        } else {
                                                            this.preview_lutris(&path, cx);
                                                        }
                                                        cx.notify();
                                                    }))
                                            })),
                                    ),
                            )
                            .with_priority(4),
                        )
                    }),
            )
            .when_some(selected, |el, entry| {
                el.child(div().text_xs().child(format!("兼容工具：{}", entry.tool)))
                    .child(
                        div()
                            .text_xs()
                            .child(format!("Prefix：{}", entry.prefix.display())),
                    )
                    .child(
                        div()
                            .text_xs()
                            .child(format!("入口：{}", entry.executable.display())),
                    )
                    .when_some(entry.error.clone(), |el, error| el.child(error))
            })
            .child(
                div()
                    .flex()
                    .gap_2()
                    .child(
                        self.button("lutris-refresh", "刷新列表")
                            .on_click(cx.listener(|this, _, _, cx| {
                                this.lutris_entries = discover_lutris();
                                cx.notify();
                            })),
                    )
                    .child(
                        self.button("lutris-file", "手动选择文件…")
                            .on_click(cx.listener(|this, _, _, cx| this.import_file(cx))),
                    )
                    .child(self.button("lutris-close", "收起").on_click(cx.listener(
                        |this, _, _, cx| {
                            this.lutris_open = false;
                            this.lutris_menu = false;
                            cx.notify();
                        },
                    ))),
            )
    }
    fn button(
        &self,
        id: impl Into<gpui::SharedString>,
        text: impl Into<gpui::SharedString>,
    ) -> gpui::Stateful<gpui::Div> {
        div()
            .id(gpui::ElementId::Name(id.into()))
            .px_3()
            .py_2()
            .rounded(px(18.))
            .bg(rgb(if self.light { 0xdce6ef } else { 0x30405a }))
            .cursor_pointer()
            .child(text.into())
    }
    fn compatibility_selectors(&self, cx: &Context<Self>) -> impl IntoElement {
        let surface = rgb(if self.light { 0xffffff } else { 0x162234 });
        let border = rgb(if self.light { 0xdce6ef } else { 0x30405a });
        let runner = if self.proton {
            Runner::Proton
        } else {
            Runner::Wine
        };
        let path = PathBuf::from(self.value("tool", cx));
        let tool_label = self
            .tools
            .iter()
            .find(|t| t.runner == runner && t.path == path)
            .map(|t| t.name.clone())
            .unwrap_or_else(|| {
                if path.as_os_str().is_empty() {
                    "选择已发现的兼容工具".into()
                } else {
                    "自定义路径".into()
                }
            });
        let trigger = |id: &'static str, label: String| {
            div()
                .id(id)
                .h(px(44.))
                .px_4()
                .rounded(px(18.))
                .bg(surface)
                .border_1()
                .border_color(border)
                .flex()
                .items_center()
                .justify_between()
                .gap_3()
                .cursor_pointer()
                .child(div().truncate().child(label))
                .child("⌄")
        };
        div().flex().flex_col().gap_2()
            .child(div().text_sm().child("兼容层"))
            .child(div().flex().gap_3()
                .child(div().relative().w(px(200.)).child(trigger("runner-select",if self.proton{"Proton + umu".into()}else{"Wine".into()}).on_click(cx.listener(|this,_,_,cx|{this.runner_menu= !this.runner_menu;this.tool_menu=false;cx.notify();})))
                    .when(self.runner_menu,|el|el.child(gpui::deferred(div().id("runner-options").absolute().top(px(50.)).left_0().w_full().p_2().rounded(px(20.)).border_1().border_color(border).bg(surface).shadow_lg()
                        .on_mouse_down_out(cx.listener(|this,_,_,cx|{this.runner_menu=false;cx.notify();}))
                        .children([(false,"Wine"),(true,"Proton + umu")].into_iter().map(|(proton,label)|div().id(if proton{"runner-proton"}else{"runner-wine"}).p_3().rounded(px(14.)).hover(|s|s.bg(border)).cursor_pointer().child(label).on_click(cx.listener(move|this,_,_,cx|{if this.proton!=proton { this.set("tool","",cx); }this.proton=proton;this.fill_detected_umu(cx);this.runner_menu=false;cx.notify();})))))
                        .with_priority(3))))
                .child(div().relative().flex_1().min_w_0().child(trigger("tool-select",tool_label).on_click(cx.listener(|this,_,_,cx|{this.tool_menu= !this.tool_menu;if this.tool_menu {this.tools=discover_tools();}this.runner_menu=false;cx.notify();})))
                    .when(self.tool_menu,|el|el.child(gpui::deferred(div().id("tool-options").absolute().top(px(50.)).left_0().w_full().p_2().rounded(px(20.)).border_1().border_color(border).bg(surface).shadow_lg()
                        .on_mouse_down_out(cx.listener(|this,_,_,cx|{this.tool_menu=false;cx.notify();}))
                        .child(div().id("tool-options-scroll").max_h(px(260.)).overflow_y_scroll().children(self.tools.iter().filter(|t|t.runner==runner).cloned().map(|t|div().id(gpui::ElementId::Name(t.path.to_string_lossy().into_owned().into())).p_3().rounded(px(14.)).cursor_pointer().hover(|s|s.bg(border)).child(t.name).on_click(cx.listener(move|this,_,_,cx|{this.set("tool",t.path.to_string_lossy(),cx);this.tool_menu=false;cx.notify();}))))
                            .child(div().id("custom-tool").p_3().rounded(px(14.)).cursor_pointer().hover(|s|s.bg(border)).child("浏览自定义路径…").on_click(cx.listener(|this,_,_,cx|{this.tool_menu=false;this.pick("tool",cx);cx.notify();})))))
                        .with_priority(3)))))
    }
    fn environment_editor(&self, cx: &Context<Self>) -> impl IntoElement {
        div()
            .flex()
            .flex_col()
            .gap_2()
            .child("环境变量 · 每行一项，值无需加引号")
            .when(!self.environment_rows.is_empty(), |el| {
                el.child(
                    div()
                        .flex()
                        .gap_2()
                        .child(div().w(px(260.)).child("变量名"))
                        .child(div().flex_1().child("值")),
                )
            })
            .children(
                self.environment_rows
                    .iter()
                    .enumerate()
                    .map(|(index, (key, value))| {
                        div()
                            .flex()
                            .gap_2()
                            .items_center()
                            .child(div().w(px(260.)).child(key.clone()))
                            .child(div().flex_1().min_w_0().child(value.clone()))
                            .child(self.button(format!("env-delete-{index}"), "删除").on_click(
                                cx.listener(move |this, _, _, cx| {
                                    this.environment_rows.remove(index);
                                    cx.notify();
                                }),
                            ))
                    }),
            )
            .child(
                self.button("env-add", "＋ 添加环境变量")
                    .on_click(cx.listener(|this, _, _, cx| {
                        this.environment_rows.push((
                            cx.new(|cx| TextInput::new("", cx)),
                            cx.new(|cx| TextInput::new("", cx)),
                        ));
                        cx.notify();
                    })),
            )
    }
    fn row(&self, key: &'static str, label: &str, cx: &Context<Self>) -> impl IntoElement {
        div()
            .flex()
            .flex_col()
            .gap_1()
            .child(div().text_sm().child(label.to_owned()))
            .child(
                div()
                    .flex()
                    .gap_2()
                    .items_center()
                    .child(
                        div()
                            .flex_1()
                            .min_w_0()
                            .bg(rgb(0xffffff))
                            .rounded(px(14.))
                            .child(self.fields[key].clone()),
                    )
                    .when(
                        matches!(
                            key,
                            "script"
                                | "tool"
                                | "umu"
                                | "prefix"
                                | "exe"
                                | "cwd"
                                | "pre"
                                | "post"
                                | "mangohud_config"
                        ),
                        |el| {
                            el.child(
                                self.button(format!("pick-{key}"), "选择…").on_click(
                                    cx.listener(move |this, _, _, cx| this.pick(key, cx)),
                                ),
                            )
                        },
                    ),
            )
    }
}
impl Render for LaunchEditor {
    fn render(&mut self, _: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let profiles = self.store.for_game(&self.game);
        div().font_family(super::system_font::family()).size_full().bg(rgb(if self.light{0xf5f7fb}else{0x0c1420})).text_color(rgb(if self.light{0x182638}else{0xe5edf8})).p_5().child(div().id("launch-settings-scroll").size_full().overflow_y_scroll().flex().flex_col().gap_3()
            .child(div().text_xl().child("启动设置"))
            .child(div().flex().flex_wrap().gap_2().children(profiles.into_iter().map(|p|self.button(p.id.clone(),p.name.clone()).on_click(cx.listener(move|this,_,_,cx|{this.import=None;this.load(p.clone(),cx)})))))
            .child(div().flex().gap_2().child(self.button("new","新建").on_click(cx.listener(|this,_,_,cx|{this.import=None;this.load(LaunchProfile::script(&this.game),cx)})))
                .child(self.button("duplicate","复制").on_click(cx.listener(|this,_,_,cx|{if let Ok(mut p)=this.draft(cx){p.id=uuid_string();p.name.push_str(" 副本");this.load(p,cx)}})))
                .child(self.button("delete","删除").on_click(cx.listener(|this,_,_,cx|{let result=(||->anyhow::Result<()>{this.store=ProfileStore::load()?;this.store.remove(&this.profile.id);this.store.save()})();if let Err(e)=result{this.message=e.to_string();return;}let p=this.store.default_for(&this.game).cloned().unwrap_or_else(||LaunchProfile::script(&this.game));this.load(p,cx)})))
                .child(self.button("set-default","设为默认").on_click(cx.listener(|this,_,_,cx|{if !this.save(cx){return;}
                    if this.store.profiles.iter().any(|p|p.id==this.profile.id){this.store.defaults.insert(this.game.clone(),this.profile.id.clone());if let Err(e)=this.store.save(){this.message=e.to_string();}}cx.notify();})))
                .child(self.button("import","从 Lutris 导入…").on_click(cx.listener(|this,_,_,cx|{this.lutris_open= !this.lutris_open;if this.lutris_open {this.lutris_entries=discover_lutris();}cx.notify();}))))
            .when(self.lutris_open, |el| el.child(self.lutris_list(cx)))
            .child(self.row("name","方案名称",cx))
            .child(div().flex().gap_2().child(self.button("script-mode",if !self.compatibility{"● 脚本启动"}else{"○ 脚本启动"}).on_click(cx.listener(|this,_,_,cx|{this.compatibility=false;cx.notify()})))
                .child(self.button("compat-mode",if self.compatibility{"● 兼容层启动"}else{"○ 兼容层启动"}).on_click(cx.listener(|this,_,_,cx|{this.compatibility=true;cx.notify()}))))
            .when(!self.compatibility,|el|el.child(self.row("script","可执行脚本（需 #!，其他启动配置由脚本负责）",cx)))
            .when(self.compatibility,|el|el.child(div().flex().flex_col().gap_3()
                .child(self.compatibility_selectors(cx))
                .children(FIELDS.iter().filter(|(key,_)|["tool","prefix","exe","args","cwd"].contains(key)||(self.proton&&*key=="umu")).map(|(key,label)|self.row(key,label,cx)))
                .when(self.proton && self.value("umu",cx).is_empty() && discover_umu().is_none(), |el| el.child(div().text_sm().child("未检测到 umu-run，请安装或手动选择；不会自动下载。")))
                .child(self.button("advanced",if self.advanced{"收起显示／性能与高级设置"}else{"展开显示／性能与高级设置"}).on_click(cx.listener(|this,_,_,cx|{this.advanced= !this.advanced;cx.notify()})))
                .when(self.advanced,|el|el.child(div().flex().flex_col().gap_3()
                    .child("性能选项默认遵循工具；不安装组件。同步机制请使用当前兼容工具支持的环境变量。")
                    .child(div().flex().gap_2().child(self.button("gamemode",if self.gamemode{"✓ GameMode"}else{"GameMode"}).on_click(cx.listener(|this,_,_,cx|{this.gamemode= !this.gamemode;cx.notify()})))
                        .child(self.button("mangohud",if self.mangohud{"✓ MangoHud 已启用"}else{"○ MangoHud 未启用"}).on_click(cx.listener(|this,_,_,cx|{this.mangohud= !this.mangohud;cx.notify()}))))
                     .when(self.mangohud, |el| el.child(self.row("mangohud_config", "MangoHud 配置文件（留空使用默认配置）", cx))
                         .child(div().text_sm().child(if self.proton {"通过 Vulkan 图层启用；需要系统／umu 运行环境可用的 MangoHud，不注入宿主 LD_PRELOAD。"} else {"使用系统 mangohud 启动；不自动安装组件。"})))
                    .child(self.environment_editor(cx))
                     .children(FIELDS.iter().filter(|(key,_)|["dpi","wrapper","gamescope","dll","gameid","pre","post"].contains(key)).map(|(key,label)|self.row(key,label,cx)))
                    .child(self.button("wait",if self.wait{"✓ 等待启动前脚本结束后再启动游戏"}else{"○ 不等待启动前脚本，随后启动游戏"}).on_click(cx.listener(|this,_,_,cx|{this.wait= !this.wait;cx.notify()})))
                    .child(div().text_xs().child("DPI 启动时写入所选 Prefix，共享此 Prefix 的程序也会受影响；留空保持原值，不自动恢复。"))
                    .child("保存方案不创建 Prefix；首次启动由 Wine／umu 初始化新路径。共享 Prefix 可能影响其他程序；umu 首次运行可能下载运行环境。")))))
            .child(div().text_sm().child(self.message.clone()))
            .child(div().flex().gap_3().child(self.button("save","保存方案").on_click(cx.listener(|this,_,window,cx|{if this.save(cx){window.remove_window();}})))
                .child(self.button("create-shortcuts","创建快捷方式…").on_click(cx.listener(|this,_,_,cx|this.shortcuts(cx))))))
    }
}
fn uuid_string() -> String {
    LaunchProfile::script("").id
}
struct ShortcutDialog {
    game: String,
    data: PathBuf,
    light: bool,
    profiles: Vec<LaunchProfile>,
    selected: Option<String>,
    menu_open: bool,
    menu: bool,
    desktop: bool,
    locations: shortcut::Locations,
    message: String,
}
impl ShortcutDialog {
    fn spec(&self) -> anyhow::Result<shortcut::Shortcut> {
        let profile = match &self.selected {
            None => None,
            Some(id) => Some(
                self.profiles
                    .iter()
                    .find(|p| &p.id == id)
                    .cloned()
                    .context("方案已删除")?,
            ),
        };
        Ok(shortcut::Shortcut {
            game: self.game.clone(),
            profile,
            data: self.data.clone(),
            executable: std::env::current_exe()?,
        })
    }
    fn create(&mut self, cx: &mut Context<Self>) {
        let result = (|| -> anyhow::Result<String> {
            let store = ProfileStore::load()?;
            let request = headless::Request {
                game: self.game.clone(),
                profile: self.selected.clone(),
                data: self.data.clone(),
            };
            let profile = request.resolve(&store)?;
            build_snapshot(&profile)?;
            let mut spec = self.spec()?;
            if self.selected.is_some() {
                spec.profile = Some(profile);
            }
            let icon = artwork::icon_bytes(&self.game).context("缺少游戏图标")?;
            let results = spec.create(&self.locations, self.menu, self.desktop, icon)?;
            Ok(results
                .into_iter()
                .map(|(path, result)| match result {
                    Ok(()) => format!("已创建／更新：{}", path.display()),
                    Err(e) => format!("创建失败：{}\n{e}", path.display()),
                })
                .collect::<Vec<_>>()
                .join("\n"))
        })();
        self.message = result.unwrap_or_else(|e| e.to_string());
        cx.notify();
    }
    fn button(
        &self,
        id: impl Into<gpui::ElementId>,
        label: impl Into<gpui::SharedString>,
    ) -> gpui::Stateful<gpui::Div> {
        div()
            .id(id)
            .px_4()
            .py_2()
            .rounded(px(18.))
            .bg(rgb(if self.light { 0xe4edf7 } else { 0x25364f }))
            .cursor_pointer()
            .child(label.into())
    }
}
impl Render for ShortcutDialog {
    fn render(&mut self, _: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let label = self
            .selected
            .as_ref()
            .and_then(|id| self.profiles.iter().find(|p| &p.id == id))
            .map(|p| format!("固定方案：{} ▾", p.name))
            .unwrap_or_else(|| "始终使用默认方案 ▾".into());
        let preview = self.spec().ok();
        let filename = preview
            .as_ref()
            .and_then(|s| s.filename().ok())
            .unwrap_or_default();
        let muted = rgb(if self.light { 0x52647b } else { 0x9aabba });
        div().font_family(super::system_font::family()).size_full().p_5().bg(rgb(if self.light {0xf5f7fb} else {0x0c1420})).text_color(rgb(if self.light {0x182638} else {0xe5edf7})).child(
            div().id("shortcut-scroll").size_full().overflow_y_scroll().flex().flex_col().gap_4()
            .child(div().text_xl().child("创建游戏快捷方式"))
            .child(div().text_sm().text_color(muted).child("仅使用已保存方案；点击快捷方式不会打开管理器窗口或托盘。"))
            .child(self.button("shortcut-binding", label).on_click(cx.listener(|this,_,_,cx| {this.menu_open = !this.menu_open; cx.notify();})))
            .when(self.menu_open, |el| el.child(div().p_2().rounded(px(20.)).bg(rgb(if self.light {0xffffff} else {0x162234})).flex().flex_col().gap_2()
                .child(self.button("shortcut-default", "始终使用默认方案").on_click(cx.listener(|this,_,_,cx|{this.selected=None;this.menu_open=false;cx.notify();})))
                .children(self.profiles.iter().cloned().map(|p| self.button(gpui::ElementId::Name(p.id.clone().into()), format!("固定方案：{}", p.name)).on_click(cx.listener(move|this,_,_,cx|{this.selected=Some(p.id.clone());this.menu_open=false;cx.notify();}))))))
            .child(div().text_sm().child(format!("名称：{}", preview.as_ref().map(|s|s.name()).unwrap_or_default())))
            .child(self.button("shortcut-app-menu", if self.menu {"✓ 应用菜单"} else {"○ 应用菜单"}).on_click(cx.listener(|this,_,_,cx|{this.menu= !this.menu;cx.notify();})))
            .child(div().text_xs().text_color(muted).child(self.locations.applications.join(&filename).display().to_string()))
            .when(self.locations.desktop.is_some(), |el| el.child(self.button("shortcut-desktop", if self.desktop {"✓ 同时添加到桌面"} else {"○ 同时添加到桌面"}).on_click(cx.listener(|this,_,_,cx|{this.desktop= !this.desktop;cx.notify();})))
                .child(div().text_xs().text_color(muted).child(self.locations.desktop.as_ref().unwrap().join(&filename).display().to_string())))
            .when(self.locations.desktop.is_none(), |el| el.child(div().text_sm().text_color(muted).child("桌面选项不可用：未配置桌面目录或目录不存在。")))
            .child(div().text_xs().text_color(muted).child("成功提交启动和发生失败时发送通知。部分桌面需右键选择“允许启动”。移动程序后请重新创建快捷方式。"))
            .child(div().text_sm().child(self.message.clone()))
            .child(self.button("shortcut-create", "创建／更新快捷方式").on_click(cx.listener(|this,_,_,cx|this.create(cx))))
        )
    }
}
