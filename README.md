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

## Arch Linux 安装

以下流程从源码构建并安装到当前用户，不需要 Python、Go 或 AUR 包。请在图形桌面的终端中操作，**不要用 `sudo` 运行应用或 Cargo**。

### 1. 安装构建与运行依赖

```sh
sudo pacman -Syu --needed base-devel git rustup cmake pkgconf \
  fontconfig freetype2 libxcb libxkbcommon libxkbcommon-x11 wayland \
  vulkan-icd-loader noto-fonts-cjk xdg-desktop-portal
rustup default stable
```

如果已经使用 Arch 的 `rust` 包，可直接使用现有的最新稳定版工具链，不必再安装与其冲突的 `rustup`。GPUI 需要可用的 Vulkan 驱动：AMD 通常使用 `vulkan-radeon`，Intel 使用 `vulkan-intel`，NVIDIA 使用与当前内核及显卡匹配的 NVIDIA 驱动和 `nvidia-utils`；只安装适合自己显卡的驱动。

目录选择依赖桌面 Portal 后端：KDE 使用 `xdg-desktop-portal-kde`，GNOME 使用 `xdg-desktop-portal-gnome`；其他 Wayland 合成器可使用 `xdg-desktop-portal-gtk` 提供文件选择器，并按桌面要求配置 Portal 后端。安装后如无法选择目录，请注销并重新登录。

### 2. 获取源码并编译

```sh
git clone https://github.com/busyoGG/hoyo-updater.git
cd hoyo-updater
cargo build --locked --release -p hoyo-updater-gui
```

仓库目前为私有，需要先使用具有访问权限的 GitHub 账号完成 Git 身份验证。编译会下载 Rust 依赖，并使用仓库中的 `vendor/gpui` 补丁；不要只复制 `gui/` 目录单独编译。首次构建耗时取决于 CPU 和网络，构建目录可能占用数 GiB 空间。

### 3. 安装程序和图标

在上一步的仓库根目录继续执行：

```sh
install -Dm755 target/release/hoyo-updater-gui \
  "$HOME/.local/bin/hoyo-updater-gui"
install -Dm644 gui/assets/app/miyoushe.png \
  "$HOME/.local/share/icons/hicolor/512x512/apps/hoyo-updater.png"
mkdir -p "$HOME/.local/share/hoyo_updater"
```

图片已内嵌到程序；此处额外安装的图标用于应用菜单。程序可以脱离源码目录运行，无需复制旧后端或示例配置。

### 4. 添加应用菜单入口并启动

```sh
mkdir -p "$HOME/.local/share/applications"
cat > "$HOME/.local/share/applications/hoyo-updater.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Hoyo Updater
Name[zh_CN]=米哈游游戏更新器
Comment=更新、预下载、安装与修复游戏
Exec="$HOME/.local/bin/hoyo-updater-gui" "$HOME/.local/share/hoyo_updater"
Icon=hoyo-updater
Terminal=false
Categories=Game;
StartupWMClass=hoyo-updater
EOF

"$HOME/.local/bin/hoyo-updater-gui" "$HOME/.local/share/hoyo_updater"
```

之后可在应用菜单搜索「米哈游游戏更新器」或 `Hoyo Updater`。每次启动请使用同一个数据目录，以便读取同一份游戏路径和安装恢复记录。

首次启动后，点击游戏下方的「选择安装位置」接入已有游戏或预览首次安装；不会自动扫描游戏目录，也不会自动开始下载。此安装方式将配置、日志和恢复记录保存在 `~/.local/share/hoyo_updater/`，下载缓存仍在 `~/.cache/hoyo_updater/`。关闭窗口后程序仍在托盘运行，彻底退出请使用托盘菜单；独立 Wayland 合成器需有支持 StatusNotifierItem 的状态栏／托盘和通知服务。

### 5. 更新程序

先等待当前任务结束，再从托盘退出应用，然后在源码目录执行：

```sh
git pull --ff-only
cargo build --locked --release -p hoyo-updater-gui
install -Dm755 target/release/hoyo-updater-gui \
  "$HOME/.local/bin/hoyo-updater-gui"
```

再从应用菜单启动即可，原有配置和缓存会保留。更新器负责游戏文件管理，**不包含 Wine／Proton，也不负责 Windows 游戏的运行环境配置**。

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

## 开源协议

本项目原创代码采用 [MIT License](LICENSE)，版权署名为 `Copyright (c) 2026 busyoGG`。允许使用、修改、分发及商用，分发时须保留版权声明和许可文本，软件按原样提供，不作担保。

第三方代码保留各自的许可证与版权声明：`vendor/gpui` 使用 [Apache-2.0](vendor/gpui/LICENSE-APACHE)，旧 HoyoDown 衍生代码的原始 MIT 声明见 [licenses/HoyoDown-MIT.txt](licenses/HoyoDown-MIT.txt)。游戏图标、横幅、应用图标及官方元数据不因本项目采用 MIT 而被重新授权，相关权利归各自权利人所有。
