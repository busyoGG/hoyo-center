use super::*;
#[test]
fn progress_fraction_and_labels_are_real_and_bounded() {
    let event: Event = serde_json::from_str(
        r#"{"type":"progress","phase":"download","completed":2097152,"total":4194304,"unit":"bytes","speed_bps":1048576,"reused_bytes":1048576}"#,
    )
    .unwrap();
    let progress = Progress::from_event(event).unwrap();
    assert_eq!(progress.fraction(), 0.5);
    assert!(progress.label().contains("50.0%"));
    assert!(progress.label().contains("2.0 MiB / 4.0 MiB"));
    assert!(progress.label().contains("1.0 MiB/s"));
    assert!(progress.label().contains("缓存复用 1.0 MiB"));
    assert_eq!(
        progress.speed(progress.received + Duration::from_secs(2)),
        0.
    );
    let event: Event = serde_json::from_str(
        r#"{"type":"progress","phase":"download","completed":5,"total":4,"unit":"chunks"}"#,
    )
    .unwrap();
    assert!(Progress::from_event(event).is_none());
    let event: Event = serde_json::from_str(
        r#"{"type":"progress","phase":"prepare","completed":0,"total":0,"unit":"bytes"}"#,
    )
    .unwrap();
    assert!(!Progress::from_event(event).unwrap().label().contains('%'));
}
#[test]
fn complete_cached_download_yields_to_installation_progress() {
    fn event(mut value: serde_json::Value) -> Event {
        value["type"] = serde_json::json!("progress");
        serde_json::from_value(value).unwrap()
    }
    let mut current = Some(Progress::from_event(event(serde_json::json!({"phase":"download","unit":"bytes","completed":100,"total":100,"reused_bytes":100}))).unwrap());
    merge_progress(
        &mut current,
        Progress::from_event(event(
            serde_json::json!({"phase":"install","unit":"bytes","completed":25,"total":200}),
        ))
        .unwrap(),
    );
    assert_eq!(current.as_ref().unwrap().phase, "install");
    assert_eq!(current.as_ref().unwrap().fraction(), 0.125);
    merge_progress(
        &mut current,
        Progress::from_event(event(
            serde_json::json!({"phase":"download","unit":"bytes","completed":100,"total":100}),
        ))
        .unwrap(),
    );
    assert_eq!(
        current.as_ref().unwrap().phase,
        "install",
        "final network report must not hide installation"
    );
}
#[test]
fn installation_does_not_replace_main_download_bytes_or_become_network_speed() {
    let event: Event = serde_json::from_str(r#"{"type":"progress","phase":"download","completed":2,"total":4,"unit":"bytes","speed_bps":1024}"#).unwrap();
    let mut current = Progress::from_event(event);
    let event: Event = serde_json::from_str(
        r#"{"type":"progress","phase":"install","completed":10,"total":20,"unit":"bytes"}"#,
    )
    .unwrap();
    merge_progress(&mut current, Progress::from_event(event).unwrap());
    let progress = current.unwrap();
    assert_eq!(progress.completed, 2);
    assert_eq!(progress.total, 4);
    assert_eq!(progress.activity.as_deref(), Some("install"));
    assert_eq!(progress.speed(Instant::now()), 0.);
    assert_eq!(progress.visible_stage().fraction(), 0.5);
    assert!(
        progress
            .visible_stage()
            .label()
            .starts_with("正在安装更新 50.0%")
    );
    assert!(!progress.visible_stage().label().contains("/s"));
}
#[test]
fn size_units_scale_and_invalid_speed_is_rejected() {
    assert_eq!(format_bytes(1073741824.), "1.0 GiB");
    assert_eq!(format_bytes(1048576.), "1.0 MiB");
    let event: Event = serde_json::from_str(r#"{"type":"progress","phase":"download","completed":2,"total":4,"unit":"bytes","speed_bps":-1}"#).unwrap();
    assert!(Progress::from_event(event).is_none());
}
