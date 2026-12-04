use super::*;
fn view() -> Updater {
    Updater {
        account: account_ui::AccountUi::default(),
        launch: launch_ui::LaunchUi::default(),
        root: PathBuf::new(),
        exit_confirming: false,
        exit_requested: false,
        theme: theme::Theme::default(),
        appearance: appearance::Appearance::default(),
        games: vec![],
        selected: 0,
        page_key: String::new(),
        pages: HashMap::from([(String::new(), PageState::default())]),
    }
}
fn available(value: bool) -> Availability {
    Availability {
        available: value,
        version: Some("3.4.0".into()),
        title: String::new(),
        reason: String::new(),
        cache_complete: None,
    }
}
#[test]
fn download_modes_are_independent_and_unknown_is_disabled() {
    let mut view = view();
    assert!(!view.can_start(Operation::Check));
    assert!(!view.can_start(Operation::Precheck));
    view.release = Some(available(false));
    view.predownload = Some(available(true));
    assert!(!view.can_start(Operation::Check));
    assert!(!view.can_start(Operation::Apply));
    assert!(view.can_start(Operation::Precheck));
    assert!(view.can_start(Operation::Predownload));
    view.busy = true;
    assert!(!view.can_start(Operation::Precheck));
    assert!(!view.can_start(Operation::Predownload));
}
#[test]
fn confirmation_text_tracks_exact_release_cache_state() {
    let mut v = view();
    v.release = Some(available(true));
    for (cached, expected) in [
        (Some(true), "确认从缓存安装"),
        (Some(false), "确认下载并安装"),
        (None, "确认安装（缓存待核对）"),
    ] {
        v.release.as_mut().unwrap().cache_complete = cached;
        assert_eq!(v.update_confirm_label(), expected);
    }
}
#[test]
fn technical_output_is_not_part_of_display_event() {
    let event: Event = serde_json::from_str(r#"{"type":"result","ok":false,"message":"Error: getBuild -202","user_message":"请检查网络后重试。"}"#).unwrap();
    assert_eq!(event.user_message.as_deref(), Some("请检查网络后重试。"));
}
