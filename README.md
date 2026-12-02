# Hoyo Updater

纯 Rust＋GPUI 的米哈游游戏更新器（Linux / Wayland）。界面、下载、校验、缓存、更新、首次安装和修复均在同一进程中运行，**不需要 Python 或 Go**。

## 启动

直接打开项目根目录的 `hoyo-updater-gui`，或从应用菜单打开「米哈游游戏更新器」。默认以可执行文件所在目录读取配置，也可传入数据目录：

```sh
./hoyo-updater-gui /path/to/data
```

首次运行自动创建五款游戏列表，所有安装路径默认为空，不扫描或自动接入本机游戏。点击「选择安装位置」自行指定；选中已有游戏会识别并登记，否则预览安装到官方命名的子目录，确认后才开始安装。已有用户选择的路径不会被重置。`config.example.json` 和 `games.example.json` 可用于手动配置。

## 功能

- 正式更新与预下载独立显示；按字节显示进度、网速、安装进度及完成结果。
- 兼容既有分片、断点续传和按游戏／版本保存的缓存资源包；安装优先复用缓存。
- 首次安装保留原神国服与星布谷地国服的完整安装支持；其他游戏可管理已有安装及下载资源。
- 修复按当前版本官方清单，只替换缺失／损坏文件，不升级、不删除额外文件。
- 浅色／深色／自动外观；关闭窗口后继续任务、托盘常驻、成功或失败时系统通知，再次启动打开原进程。

托盘使用 StatusNotifierItem，通知使用 freedesktop Notifications。桌面不支持这些服务时，可再次启动应用打开原窗口查看结果。真正退出请使用托盘「退出」；执行写入任务时会先确认中断。

## 构建与验证

需要 Rust 工具链和 GPUI 的 Linux 系统开发库。

```sh
cargo build --release -p hoyo-updater-gui
cargo test --workspace
cargo clippy --workspace --all-targets -- -D warnings
```

构建产物为 `target/release/hoyo-updater-gui`。`vendor/gpui` 保留三处 Linux 定制：最后一个窗口关闭后继续运行的 `keep-alive` 特性，背景、边框和图片裁剪统一使用的四阶超椭圆圆角，以及主题扩散动画使用的进程内绘制帧快照（不截取桌面）。横幅仅顶部保留圆角，底部自然渐隐。测试使用临时目录、本地 HTTP 和模拟桌面服务，不下载或修改真实游戏资源。

## 数据与兼容

下载与预下载缓存默认统一存放在 `~/.cache/hoyo_updater/`：`chunks/<游戏>/<版本>/<区服>/` 保存分片与资源包，`update-temp/` 和 `full/` 保存下载暂存。首次安装的事务暂存目录仍留在目标磁盘，避免跨盘发布；安装恢复记录不会作为缓存清理。可通过 `config.json` 的 `cacheDir` 指定其他缓存根目录；已有显式 `spoolDir`、`tempUpdateDir`、`fullDir` 配置仍受支持。

`games.json`、`config.json`、游戏目录、缓存、安装恢复记录和日志均不纳入 Git。Python／Go 旧后端及其测试、可执行文件已移除；构建和运行只使用 Rust，不需要安装旧后端。既有缓存与旧安装恢复记录的兼容支持仍保留。

官方元数据快照保存在 `updater-core/tests/fixtures/hyg-cn-1.0.0/`，不含游戏资源分片。旧 HoyoDown 后端的 MIT 许可声明保存在 `licenses/HoyoDown-MIT.txt`；`docs/maestro-archive/` 仅是历史归档，不是当前运行或构建指南。
