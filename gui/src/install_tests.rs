use super::*;
#[test]
fn hyg_supported_install_allows_target_selection_and_background_navigation() {
    let mut v = view();
    v.games[0].install_support = Some(serde_json::from_value(serde_json::json!({
        "available": true, "title": "可预览首次安装", "reason": "官方整包部署，首次运行可能仍需游戏内更新"
    })).unwrap());
    v.games[0].error = Some("未安装".into());
    assert!(v.can_start(Operation::InstallPreview));
    assert!(!v.can_start(Operation::Apply));
    v.busy = true;
    v.active = Some(Operation::InstallApply);
    assert!(!v.can_change_path());
    v.select_game(1);
    assert_eq!(v.selected, 1);
    assert!(v.can_start(Operation::Availability));
    assert!(v.can_start(Operation::InstallPreview));
    assert!(!v.can_start(Operation::InstallApply));
}
fn view() -> Updater {
    Updater {
        account: account_ui::AccountUi::default(),
        launch: launch_ui::LaunchUi::default(),
        root: PathBuf::new(),
        exit_confirming: false,
        exit_requested: false,
        theme: theme::Theme::default(),
        appearance: appearance::Appearance::default(),
        selected: 0,
        page_key: "a".into(),
        games: ["a", "b"]
            .into_iter()
            .map(|code| Game {
                code: code.into(),
                name: code.into(),
                version: None,
                error: Some("未安装".into()),
                dir: None,
                install_support: None,
            })
            .collect(),
        pages: HashMap::from([
            ("a".into(), PageState::default()),
            ("b".into(), PageState::default()),
        ]),
    }
}
fn event(kind: &str, state: Option<&str>, ok: Option<bool>) -> Event {
    serde_json::from_value(serde_json::json!({"type":kind,"code":"a","plan_id":"id","plan_digest":"digest", "version":"1.2", "target":"/fixture/new", "categories":[{"matching_field":"game"},{"matching_field":"zh-cn"},{"matching_field":"en-us"}], "space_by_fs":[{"fs":"fixture","network_bytes":1073741824,"installed_bytes":2147483648u64,"cache_bytes":1073741824,"additional_peak_bytes":4294967296u64,"available_bytes":10737418240u64}],"state":state,"ok":ok,"retry_action":"register","user_message":"fixture"})).unwrap()
}
#[test]
fn install_preview_owner_and_all_content_summary() {
    let mut v = view();
    assert!(v.can_start(Operation::InstallPreview));
    let e = install_terminal(
        Operation::InstallPreview,
        "a",
        None,
        vec![event("install_plan", Some("planned"), Some(false))],
    )
    .unwrap();
    v.reduce_install(Operation::InstallPreview, e);
    assert_eq!(v.install_state.as_deref(), Some("planned"));
    assert!(
        v.can_start(Operation::InstallApply),
        "a successful backend preview must allow confirmation"
    );
    assert!(
        v.install_confirming.is_none(),
        "preview must not auto-confirm"
    );
    assert!(!v.busy, "preview must not start installation");
    let text = v.install_plan.as_ref().unwrap().summary();
    for item in [
        "游戏本体",
        "中文语音",
        "英语语音",
        "网络 1.0 GiB",
        "安装 2.0 GiB",
        "缓存 1.0 GiB",
        "额外峰值 4.0 GiB",
        "可用 10.0 GiB",
        "/fixture/new",
        "1.2",
    ] {
        assert!(text.contains(item), "{item} missing from {text}");
    }
    assert!(!text.contains("matching_field"));
    assert!(!text.contains("{"));
    v.select_game(1);
    assert!(v.install_plan.is_none());
    v.with_page("a", |v| assert!(v.install_plan.is_some()));
    assert_eq!(v.page_key, "b");
}
#[test]
fn confirmation_accepts_planned_state_but_rejects_install_in_progress_or_done() {
    let mut v = view();
    v.install_plan = InstallPlan::from_event(&event("install_plan", Some("planned"), Some(false)));
    for state in [None, Some("planned")] {
        v.install_state = state.map(str::to_owned);
        assert!(v.can_start(Operation::InstallApply));
    }
    for state in [
        "downloading",
        "verifying",
        "verified",
        "publishing",
        "published_unregistered",
        "registered",
        "unknown",
    ] {
        v.install_state = Some(state.into());
        assert!(
            !v.can_start(Operation::InstallApply),
            "{state} must not be a fresh install confirmation"
        );
    }
    v.install_state = Some("planned".into());
    v.install_reading = true;
    assert!(!v.can_start(Operation::InstallApply));
    v.install_reading = false;
    v.querying = true;
    assert!(!v.can_start(Operation::InstallApply));
    v.querying = false;
    v.picking_path = true;
    assert!(!v.can_start(Operation::InstallApply));
    v.picking_path = false;
    assert!(v.can_start(Operation::InstallApply));
}

#[test]
fn install_apply_serializes_all_mutators_not_other_page_reads() {
    let mut v = view();
    v.busy = true;
    v.active = Some(Operation::InstallApply);
    v.select_game(1);
    assert!(v.can_start(Operation::InstallPreview));
    assert!(v.can_start(Operation::InstallStatus));
    assert!(!v.can_change_path());
    v.install_plan = InstallPlan::from_event(&event("install_plan", None, None));
    assert!(!v.can_start(Operation::InstallApply));
    assert!(!v.can_start(Operation::InstallRetry));
}
#[test]
fn install_apply_registered_only_and_receipt_identity() {
    let mut v = view();
    v.install_plan = InstallPlan::from_event(&event("install_plan", None, None));
    let plan = v.install_plan.clone().unwrap();
    assert!(
        install_terminal(
            Operation::InstallApply,
            "a",
            Some(&plan),
            vec![event(
                "install_result",
                Some("published_unregistered"),
                Some(true)
            )]
        )
        .is_err()
    );
    let mut bad = event("install_result", Some("registered"), Some(true));
    bad.plan_digest = Some("other".into());
    assert!(install_terminal(Operation::InstallApply, "a", Some(&plan), vec![bad]).is_err());
    let e = install_terminal(
        Operation::InstallApply,
        "a",
        Some(&plan),
        vec![event(
            "install_result",
            Some("published_unregistered"),
            Some(false),
        )],
    )
    .unwrap();
    v.reduce_install(Operation::InstallApply, e);
    assert!(v.games[0].version.is_none());
    assert!(v.status.contains("尚未登记"));
    let e = install_terminal(
        Operation::InstallRetry,
        "a",
        Some(&plan),
        vec![event("install_result", Some("registered"), Some(true))],
    )
    .unwrap();
    v.begin_query();
    let stale = serde_json::from_value(serde_json::json!({
        "type": "availability",
        "release": {"available": true, "version": "old", "title": "未安装", "reason": ""}
    }))
    .unwrap();
    v.reduce_install(Operation::InstallRetry, e);
    assert!(!v.query_current());
    v.accept_availability(stale);
    assert!(
        v.release.is_none(),
        "pre-install response must not overwrite registered state"
    );
    assert_eq!(v.games[0].version.as_deref(), Some("1.2"));
    assert_eq!(v.games[0].dir.as_deref(), Some("/fixture/new"));
    assert!(v.games[1].version.is_none());
    // Reopening an old successful install receipt must not replace later state.
    v.games[0].version = Some("2.0".into());
    v.games[0].dir = Some("/fixture/moved".into());
    v.release = Some(Availability {
        title: "已是最新".into(),
        ..Default::default()
    });
    v.begin_query();
    v.reduce_install(
        Operation::InstallStatus,
        event("install_state", Some("registered"), Some(true)),
    );
    assert_eq!(v.games[0].version.as_deref(), Some("2.0"));
    assert_eq!(v.games[0].dir.as_deref(), Some("/fixture/moved"));
    assert_eq!(v.release.as_ref().unwrap().title, "已是最新");
    assert!(v.query_current());
}
#[test]
fn install_recovery_missing_duplicate_wrong_owner_and_incomplete_terminals_fail() {
    assert!(install_terminal(Operation::InstallStatus, "a", None, vec![]).is_err());
    assert!(
        install_terminal(
            Operation::InstallStatus,
            "a",
            None,
            vec![
                event("install_state", None, None),
                event("install_state", None, None)
            ]
        )
        .is_err()
    );
    assert!(
        install_terminal(
            Operation::InstallStatus,
            "b",
            None,
            vec![event("install_state", None, None)]
        )
        .is_err()
    );
    let mut e = event("install_plan", None, None);
    e.categories = None;
    assert!(install_terminal(Operation::InstallPreview, "a", None, vec![e]).is_err());
}
#[test]
fn install_recovery_status_hydrates_without_auto_execution() {
    let mut v = view();
    let e = install_terminal(
        Operation::InstallStatus,
        "a",
        None,
        vec![event(
            "install_state",
            Some("published_unregistered"),
            Some(false),
        )],
    )
    .unwrap();
    v.reduce_install(Operation::InstallStatus, e);
    assert_eq!(v.install_retry.as_deref(), Some("register"));
    assert!(v.install_confirming.is_none());
    assert!(!v.busy);
    assert!(v.can_start(Operation::InstallRetry));
    assert!(v.games[0].error.is_some());
}
