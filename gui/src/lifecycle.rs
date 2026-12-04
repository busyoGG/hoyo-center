use super::*;
use gpui::{Entity, WindowHandle};
use hoyo_center_core::desktop::{Action, Desktop, Instance};
pub fn run() {
    let root = std::env::args_os()
        .nth(1)
        .map(PathBuf::from)
        .or_else(|| {
            std::env::current_exe()
                .ok()
                .and_then(|p| p.parent().map(PathBuf::from))
        })
        .expect("无法定位应用数据目录");
    let root = std::fs::canonicalize(root).expect("应用数据目录不存在");
    let (actions, receiver) = mpsc::channel();
    let Some(instance) = Instance::acquire(&root, actions.clone()).expect("无法连接应用实例")
    else {
        return;
    };
    let engine = Arc::new(hoyo_center_core::Engine::open(root.clone()).expect("无法读取应用配置"));
    let runtime = tokio::runtime::Runtime::new().expect("无法启动 Rust 任务服务");
    let desktop = Desktop {
        actions,
        status: Arc::new(Mutex::new("Hoyo Center · 空闲".into())),
    };
    runtime.spawn(desktop.clone().run());
    SERVICES
        .set(Services {
            runtime,
            engine,
            desktop,
        })
        .ok()
        .expect("服务重复初始化");
    Application::new().run(move |cx: &mut App| {
        let _ = super::system_font::family();
        super::text_input::bind(cx);
        let _instance = instance;
        let mut view: Option<Entity<Updater>> = None;
        let mut window: Option<WindowHandle<Updater>> = None;
        open(&root, &mut view, &mut window, cx, None);
        cx.spawn(async move |cx| {
            let _instance = _instance;
            let mut exiting = false;
            let mut launch_tick = 0u32;
            loop {
                gpui::Timer::after(Duration::from_millis(100)).await;
                if exiting && !SERVICES.get().unwrap().engine.writing() {
                    let _ = cx.update(|cx| cx.quit());
                    break;
                }
                while let Ok(action) = receiver.try_recv() {
                    let _ = cx.update(|cx| match action {
                        Action::Open(code) => open(&root, &mut view, &mut window, cx, code),
                        Action::Exit => {
                            if SERVICES.get().unwrap().engine.writing() {
                                open(&root, &mut view, &mut window, cx, None);
                                if let Some(v) = &view {
                                    v.update(cx, |this, cx| {
                                        this.exit_confirming = true;
                                        cx.notify()
                                    });
                                }
                            } else {
                                cx.quit();
                            }
                        }
                    });
                }
                launch_tick += 1;
                if let Some(v) = &view {
                    if launch_tick.is_multiple_of(10) {
                        let _ = v.update(cx, |this, cx| this.launch_poll(cx));
                    }
                    let should_exit = cx.update(|cx| v.read(cx).exit_requested).unwrap_or(false);
                    if should_exit && !exiting {
                        exiting = true;
                        SERVICES.get().unwrap().engine.cancel();
                    }
                }
            }
        })
        .detach();
    });
}
fn open(
    root: &std::path::Path,
    view: &mut Option<Entity<Updater>>,
    handle: &mut Option<WindowHandle<Updater>>,
    cx: &mut App,
    code: Option<String>,
) {
    if let Some(v) = view.as_ref()
        && let Some(code) = &code
    {
        v.update(cx, |this, cx| {
            if let Some(i) = this.games.iter().position(|g| &g.code == code) {
                this.select_game(i);
                cx.notify();
            }
        });
    }
    if let Some(w) = handle
        && w.update(cx, |_, window, _| window.activate_window())
            .is_ok()
    {
        cx.activate(true);
        return;
    }
    let existing = view.clone();
    let result = cx.open_window(
        WindowOptions {
            app_id: Some("hoyo-center".into()),
            focus: true,
            window_bounds: Some(WindowBounds::Windowed(Bounds::centered(
                None,
                size(px(1120.), px(800.)),
                cx,
            ))),
            window_min_size: Some(size(px(1000.), px(740.))),
            titlebar: Some(gpui::TitlebarOptions {
                title: Some("Hoyo Center".into()),
                ..Default::default()
            }),
            ..Default::default()
        },
        |window, cx| {
            let v = existing.unwrap_or_else(|| {
                cx.new(|cx| {
                    let mut v = Updater {
                        account: super::account_ui::AccountUi::default(),
                        launch: super::launch_ui::LaunchUi::default(),
                        root: root.into(),
                        exit_confirming: false,
                        exit_requested: false,
                        theme: theme::Theme::load(window.appearance()),
                        appearance: appearance::Appearance::default(),
                        games: vec![],
                        selected: 0,
                        page_key: String::new(),
                        pages: HashMap::from([(String::new(), PageState::default())]),
                    };
                    v.start(Operation::List, cx);
                    v
                })
            });
            v.update(cx, |this, cx| {
                this.theme.observe(window.appearance());
                cx.observe_window_appearance(window, |this: &mut Updater, window, cx| {
                    let was_light = this.theme.is_light();
                    this.theme.observe(window.appearance());
                    if this.theme.mode == theme::Mode::Auto {
                        if was_light != this.theme.is_light() {
                            this.begin_appearance_transition(window);
                        }
                        cx.notify();
                    }
                })
                .detach()
            });
            *view = Some(v.clone());
            v
        },
    );
    match result {
        Ok(w) => {
            let _ = w.update(cx, |_, window, _| window.activate_window());
            *handle = Some(w);
        }
        Err(e) => eprintln!("无法打开窗口: {e}"),
    };
    cx.activate(true);
}
