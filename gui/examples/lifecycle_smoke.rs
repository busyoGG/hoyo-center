// Real Linux GPUI lifecycle regression: closing the last window must not quit.
use gpui::{prelude::*, *};
struct View;
impl Render for View {
    fn render(&mut self, _: &mut Window, _: &mut Context<Self>) -> impl IntoElement {
        div().child("生命周期离线验证 · 自动关闭")
    }
}
fn main() {
    Application::new().run(|cx: &mut App| {
        let window = cx
            .open_window(
                WindowOptions {
                    app_id: Some("hoyo-updater-smoke".into()),
                    ..Default::default()
                },
                |_, cx| cx.new(|_| View),
            )
            .unwrap();
        cx.spawn(async move |cx| {
            Timer::after(std::time::Duration::from_millis(700)).await;
            window.update(cx, |_, w, _| w.remove_window()).unwrap();
            Timer::after(std::time::Duration::from_millis(700)).await;
            cx.update(|cx| assert!(cx.windows().is_empty())).unwrap();
            let second = cx
                .open_window(
                    WindowOptions {
                        app_id: Some("hoyo-updater-smoke".into()),
                        ..Default::default()
                    },
                    |_, cx| cx.new(|_| View),
                )
                .unwrap();
            Timer::after(std::time::Duration::from_millis(700)).await;
            second.update(cx, |_, w, _| w.remove_window()).unwrap();
            cx.update(|cx| {
                eprintln!("LIFECYCLE_OK: last window closed, event loop survived, window reopened");
                cx.quit()
            })
            .unwrap();
        })
        .detach();
    });
}
