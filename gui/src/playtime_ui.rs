use super::*;
use gpui::IntoElement;
use hoyo_center_core::launch::playtime::{self as history, History, Summary};
use std::sync::mpsc;

#[derive(Default)]
pub struct PlaytimeUi {
    pub totals: HashMap<String, i64>,
    pub errors: HashMap<String, String>,
    pub show: bool,
    calendars: HashMap<String, gpui::Entity<Calendar>>,
    pub inbox: Option<mpsc::Receiver<(String, Result<Summary, String>)>>,
}
impl Updater {
    pub fn playtime_poll(&mut self, cx: &mut Context<Self>) {
        if let Some(rx) = &self.launch.playtime.inbox
            && let Ok((game, result)) = rx.try_recv()
        {
            self.launch.playtime.inbox = None;
            match result {
                Ok(s) => {
                    self.launch.playtime.totals.insert(game.clone(), s.total_ms);
                    self.launch.playtime.errors.remove(&game);
                }
                Err(e) => {
                    self.launch.playtime.errors.insert(game, e);
                }
            }
            cx.notify();
        }
        if self.launch.playtime.inbox.is_none() {
            let (tx, rx) = mpsc::channel();
            self.launch.playtime.inbox = Some(rx);
            let game = self.page_key.clone();
            SERVICES.get().unwrap().runtime.spawn_blocking(move || {
                let r = History::default().summary(&game).map_err(|e| e.to_string());
                let _ = tx.send((game, r));
            });
        }
    }
    pub fn playtime_open(&mut self, cx: &mut Context<Self>) {
        let game = self.page_key.clone();
        self.launch.playtime.show = true;
        if self.launch.playtime.calendars.contains_key(&game) {
            cx.notify();
            return;
        }
        let name = self
            .games
            .iter()
            .find(|g| g.code == game)
            .map(|g| g.name.clone())
            .unwrap_or_else(|| game.clone());
        let light = self.theme.is_light();
        let owner = cx.entity().downgrade();
        let calendar = cx.new(|cx| Calendar::new(game.clone(), name, light, owner, cx));
        self.launch.playtime.calendars.insert(game, calendar);
        cx.notify();
    }
    pub fn playtime_panel(&self) -> impl IntoElement {
        div()
            .size_full()
            .min_h_0()
            .children(self.launch.playtime.calendars.get(&self.page_key).cloned())
    }
}
struct Calendar {
    game: String,
    name: String,
    light: bool,
    owner: gpui::WeakEntity<Updater>,
    month: String,
    selected: String,
    summary: Summary,
    error: String,
    inbox: Option<mpsc::Receiver<Result<Summary, String>>>,
}
impl Calendar {
    fn new(
        game: String,
        name: String,
        light: bool,
        owner: gpui::WeakEntity<Updater>,
        cx: &mut Context<Self>,
    ) -> Self {
        cx.spawn(async move |view, cx| {
            loop {
                gpui::Timer::after(Duration::from_secs(1)).await;
                if view
                    .update(cx, |v, cx| {
                        v.poll();
                        if let Some(owner) = v.owner.upgrade() {
                            v.light = owner.read(cx).theme.is_light();
                        }
                        cx.notify();
                    })
                    .is_err()
                {
                    break;
                }
            }
        })
        .detach();
        let mut view = Self {
            game,
            name,
            light,
            owner,
            month: history::month_start(history::today()).to_string(),
            selected: history::today().to_string(),
            summary: Summary::default(),
            error: String::new(),
            inbox: None,
        };
        view.poll();
        view
    }
    fn poll(&mut self) {
        if let Some(rx) = &self.inbox
            && let Ok(r) = rx.try_recv()
        {
            self.inbox = None;
            match r {
                Ok(s) => {
                    self.summary = s;
                    self.error.clear();
                }
                Err(e) => self.error = e,
            }
        }
        if self.inbox.is_none() {
            let (tx, rx) = mpsc::channel();
            self.inbox = Some(rx);
            let game = self.game.clone();
            SERVICES.get().unwrap().runtime.spawn_blocking(move || {
                let _ = tx.send(History::default().summary(&game).map_err(|e| e.to_string()));
            });
        }
    }
    fn c(&self, light: u32, dark: u32) -> u32 {
        if self.light { light } else { dark }
    }
    fn nav(&self, id: &'static str, text: &'static str) -> gpui::Stateful<gpui::Div> {
        div()
            .id(id)
            .px_3()
            .py_2()
            .rounded(px(12.))
            .bg(rgb(self.c(0xffffff, 0x223149)))
            .cursor_pointer()
            .child(text)
    }
    fn shift(&mut self, step: i32) {
        let d = self.month.parse().unwrap();
        self.month = history::shift_month(d, step).to_string();
        self.selected = self.month.clone();
    }
}
impl Render for Calendar {
    fn render(&mut self, _: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let month = self.month.parse().unwrap();
        let month_total = self
            .summary
            .days
            .iter()
            .filter(|(d, _)| d.starts_with(&history::month_key(month)))
            .map(|(_, ms)| *ms)
            .sum();
        let today = history::today();
        let grid = history::month_days(month);
        let days = grid
            .chunks(7)
            .enumerate()
            .map(|(week, dates)| {
                div()
                    .flex()
                    .gap_2()
                    .children(dates.iter().enumerate().map(|(column, date)| {
                        let mut cell = div()
                            .id(("day", week * 7 + column))
                            .flex_1()
                            .min_w_0()
                            .h(px(56.))
                            .p_1()
                            .rounded(px(14.))
                            .flex()
                            .flex_col()
                            .gap_1();
                        if let Some(date) = date {
                            let day = date.to_string();
                            let ms = *self.summary.days.get(&day).unwrap_or(&0);
                            let level = if ms == 0 {
                                0
                            } else if ms < 3_600_000 {
                                1
                            } else if ms < 10_800_000 {
                                2
                            } else if ms < 21_600_000 {
                                3
                            } else {
                                4
                            };
                            let palette = if self.light {
                                [0xffffff, 0xdaf3e9, 0xa5dec9, 0x70c5aa, 0x369b7d]
                            } else {
                                [0x172334, 0x1b3a39, 0x20564b, 0x27745c, 0x32916d]
                            };
                            let future = *date > today;
                            cell = cell
                                .bg(rgb(palette[level]))
                                .text_color(rgb(self.c(0x182638, 0xe5edf8)))
                                .when(day == self.selected, |el| {
                                    el.border_2().border_color(rgb(self.c(0x287861, 0x8de4c0)))
                                })
                                .when(future, |el| el.opacity(0.4))
                                .child(
                                    div()
                                        .text_sm()
                                        .child(history::day_number(*date).to_string()),
                                )
                                .child(div().text_xs().child(if ms > 0 {
                                    history::format_time(ms)
                                } else {
                                    String::new()
                                }));
                            if !future {
                                cell = cell.cursor_pointer().on_click(cx.listener(
                                    move |v, _, _, cx| {
                                        v.selected = day.clone();
                                        cx.notify();
                                    },
                                ));
                            }
                        }
                        cell
                    }))
            })
            .collect::<Vec<_>>();
        let day_total = *self.summary.days.get(&self.selected).unwrap_or(&0);
        let mut details = Vec::new();
        for r in &self.summary.records {
            let daily = r
                .segments
                .iter()
                .filter(|s| s.day == self.selected)
                .map(|s| s.duration_ms)
                .sum::<i64>();
            if daily == 0 {
                continue;
            }
            let status = if r.active {
                "运行中"
            } else {
                match r.status.as_str() {
                    "normal" => "正常结束",
                    "forced" => "强制停止",
                    "failed" => "异常退出",
                    _ => "记录不完整",
                }
            };
            let cross = r.segments.iter().any(|s| s.day != self.selected);
            details.push(
                div()
                    .p_3()
                    .rounded(px(16.))
                    .bg(rgb(self.c(0xffffff, 0x172334)))
                    .flex()
                    .flex_col()
                    .gap_1()
                    .child(div().text_sm().child(format!(
                        "{} · {}{}{}",
                        r.profile,
                        status,
                        if r.partial {
                            " · 仅统计受管时段／记录不完整"
                        } else {
                            ""
                        },
                        if cross { " · 跨日会话" } else { "" }
                    )))
                    .child(div().text_xs().child(format!(
                        "{} → {}",
                        history::date_label(
                            r.start,
                            r.segments.first().map_or(0, |s| s.offset_seconds)
                        ),
                        if r.active {
                            "运行中".into()
                        } else {
                            history::date_label(
                                r.end,
                                r.segments.last().map_or(0, |s| s.offset_seconds),
                            )
                        }
                    )))
                    .child(div().text_xs().child(format!(
                        "当日 {} · 本次有效时长 {}",
                        history::format_time(daily),
                        history::format_time(r.duration_ms)
                    ))),
            );
        }
        div()
            .size_full()
            .font_family(super::system_font::family())
            .min_h_0()
            .bg(rgb(self.c(0xf5f7fb, 0x0c1420)))
            .text_color(rgb(self.c(0x182638, 0xe5edf8)))
            .p(px(24.))
            .flex()
            .flex_col()
            .gap_2()
            .child(
                div()
                    .flex()
                    .items_center()
                    .gap_3()
                    .child(
                        self.nav("back-detail", "‹ 返回游戏详情")
                            .on_click(cx.listener(|this, _, _, cx| {
                                let _ = this.owner.update(cx, |owner, cx| {
                                    owner.launch.playtime.show = false;
                                    cx.notify();
                                });
                            })),
                    )
                    .child(div().text_xl().child(format!("{} · 游玩记录", self.name))),
            )
            .child(
                div()
                    .flex()
                    .gap_5()
                    .child(format!(
                        "累计 {}",
                        history::format_time(self.summary.total_ms)
                    ))
                    .child(format!("该月 {}", history::format_time(month_total))),
            )
            .child(
                div()
                    .flex()
                    .items_center()
                    .gap_3()
                    .child(
                        self.nav("previous", "‹ 上月")
                            .on_click(cx.listener(|v, _, _, cx| {
                                v.shift(-1);
                                cx.notify();
                            })),
                    )
                    .child(div().flex_1().child(history::month_label(month)))
                    .child(
                        self.nav("today", "回到本月")
                            .on_click(cx.listener(|v, _, _, cx| {
                                v.month = history::month_start(history::today()).to_string();
                                v.selected = history::today().to_string();
                                cx.notify();
                            })),
                    )
                    .child(
                        self.nav("next", "下月 ›")
                            .on_click(cx.listener(|v, _, _, cx| {
                                v.shift(1);
                                cx.notify();
                            })),
                    ),
            )
            .child(
                div().flex().gap_2().children(
                    ["一", "二", "三", "四", "五", "六", "日"]
                        .map(|d| div().flex_1().text_center().text_sm().child(d)),
                ),
            )
            .children(days)
            .child(
                div()
                    .text_xs()
                    .child("颜色深浅：无记录 · ＜1 小时 · 1–3 小时 · 3–6 小时 · ≥6 小时"),
            )
            .when(!self.error.is_empty(), |el| {
                el.child(
                    div()
                        .text_sm()
                        .text_color(rgb(0xe07762))
                        .child(format!("统计不可用：{}", self.error)),
                )
            })
            .child(div().text_sm().child(format!(
                "{} · {}",
                self.selected,
                if day_total == 0 {
                    "暂无游玩记录".into()
                } else {
                    history::format_time(day_total)
                }
            )))
            .child(
                div()
                    .id("history-details")
                    .flex_1()
                    .min_h_0()
                    .overflow_y_scroll()
                    .flex()
                    .flex_col()
                    .gap_2()
                    .children(details),
            )
            .child(
                div()
                    .text_xs()
                    .child("仅记录功能启用后由 Hoyo Center 启动的会话；不含休眠与前后脚本。"),
            )
    }
}
