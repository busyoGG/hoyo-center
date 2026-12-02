use anyhow::{Context, Result};
use fs2::FileExt;
use std::{
    fs::{self, File},
    io::{Read, Write},
    os::unix::{
        fs::PermissionsExt,
        net::{UnixListener, UnixStream},
    },
    path::{Path, PathBuf},
    sync::{Arc, Mutex, mpsc},
};
#[derive(Clone, Debug)]
pub enum Action {
    Open(Option<String>),
    Exit,
}
#[derive(Clone)]
pub struct Desktop {
    pub actions: mpsc::Sender<Action>,
    pub status: Arc<Mutex<String>>,
}
#[derive(Clone)]
struct Tray {
    desktop: Desktop,
    display: String,
}
impl ksni::Tray for Tray {
    fn id(&self) -> String {
        "hoyo-updater".into()
    }
    fn title(&self) -> String {
        self.display.clone()
    }
    fn icon_name(&self) -> String {
        "hoyo-updater".into()
    }
    fn activate(&mut self, _x: i32, _y: i32) {
        let _ = self.desktop.actions.send(Action::Open(None));
    }
    fn menu(&self) -> Vec<ksni::MenuItem<Self>> {
        use ksni::menu::StandardItem;
        vec![
            StandardItem {
                label: "打开主窗口".into(),
                activate: Box::new(|t: &mut Self| {
                    let _ = t.desktop.actions.send(Action::Open(None));
                }),
                ..Default::default()
            }
            .into(),
            StandardItem {
                label: self.display.clone(),
                enabled: false,
                ..Default::default()
            }
            .into(),
            ksni::MenuItem::Separator,
            StandardItem {
                label: "退出".into(),
                activate: Box::new(|t: &mut Self| {
                    let _ = t.desktop.actions.send(Action::Exit);
                }),
                ..Default::default()
            }
            .into(),
        ]
    }
}
impl Desktop {
    pub async fn run(self) {
        use ksni::TrayMethods;
        let display = self.status.lock().unwrap().clone();
        match (Tray {
            display,
            desktop: self.clone(),
        })
        .spawn()
        .await
        {
            Ok(handle) => {
                let mut last = String::new();
                loop {
                    tokio::time::sleep(std::time::Duration::from_secs(1)).await;
                    let status = self.status.lock().unwrap().clone();
                    if status != last {
                        last = status.clone();
                        handle.update(move |t| t.display = status).await;
                    }
                }
            }
            Err(e) => {
                eprintln!("托盘不可用: {e}");
                *self.status.lock().unwrap() = "托盘不可用；可再次启动应用打开窗口".into();
            }
        }
    }
    pub async fn notify(&self, code: &str, message: &str) -> Result<()> {
        let name = crate::config::info(code)
            .map(|g| g.0)
            .unwrap_or("米哈游游戏更新器");
        let conn = zbus::Connection::session().await?;
        let proxy = zbus::Proxy::new(
            &conn,
            "org.freedesktop.Notifications",
            "/org/freedesktop/Notifications",
            "org.freedesktop.Notifications",
        )
        .await?;
        let hints: std::collections::HashMap<&str, zbus::zvariant::Value<'_>> =
            std::collections::HashMap::new();
        let mut stream = proxy.receive_signal("ActionInvoked").await?;
        let mut closed = proxy.receive_signal("NotificationClosed").await?;
        let id: u32 = proxy
            .call(
                "Notify",
                &(
                    "Hoyo Updater",
                    0u32,
                    "hoyo-updater",
                    name,
                    message,
                    vec!["default", "打开游戏页面"],
                    hints,
                    -1i32,
                ),
            )
            .await?;
        use futures_util::StreamExt;
        let actions = self.actions.clone();
        let code = code.to_owned();
        tokio::spawn(async move {
            loop {
                tokio::select! {signal=stream.next()=>{let Some(signal)=signal else{break};if let Ok((notification,_))=signal.body().deserialize::<(u32,String)>()&& notification==id{let _=actions.send(Action::Open(Some(code.clone())));break}},signal=closed.next()=>{let Some(signal)=signal else{break};if signal.body().deserialize::<(u32,u32)>().is_ok_and(|(notification,_)|notification==id){break}},_=tokio::time::sleep(std::time::Duration::from_secs(86400))=>break}
            }
        });
        Ok(())
    }
}
pub struct Instance {
    _lock: File,
    path: PathBuf,
}
impl Drop for Instance {
    fn drop(&mut self) {
        let _ = fs::remove_file(&self.path);
    }
}
impl Instance {
    pub fn acquire(root: &Path, actions: mpsc::Sender<Action>) -> Result<Option<Self>> {
        use sha2::{Digest, Sha256};
        let base = std::env::var_os("XDG_RUNTIME_DIR")
            .map(PathBuf::from)
            .unwrap_or_else(|| {
                std::env::var_os("XDG_STATE_HOME")
                    .map(PathBuf::from)
                    .unwrap_or_else(|| {
                        PathBuf::from(std::env::var_os("HOME").unwrap_or_default())
                            .join(".local/state")
                    })
            });
        let dir = base.join("hoyo-updater");
        fs::create_dir_all(&dir)?;
        fs::set_permissions(&dir, fs::Permissions::from_mode(0o700))?;
        let key = hex::encode(Sha256::digest(root.as_os_str().as_encoded_bytes()));
        let path = dir.join(format!("{}.sock", &key[..16]));
        let lock = fs::OpenOptions::new()
            .create(true)
            .truncate(false)
            .write(true)
            .open(dir.join(format!("{}.lock", &key[..16])))?;
        if lock.try_lock_exclusive().is_err() {
            let mut sock =
                UnixStream::connect(&path).context("已有实例正在启动，请稍后重新打开")?;
            sock.write_all(
                b"open
",
            )?;
            return Ok(None);
        }
        let _ = fs::remove_file(&path);
        let listener = UnixListener::bind(&path)?;
        fs::set_permissions(&path, fs::Permissions::from_mode(0o600))?;
        std::thread::spawn(move || {
            for mut s in listener.incoming().flatten() {
                let _ = s.set_read_timeout(Some(std::time::Duration::from_secs(2)));
                let mut b = [0; 16];
                if s.read(&mut b).is_ok_and(|n| {
                    &b[..n]
                        == b"open
"
                }) {
                    let _ = actions.send(Action::Open(None));
                }
            }
        });
        Ok(Some(Self { _lock: lock, path }))
    }
}
