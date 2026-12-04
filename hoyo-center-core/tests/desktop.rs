use anyhow::Result;
use hoyo_center_core::desktop::{Action, Desktop};
use std::sync::{Arc, Mutex, mpsc};
#[derive(Clone, Default)]
struct Notifications {
    messages: Arc<Mutex<Vec<(String, String)>>>,
    emitter: Arc<Mutex<Option<zbus::object_server::SignalEmitter<'static>>>>,
}
#[zbus::interface(name = "org.freedesktop.Notifications")]
impl Notifications {
    async fn get_capabilities(&self) -> Vec<String> {
        vec!["actions".into(), "body".into()]
    }
    #[allow(clippy::too_many_arguments)]
    async fn notify(
        &self,
        _app: String,
        _replaces: u32,
        _icon: String,
        title: String,
        body: String,
        _actions: Vec<String>,
        _hints: std::collections::HashMap<String, zbus::zvariant::OwnedValue>,
        _timeout: i32,
        #[zbus(signal_emitter)] emitter: zbus::object_server::SignalEmitter<'_>,
    ) -> u32 {
        self.messages.lock().unwrap().push((title, body));
        *self.emitter.lock().unwrap() = Some(emitter.to_owned());
        1
    }
    #[zbus(signal)]
    async fn action_invoked(
        emitter: &zbus::object_server::SignalEmitter<'_>,
        id: u32,
        action: &str,
    ) -> zbus::Result<()>;
}
#[tokio::test]
async fn system_notification_delivered_once_and_click_routes_to_game() -> Result<()> {
    if std::env::var_os("HOYO_TEST_DBUS").is_none() {
        return Ok(());
    }
    let service = Notifications::default();
    let _conn = zbus::connection::Builder::session()?
        .name("org.freedesktop.Notifications")?
        .serve_at("/org/freedesktop/Notifications", service.clone())?
        .build()
        .await?;
    let (tx, rx) = mpsc::channel();
    let desktop = Desktop {
        actions: tx,
        status: Arc::new(Mutex::new(String::new())),
    };
    desktop.notify("hyg", "安装完成 · 可以启动游戏").await?;
    assert_eq!(
        &*service.messages.lock().unwrap(),
        &vec![("星布谷地".into(), "安装完成 · 可以启动游戏".into())]
    );
    let emitter = service.emitter.lock().unwrap().clone().unwrap();
    Notifications::action_invoked(&emitter, 1, "default").await?;
    let action =
        tokio::task::spawn_blocking(move || rx.recv_timeout(std::time::Duration::from_secs(2)))
            .await??;
    assert!(matches!(action,Action::Open(Some(code)) if code=="hyg"));
    hoyo_center_core::launch::headless::notify("hyg", "正在启动游戏").await;
    assert_eq!(
        service.messages.lock().unwrap().last(),
        Some(&("星布谷地".into(), "正在启动游戏".into()))
    );
    Ok(())
}
#[test]
fn second_instance_reopens_instead_of_starting_another_service() -> Result<()> {
    let t = tempfile::tempdir()?;
    let (tx, rx) = mpsc::channel();
    let owner = hoyo_center_core::desktop::Instance::acquire(t.path(), tx.clone())?.unwrap();
    assert!(hoyo_center_core::desktop::Instance::acquire(t.path(), tx)?.is_none());
    assert!(matches!(
        rx.recv_timeout(std::time::Duration::from_secs(2))?,
        Action::Open(None)
    ));
    drop(owner);
    Ok(())
}
