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
}
#[test]
fn size_units_scale_and_invalid_speed_is_rejected() {
    assert_eq!(format_bytes(1073741824.), "1.0 GiB");
    assert_eq!(format_bytes(1048576.), "1.0 MiB");
    let event: Event = serde_json::from_str(r#"{"type":"progress","phase":"download","completed":2,"total":4,"unit":"bytes","speed_bps":-1}"#).unwrap();
    assert!(Progress::from_event(event).is_none());
}
#[test]
fn bridge_publishes_live_progress_before_subprocess_exit() {
    let root = std::env::temp_dir().join(format!(
        "hoyo-progress-{}-{}",
        std::process::id(),
        std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH)
            .unwrap()
            .as_nanos()
    ));
    std::fs::create_dir(&root).unwrap();
    std::fs::write(root.join("gui_bridge.py"), r#"
import json,time
from pathlib import Path
print(json.dumps(dict(type='progress',phase='download',completed=1,total=2,unit='chunks')),flush=True)
deadline=time.monotonic()+3
while not Path('received').exists() and time.monotonic()<deadline: time.sleep(.01)
assert Path('received').exists(), 'progress buffered'
print(json.dumps(dict(type='result',ok=True,user_message='完成')),flush=True)
"#).unwrap();
    let state = Arc::new(Mutex::new(None));
    let other = state.clone();
    let worker_root = root.clone();
    let worker = std::thread::spawn(move || {
        bridge(
            worker_root,
            Operation::Predownload,
            Some("test".into()),
            other,
        )
    });
    let deadline = std::time::Instant::now() + Duration::from_secs(2);
    while state.lock().unwrap().is_none() && std::time::Instant::now() < deadline {
        std::thread::sleep(Duration::from_millis(10));
    }
    let received = state.lock().unwrap().is_some();
    std::fs::write(root.join("received"), "ok").unwrap();
    let result = worker.join().unwrap();
    std::fs::remove_dir_all(root).unwrap();
    assert!(received, "progress must arrive before process exit");
    assert_eq!(result.unwrap().last().unwrap().ok, Some(true));
}

#[test]
fn availability_arrives_before_cache_scan_finishes() {
    let root = std::env::temp_dir().join(format!("hoyo-status-{}-{}", std::process::id(), std::time::SystemTime::now().duration_since(std::time::UNIX_EPOCH).unwrap().as_nanos()));
    std::fs::create_dir(&root).unwrap();
    std::fs::write(root.join("gui_bridge.py"), r#"
import json,time
from pathlib import Path
print(json.dumps(dict(type='availability',release=dict(available=True,version='2.0',title='发现新版本',reason='ok'),predownload=None,cache_pending=True)),flush=True)
deadline=time.monotonic()+3
while not Path('received').exists() and time.monotonic()<deadline: time.sleep(.01)
assert Path('received').exists(), 'availability buffered until cache scan exits'
print(json.dumps(dict(type='availability',release=dict(available=True,version='2.0',title='发现新版本',reason='ok'),predownload=None)),flush=True)
"#).unwrap();
    let (sender, receiver) = mpsc::channel();
    let worker_root = root.clone();
    let worker = std::thread::spawn(move || bridge_arguments_stream(worker_root, Operation::Availability, Some("a".into()), Arc::new(Mutex::new(None)), Vec::new(), Some(sender), Some(Duration::from_secs(4))));
    let event = receiver.recv_timeout(Duration::from_secs(2));
    std::fs::write(root.join("received"), "ok").unwrap();
    let result = worker.join().unwrap();
    std::fs::remove_dir_all(root).unwrap();
    assert!(event.unwrap().cache_pending.unwrap());
    assert_eq!(result.unwrap().len(), 2);
}

#[test]
fn query_timeout_reaps_subprocess_even_if_stdout_stalls() {
    for closed in [false, true] {
        let root = std::env::temp_dir().join(format!("hoyo-timeout-{}-{}", std::process::id(), closed));
        std::fs::create_dir_all(&root).unwrap();
        let script = if closed { "import os,time\nos.close(1)\ntime.sleep(10)\n" } else { "import time\ntime.sleep(10)\n" };
        std::fs::write(root.join("gui_bridge.py"), script).unwrap();
        let started = Instant::now();
        let result = bridge_arguments_stream(root.clone(), Operation::Availability, None, Arc::new(Mutex::new(None)), Vec::new(), None, Some(Duration::from_millis(200)));
        std::fs::remove_dir_all(root).unwrap();
        assert!(result.err().unwrap().contains("检查超时"));
        assert!(started.elapsed() < Duration::from_secs(2));
    }
}
