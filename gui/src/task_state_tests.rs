use super::*;
fn view() -> Updater {
    Updater {
        root: PathBuf::new(),
        games: ["a", "b"]
            .iter()
            .map(|code| Game {
                code: code.to_string(),
                name: code.to_string(),
                version: None,
                error: None,
                dir: None,
                install_support: None,
            })
            .collect(),
        selected: 0,
        page_key: "a".into(),
        pages: HashMap::from([
            ("a".into(), PageState::default()),
            ("b".into(), PageState::default()),
        ]),
    }
}
fn available() -> Availability {
    Availability {
        available: true,
        version: Some("2.0".into()),
        title: String::new(),
        reason: String::new(),
    }
}
#[test]
fn navigation_and_callbacks_keep_background_task_on_original_game() {
    let mut view = view();
    view.busy = true;
    view.active = Some(Operation::Predownload);
    view.status = "a downloading".into();
    view.select_game(1);
    assert_eq!(view.page_key, "b");
    assert!(!view.busy);
    view.status = "b ready".into();
    view.with_page("a", |view| {
        assert!(view.busy);
        view.status = "a finished".into();
        view.busy = false;
        view.confirming = Some(Operation::Apply);
    });
    assert_eq!(view.selected, 1);
    assert_eq!(view.page_key, "b");
    assert_eq!(view.status, "b ready");
    assert_eq!(view.confirming, None);
    view.select_game(0);
    assert_eq!(view.status, "a finished");
    assert_eq!(view.confirming, Some(Operation::Apply));
}
#[test]
fn download_allows_queries_and_other_game_prechecks_but_serializes_writes() {
    let mut view = view();
    view.busy = true;
    view.active = Some(Operation::Apply);
    assert!(view.can_start(Operation::Availability));
    assert!(!view.can_start(Operation::Apply));
    view.querying = true;
    assert!(!view.can_start(Operation::Availability));
    view.select_game(1);
    view.release = Some(available());
    view.predownload = Some(available());
    assert!(view.can_start(Operation::Availability));
    assert!(view.can_start(Operation::Check));
    assert!(view.can_start(Operation::Precheck));
    assert!(!view.can_start(Operation::Apply));
    assert!(!view.can_start(Operation::Predownload));
    view.with_page("a", |view| view.busy = false);
    assert!(view.can_start(Operation::Apply));
    assert!(view.can_start(Operation::Predownload));
}
#[test]
fn uninstalled_game_disables_update_but_allows_resource_downloads() {
    let mut view = view();
    view.games[0].error = Some("未安装".into());
    view.release = Some(available());
    view.predownload = Some(available());
    for operation in [Operation::Check, Operation::Apply] {
        assert!(!view.can_start(operation));
    }
    for operation in [Operation::Availability, Operation::Precheck, Operation::Predownload] {
        assert!(view.can_start(operation));
    }
    view.select_game(1);
    assert!(view.can_start(Operation::Availability));
}

#[test]
fn unsupported_first_install_does_not_block_full_resource_download() {
    let mut v = view();
    v.games[0].error = Some("未安装".into());
    v.games[0].install_support = Some(Availability {available:false,version:None,title:"暂不支持首次安装".into(),reason:"请使用预下载".into()});
    v.predownload = Some(available());
    assert!(!v.can_start(Operation::InstallPreview));
    assert!(v.can_start(Operation::Availability));
    assert!(v.can_start(Operation::Precheck));
    assert!(v.can_start(Operation::Predownload));
    assert!(v.can_start(Operation::InstallStatus));
}
#[test]
fn path_selection_is_locked_only_for_active_game_and_config_writes() {
    let mut view = view();
    assert!(view.can_change_path());
    view.busy = true;
    view.active = Some(Operation::Apply);
    assert!(!view.can_change_path());
    view.select_game(1);
    assert!(view.can_change_path());
    view.picking_path = true;
    assert!(!view.can_start(Operation::Check));
    view.select_game(0);
    assert!(!view.can_change_path());
    view.with_page("b", |view| {
        view.picking_path = false;
        view.busy = true;
        view.active = Some(Operation::SetPath);
    });
    assert!(!view.can_change_path());
}

#[test]
fn configured_result_keeps_selection_and_other_game_task() {
    let mut view = view();
    view.games[1].error = Some("未安装".into());
    view.busy = true;
    view.active = Some(Operation::Apply);
    view.status = "a downloading".into();
    let updated = Game {
        code: "b".into(),
        name: "b".into(),
        version: Some("1.2.3".into()),
        error: None,
        dir: Some("/test/game".into()),
        install_support: None,
    };
    view.with_page("b", |view| {
        assert!(view.configured_game("b", vec![updated]));
        assert!(view.can_start(Operation::Availability));
    });
    assert_eq!(view.selected, 0);
    assert_eq!(view.page_key, "a");
    assert!(view.busy);
    assert_eq!(view.status, "a downloading");
    assert_eq!(view.games[1].dir.as_deref(), Some("/test/game"));
    assert_eq!(view.games[1].error, None);
}

#[test]
fn background_progress_does_not_replace_visible_game_progress() {
    let mut view = view();
    view.select_game(1);
    let event = serde_json::from_str(
        r#"{"type":"progress","phase":"download","completed":5,"total":10,"unit":"bytes"}"#,
    )
    .unwrap();
    view.with_page("a", |view| view.progress = Progress::from_event(event));
    assert!(view.progress.is_none());
    view.select_game(0);
    assert_eq!(view.progress.as_ref().unwrap().completed, 5);
}

#[test]
fn startup_restore_lookup_does_not_suppress_automatic_version_query() {
    let mut v = view();
    v.install_reading = true; // List callback starts InstallStatus before Availability.
    assert!(v.can_start(Operation::Availability));
    assert!(!v.can_start(Operation::Check));
    assert!(!v.can_start(Operation::InstallApply));
    v.querying = true;
    assert!(!v.can_start(Operation::Availability));
    v.select_game(1);
    v.install_reading = true; // independent per-game restore lookup
    assert!(v.can_start(Operation::Availability));
    v.games[1].error = Some("未安装".into());
    assert!(v.can_start(Operation::Availability));
}

#[test]
fn streamed_availability_keeps_owner_and_releases_query_after_timeout() {
    let mut v = view();
    v.querying = true;
    v.select_game(1);
    let event: Event = serde_json::from_str(r#"{"type":"availability","cache_pending":true,"release":{"available":true,"version":"2.0","title":"发现新版本","reason":"ok"},"predownload":null}"#).unwrap();
    v.with_page("a", |owner| owner.receive_availability(event));
    assert!(v.release.is_none());
    v.select_game(0);
    assert_eq!(v.release.as_ref().unwrap().version.as_deref(), Some("2.0"));
    assert!(v.status.contains("核对"));
    assert!(v.can_start(Operation::Check));
    v.querying = false; // same completion path for bridge timeout/error
    assert!(v.can_start(Operation::Availability));
}

fn availability_event(version: &str, available: bool) -> Event {
    serde_json::from_value(serde_json::json!({
        "type": "availability",
        "release": {"available": available, "version": version, "title": "发现新版本", "reason": "已下载并校验"},
        "predownload": {"available": available, "version": version, "title": "可预下载", "reason": "已下载并校验"}
    }))
    .unwrap()
}

#[test]
fn stale_availability_cannot_reopen_an_update_after_install() {
    let mut view = view();
    view.release = Some(Availability {
        available: false,
        version: Some("2.0".into()),
        title: "已下载 · 已是最新".into(),
        reason: String::new(),
    });
    view.begin_query();
    // A successful update bumps the epoch while that query is still running.
    view.invalidate_availability();
    view.accept_availability(availability_event("2.0", true));
    let release = view.release.as_ref().unwrap();
    assert!(!release.available, "stale query must not re-enable the update button");
    assert_eq!(release.title, "已下载 · 已是最新");
    // A query started after the change is accepted normally.
    view.begin_query();
    view.accept_availability(availability_event("3.0", true));
    assert_eq!(view.release.as_ref().unwrap().version.as_deref(), Some("3.0"));
}
