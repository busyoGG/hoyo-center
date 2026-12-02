use super::*;
use gpui::{FrameSnapshot, PathBuilder, canvas, point};
use std::{cell::RefCell, rc::Rc};

#[derive(Default)]
pub struct Appearance {
    pub menu_open: bool,
    pub frame: Rc<RefCell<Option<FrameSnapshot>>>,
    pub transition: Option<(Instant, FrameSnapshot)>,
}

pub fn icon(light: bool, color: u32) -> impl IntoElement {
    canvas(
        |_, _, _| (),
        move |bounds, _, window, _| {
            let p = |x: f32, y: f32| bounds.origin + point(px(x), px(y));
            if light {
                let mut circle = PathBuilder::stroke(px(1.7));
                for i in 0..=40 {
                    let a = i as f32 / 40. * std::f32::consts::TAU;
                    let q = p(12. + 4.5 * a.cos(), 12. + 4.5 * a.sin());
                    if i == 0 {
                        circle.move_to(q);
                    } else {
                        circle.line_to(q);
                    }
                }
                if let Ok(path) = circle.build() {
                    window.paint_path(path, rgb(color));
                }
                let mut rays = PathBuilder::stroke(px(1.7));
                for i in 0..8 {
                    let a = i as f32 / 8. * std::f32::consts::TAU;
                    rays.move_to(p(12. + 7.5 * a.cos(), 12. + 7.5 * a.sin()));
                    rays.line_to(p(12. + 10. * a.cos(), 12. + 10. * a.sin()));
                }
                if let Ok(path) = rays.build() {
                    window.paint_path(path, rgb(color));
                }
            } else {
                let mut moon = PathBuilder::fill();
                // Two intersecting circles share exact tips; center the visible
                // crescent bounds in the same 24px box as the sun.
                let half_chord = (81_f32 - 8.).sqrt() / 2_f32.sqrt();
                let upper = (14. - half_chord, 10. - half_chord);
                let lower = (14. + half_chord, 10. + half_chord);
                let start = (upper.1 - 12.).atan2(upper.0 - 12.);
                let end = (lower.1 - 12.).atan2(lower.0 - 12.) - std::f32::consts::TAU;
                let inset_start = (lower.1 - 8.).atan2(lower.0 - 16.);
                let inset_end = (upper.1 - 8.).atan2(upper.0 - 16.) + std::f32::consts::TAU;
                let dx = 12. - (3. + lower.0) / 2.;
                let dy = 12. - (upper.1 + 21.) / 2.;
                for i in 0..=96 {
                    let a = start + (end - start) * i as f32 / 96.;
                    let q = p(12. + 9. * a.cos() + dx, 12. + 9. * a.sin() + dy);
                    if i == 0 {
                        moon.move_to(q);
                    } else {
                        moon.line_to(q);
                    }
                }
                for i in 0..=64 {
                    let a = inset_start + (inset_end - inset_start) * i as f32 / 64.;
                    moon.line_to(p(16. + 9. * a.cos() + dx, 8. + 9. * a.sin() + dy));
                }
                moon.close();
                if let Ok(path) = moon.build() {
                    window.paint_path(path, rgb(color));
                }
            }
        },
    )
    .size(px(24.))
    .flex_shrink_0()
}

// Use a real circle path: the shared rounded-quad shader uses superellipses.
fn circle_background(color: u32) -> impl IntoElement {
    canvas(
        |_, _, _| (),
        move |bounds, _, window, _| {
            let center = bounds.center();
            let radius = f32::from(bounds.size.width.min(bounds.size.height)) / 2.;
            let mut path = PathBuilder::fill();
            for i in 0..=96 {
                let angle = i as f32 / 96. * std::f32::consts::TAU;
                let p = center + point(px(radius * angle.cos()), px(radius * angle.sin()));
                if i == 0 {
                    path.move_to(p);
                } else {
                    path.line_to(p);
                }
            }
            path.close();
            if let Ok(path) = path.build() {
                window.paint_path(path, rgb(color));
            }
        },
    )
    .absolute()
    .top_0()
    .left_0()
    .size_full()
}

impl Updater {
    pub fn change_appearance(
        &mut self,
        mode: theme::Mode,
        window: &mut Window,
        cx: &mut Context<Self>,
    ) {
        let was_light = self.theme.is_light();
        if self.theme.select(mode).is_err() {
            self.status = "无法保存外观设置，请检查配置目录权限。".into();
        } else if was_light != self.theme.is_light() {
            self.begin_appearance_transition(window);
        }
        self.appearance.menu_open = false;
        cx.notify();
    }
    pub fn begin_appearance_transition(&mut self, _window: &mut Window) {
        self.appearance.transition = self
            .appearance
            .frame
            .borrow()
            .clone()
            .map(|frame| (Instant::now(), frame));
    }
    pub fn appearance_control(&self, cx: &Context<Self>) -> impl IntoElement {
        let light = self.theme.is_light();
        let auto = self.theme.mode == theme::Mode::Auto;
        div()
            .relative()
            .w(px(40.))
            .child(
                div()
                    .id("appearance-menu-toggle")
                    .relative()
                    .size(px(40.))
                    .flex()
                    .items_center()
                    .justify_center()
                    .cursor_pointer()
                    .hover(|style| style.opacity(0.8))
                    .child(circle_background(if light { 0xffffff } else { 0x30405a }))
                    .child(
                        div()
                            .size(px(24.))
                            .relative()
                            .child(icon(light, self.theme.color(0xe5edf7))),
                    )
                    .when(auto, |el| {
                        el.child(
                            div()
                                .absolute()
                                .right(px(-1.))
                                .top(px(-1.))
                                .size(px(16.))
                                .flex()
                                .items_center()
                                .justify_center()
                                .text_size(px(10.))
                                .line_height(px(16.))
                                .font_weight(gpui::FontWeight::BOLD)
                                .text_color(self.color(0xe5edf7))
                                .child(circle_background(self.theme.color(0x22374a)))
                                .child(div().relative().child("A")),
                        )
                    })
                    .on_click(cx.listener(|this, _, _, cx| {
                        this.appearance.menu_open = !this.appearance.menu_open;
                        cx.notify();
                    })),
            )
            .when(self.appearance.menu_open, |el| {
                el.child(
                    gpui::deferred(
                        div()
                            .id("appearance-popup")
                            .absolute()
                            .bottom(px(48.))
                            .left_0()
                            .w(px(180.))
                            .p_2()
                            .bg(self.color(0x162234))
                            .border_1()
                            .border_color(self.color(0x263243))
                            .rounded(px(20.))
                            .shadow_lg()
                            .on_mouse_down_out(cx.listener(|this, _, _, cx| {
                                this.appearance.menu_open = false;
                                cx.notify();
                            }))
                            .children(
                                [
                                    (theme::Mode::Light, "浅色"),
                                    (theme::Mode::Dark, "深色"),
                                    (theme::Mode::Auto, "自动"),
                                ]
                                .into_iter()
                                .enumerate()
                                .map(|(i, (mode, label))| {
                                    div()
                                        .id(("appearance-option", i))
                                        .p_3()
                                        .rounded(px(14.))
                                        .flex()
                                        .items_center()
                                        .gap_3()
                                        .cursor_pointer()
                                        .when(self.theme.mode == mode, |el| {
                                            el.bg(self.color(0x22374a))
                                        })
                                        .hover(|style| style.bg(self.color(0x263243)))
                                        .child(icon(
                                            if mode == theme::Mode::Auto {
                                                light
                                            } else {
                                                mode == theme::Mode::Light
                                            },
                                            self.theme.color(0xe5edf7),
                                        ))
                                        .when(mode == theme::Mode::Auto, |el| {
                                            el.child(div().text_xs().child("A"))
                                        })
                                        .child(label)
                                        .on_click(cx.listener(move |this, _, window, cx| {
                                            this.change_appearance(mode, window, cx)
                                        }))
                                }),
                            ),
                    )
                    .with_priority(2),
                )
            })
    }
    pub fn appearance_overlay(&mut self) -> impl IntoElement {
        let frame_store = self.appearance.frame.clone();
        let menu_open = self.appearance.menu_open;
        let transition = self.appearance.transition.clone();
        if transition
            .as_ref()
            .is_some_and(|(start, _)| start.elapsed().as_secs_f32() >= 0.55)
        {
            self.appearance.transition = None;
        }
        canvas(
            |_, _, _| (),
            move |bounds, _, window, _| {
                // Capture the new frame before replaying old pixels; no desktop screenshot.
                if !menu_open {
                    *frame_store.borrow_mut() = Some(window.snapshot_frame());
                }
                let Some((start, previous)) = transition else {
                    return;
                };
                let t = (start.elapsed().as_secs_f32() / 0.55).min(1.);
                if t >= 1. {
                    return;
                }
                let w = f32::from(bounds.size.width);
                let h = f32::from(bounds.size.height);
                let origin = (40., h - 40.);
                let radius = ((w - origin.0)
                    .hypot(origin.1)
                    .max((w - origin.0).hypot(h - origin.1)))
                    * (1. - (1. - t).powi(3));
                // Horizontal clipped strips preserve the complete old UI outside the
                // expanding circle, revealing actual new-theme controls underneath.
                let step = 3.;
                let mut y = 0.;
                while y < h {
                    let dy = (y + step / 2. - origin.1).abs();
                    let dx = (radius * radius - dy * dy).max(0.).sqrt();
                    let segments = if dy >= radius {
                        [(0., w), (0., 0.)]
                    } else {
                        [(0., (origin.0 - dx).max(0.)), ((origin.0 + dx).min(w), w)]
                    };
                    for (left, right) in segments {
                        if right > left {
                            window.paint_frame_snapshot(
                                &previous,
                                Bounds::new(
                                    bounds.origin + point(px(left), px(y)),
                                    size(px(right - left), px(step.min(h - y))),
                                ),
                            );
                        }
                    }
                    y += step;
                }
                window.request_animation_frame();
            },
        )
        .absolute()
        .top_0()
        .left_0()
        .size_full()
    }
}
