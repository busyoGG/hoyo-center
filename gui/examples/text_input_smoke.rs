// Reproduce focus-reset IME events without touching user configuration.
#[path = "../src/system_font.rs"]
mod system_font;
mod input {
    include!("../src/text_input.rs");
    pub fn check(window: &mut Window, cx: &mut App) {
        let input = cx.new(|cx| TextInput::new("/tmp/新 Prefix", cx));
        bind(cx);
        let other = cx.new(|cx| TextInput::new("other", cx));
        other.update(cx, |input, cx| input.set("another field", cx));
        window.focus(&input.read(cx).focus_handle);
        input.update(cx, |input, cx| input.select_all(&SelectAll, window, cx));
        window.focus(&other.read(cx).focus_handle);
        input.update(cx, |input, cx| {
            input.replace_and_mark_text_in_range(None, "", None, window, cx);
        });
        window.focus(&input.read(cx).focus_handle);
        input.update(cx, |input, cx| {
            input.replace_and_mark_text_in_range(None, "", None, window, cx);
            assert_eq!(input.value(), "/tmp/新 Prefix");
            assert_eq!(input.selected_range, 0..input.content.len());
            input.replace_and_mark_text_in_range(None, "拼音", None, window, cx);
            assert_eq!(input.value(), "拼音");
            input.replace_and_mark_text_in_range(None, "", None, window, cx);
            assert_eq!(input.value(), "");
        });
    }
}
use gpui::{prelude::*, *};
struct View;
impl Render for View {
    fn render(&mut self, _: &mut Window, _: &mut Context<Self>) -> impl IntoElement {
        div().child("Text input regression")
    }
}
fn main() {
    Application::new().run(|cx: &mut App| {
        cx.open_window(WindowOptions::default(), |window, cx| {
            input::check(window, cx);
            eprintln!(
                "INPUT_OK: focus reset preserves selection and text; composition clears normally"
            );
            cx.new(|_| View)
        })
        .unwrap();
        cx.spawn(async move |cx| {
            Timer::after(std::time::Duration::from_millis(200)).await;
            cx.update(|cx| cx.quit()).unwrap();
        })
        .detach();
    });
}
