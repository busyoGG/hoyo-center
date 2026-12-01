use super::*;
fn view() -> Updater {
    Updater {
        root: PathBuf::new(),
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
fn technical_output_is_not_part_of_display_event() {
    let event: Event = serde_json::from_str(r#"{"type":"result","ok":false,"message":"Error: getBuild -202","user_message":"请检查网络后重试。"}"#).unwrap();
    assert_eq!(event.user_message.as_deref(), Some("请检查网络后重试。"));
}
