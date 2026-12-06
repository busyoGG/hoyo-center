# Hoyo Center

Hoyo Center 正在迁移为 **Go＋MyGo 原生 GUI** 的米哈游游戏管理工具（当前以 Linux 桌面为目标，不包含移动端）。新实现的界面与核心均在同一个 Go 程序内运行，不通过 Rust、Python 或其他后端进程桥接。迁移验证通过前仍保留旧版直启程序，源码迁移不等同于已部署。

## 启动

直接打开项目根目录的 `hoyo-center`，或从应用菜单打开「Hoyo Center」。默认以可执行文件所在目录读取配置，也可传入数据目录：

```sh
./hoyo-center /path/to/data
```

首次运行自动创建五款游戏列表，所有安装路径默认为空，不扫描或自动接入本机游戏。点击「选择安装位置」自行指定；选中已有游戏会识别并登记，否则预览安装到官方命名的子目录，确认后才开始安装。已有用户选择的路径不会被重置。`config.example.json` 和 `games.example.json` 可用于手动配置。

## 功能

- 正式更新与预下载独立显示；按字节显示进度、网速、安装进度及完成结果。
- 兼容既有分片、断点续传和按游戏／版本保存的缓存资源包；安装优先复用缓存。
- 首次安装保留原神国服与星布谷地国服的完整安装支持；其他游戏可管理已有安装及下载资源。
- 修复按当前版本官方清单，只替换缺失／损坏文件，不升级、不删除额外文件。
- 浅色／深色／自动外观；界面字体读取桌面 GTK／KDE 设置并通过 fontconfig 解析（含用户别名），更改系统字体后重启应用生效；关闭窗口后继续任务、托盘常驻、成功或失败时系统通知，再次启动打开原进程。

托盘使用 StatusNotifierItem，通知使用 freedesktop Notifications。桌面不支持这些服务时，可再次启动应用打开原窗口查看结果。真正退出请使用托盘「退出」；执行写入任务时会先确认中断。

## 游玩时长

游戏详情页的「游玩记录」在右侧大卡片内切换显示累计时长及月历（不弹出新窗口，可返回游戏详情），日期格按当天时长着色；点日期可查看每次启动、结束、方案和退出状态。只记录 Hoyo Center 主界面与快捷方式启动的新会话，不回填旧历史；关窗或退出界面不停止计时。

统计排除前后脚本和电脑休眠，游戏内暂停／挂机仍计入。脚本转交外部启动器或会话失联时只计可确认的受管时段，并标注记录不完整。记录保存在 `~/.local/state/hoyo-center/playtime.sqlite3`（遵循 `XDG_STATE_HOME`），不随启动日志清理；通常每 15 秒保存，异常断电可能损失尚未保存的最多约 15 秒。

## 米哈游账号与绝区零调频

左侧「登录米哈游账号」使用米游社 App 扫描官方二维码；绝区零详情页的「调频统计」进入同一页面，在右侧大卡片内选择国服角色并同步。账号登录全局共享，不读取浏览器 Cookie，不收集密码。凭据只存入系统密钥环（Secret Service），不写入游戏配置、日志或统计快照；密钥环不可用时不会降级明文保存。凭据失效或官方要求验证时需重新扫码／在官方客户端完成验证。

展示官方返回的累计调频、S／UP 数量、平均 UP 抽数、距上次 S 后抽数及当前／历史卡池的出 S 记录；它不是完整逐抽明细，缺失字段显示 `—`，不据此推算官方保底。官方数据可能延迟，首次获取前不保证账号已开通该活动权限。快照按米哈游账号、区服和 UID 隔离，保存在 `~/.local/state/hoyo-center/accounts/<账号>/zzz/`（遵循 `XDG_STATE_HOME`）；重复同步不叠加同一记录。退出登录会删除系统密钥环中的凭据，但保留本地历史；重新登录同一账号并获取角色后可查看。当前仅支持国服，真实账号授权后的可用性需由用户扫码确认。

原神／星铁通过可选的 App 扫码授权共用账号。原神可同步接口可见的五类祈愿记录，双角色池合并统计，按记录 ID 去重并本地保存；详情页仅展示五星头像与抽数横条，保留全部逐抽用于计算间隔，见 [原神记录说明](docs/genshin-records.md)。星铁使用官方跃迁统计接口展示汇总与五星记录，不冒充完整逐抽。SToken 仅存系统密钥环，authkey 只在内存使用；无需启动游戏。三款游戏的详细限制说明统一折叠在页尾「数据说明」。见 [授权说明](docs/gacha-auth.md)。

三款游戏的记录页支持 [UIGF 导入／导出](docs/uigf.md)：导出 v4.2，导入兼容 v4.0～v4.2，原神另支持 v2.2～v3.0。按当前角色 UID 合并去重；绝区零默认使用官方统计，二级「逐抽记录与 UIGF」页面可免启动同步 S／A／B 逐抽并导出；更早历史需导入旧 UIGF。星铁只导出实际导入的逐抽，不把官方五星统计节点伪造成完整记录。

## 启动游戏

标题下方的「启动设置」可管理每款游戏的多个方案，并选择默认方案：

- **脚本启动**：只选择有执行权限且带 `#!` 解释器声明的脚本，其他参数和兼容环境由脚本负责。
- **兼容层启动**：选择已有 Wine 或 Proton、Prefix 路径、入口及参数（Prefix 可为新路径，保存时不创建，首次启动由 Wine／umu 初始化）；Proton 通过外部 `umu-run` 启动；路径留空时自动查找系统 PATH、Lutris 运行时（含 Flatpak 安装位置）及常见安装目录，手动指定的路径优先。可配置前后脚本、前置等待开关、环境变量和命令包装器。显示／性能与高级设置中提供 MangoHud 启用开关及配置文件选择（留空使用默认配置）；Wine 使用 `mangohud`，Proton＋umu 使用 Vulkan 图层（需运行环境已有 MangoHud），不自动安装兼容工具或组件。
- 「从 Lutris 导入」先展示识别项、缺路径和未支持设置；选择配置后直接预览，保存方案才写入，不修改原 Lutris 配置。

兼容层方案可设置 DPI（48–768，96 为 100%，144 为 150%，192 为 200%）。留空保持 Prefix 当前值；保存不创建 Prefix 或写注册表，启动时使用所选 Wine／Proton＋umu 写入 `HKCU\Control Panel\Desktop` 的 `LogPixels`，成功后才启动游戏。共享 Prefix 的其他程序也受影响，清空字段不会撤销之前写入的值。Lutris 的 `wine.dpi` 可一并导入。

游戏启动需要 systemd 250+ 用户服务及 cgroup v2；Arch 可按需安装 `wine`、`umu-launcher`。Hoyo Center 自身使用 Go，umu 等外部兼容工具可能有 Python 依赖并自行下载运行环境。方案保存在 `~/.config/hoyo-center/launch.json`，会话与日志在 `~/.local/state/hoyo-center/`（遵循对应 XDG 变量）。

退出 Hoyo Center 不终止游戏，前后脚本由独立后台会话协调。强制停止仅作用于本次受管进程，不按名称杀 Wine、不停止整个 Prefix。共享 Prefix 或脚本交给外部服务启动的游戏可能超出隔离与追踪边界；状态未知时需要确认游戏已退出，再继续更新或再次启动。游戏运行时仍可预下载，修改该游戏文件的操作需等会话结束。启动日志每 0.5 秒后台刷新，同一游戏只保留一个日志窗口，重复点击会置前；新会话自动接替旧会话，支持暂停自动滚动以查看旧输出。原始启动日志可能含敏感信息，复制前请检查。

## 游戏快捷方式与无界面启动

在游戏的「启动设置」保存方案后，点击「创建快捷方式…」：可选始终跟随默认方案或绑定固定方案，默认加入应用菜单，也可添加到已配置的桌面目录。仅使用已保存的配置，不会隐式保存当前编辑。部分桌面需要右键选择「允许启动」。

```bash
hoyo-center --launch hyg --data-dir /绝对路径/数据目录
hoyo-center --launch hyg --profile 方案UUID --data-dir /绝对路径/数据目录
```

快捷方式不打开 Hoyo Center 窗口或托盘；提交 systemd 用户会话后入口退出，游戏与清理继续运行。之后打开管理器仍可查看状态和强制停止。成功提交显示「正在启动」通知，运行失败另行通知；提交成功不等于游戏已进入。通知服务不可用不影响启动。退出码 0 代表已提交会话，非零代表参数、方案、互斥或提交失败；之后的执行结果见会话日志。

不指定数据目录时使用可执行文件所在目录；原 GUI 位置参数用法保持不变。固定方案重命名不影响启动，删除后快捷方式明确失败，不切换到其他方案。移动可执行文件后请重新创建快捷方式；本功能不自动添加到 Steam 或安装兼容工具。

## Arch Linux 安装

以下流程构建 Go＋MyGo 原生桌面版本，不需要 Rust、Python 或 AUR 包。需要 Go 1.27.3 或更新版本；请在图形桌面的终端中操作，**不要用 `sudo` 运行应用或构建命令**。

### 1. 安装构建与运行依赖

```sh
sudo pacman -Syu --needed base-devel git go gtk3 pango cairo \
  fontconfig libxkbcommon wayland mesa noto-fonts-cjk \
  xdg-desktop-portal sqlite libyaml dbus libsecret
go version
```

MyGo 原生界面在 Linux 使用 GTK、Pango 和 OpenGL 等系统库，不依赖 WebKitGTK 或网页前端；安装适合显卡的桌面驱动。MyGo 通过 purego 加载界面库；当前游玩数据库和 Lutris 导入通过 cgo 链接系统 SQLite 与 libyaml，因此构建还需 C 编译器（已包含在 `base-devel` 中）。`libsecret` 提供密钥环工具；桌面还需可用的 Secret Service。

目录选择依赖桌面 Portal 后端：KDE 使用 `xdg-desktop-portal-kde`，GNOME 使用 `xdg-desktop-portal-gnome`；其他 Wayland 合成器可使用 `xdg-desktop-portal-gtk` 提供文件选择器，并按桌面要求配置 Portal 后端。安装后如无法选择目录，请注销并重新登录。

### 2. 获取源码并编译

```sh
git clone https://github.com/busyoGG/hoyo-center.git
cd hoyo-center
./build.sh
```

仓库目前为私有，需要具有访问权限的 GitHub 账号。编译下载已固定版本的 MyGo 与 Go 依赖；原生 UI 不需要 Bun、Node 或网页构建。`build.sh` 使用 `-mod=mod`，避免把保留的 Rust `vendor/` 误认为 Go 依赖目录。

### 3. 安装程序和图标

在上一步的仓库根目录继续执行：

```sh
install -Dm755 dist/hoyo-center \
  "$HOME/.local/bin/hoyo-center"
install -Dm644 internal/desktop/assets/app/miyoushe.png \
  "$HOME/.local/share/icons/hicolor/512x512/apps/hoyo-center.png"
mkdir -p "$HOME/.cache/hoyo_center"
```

图片已内嵌到程序；此处额外安装的图标用于应用菜单。程序可以脱离源码目录运行，无需复制旧后端或示例配置。

### 4. 添加应用菜单入口并启动

```sh
mkdir -p "$HOME/.local/share/applications"
cat > "$HOME/.local/share/applications/hoyo-center.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Hoyo Center
Name[zh_CN]=Hoyo Center
Comment=更新、预下载、安装与修复游戏
Exec="$HOME/.local/bin/hoyo-center" "$HOME/.cache/hoyo_center"
Icon=hoyo-center
Terminal=false
Categories=Game;
StartupWMClass=hoyo-center
EOF

"$HOME/.local/bin/hoyo-center" "$HOME/.cache/hoyo_center"
```

之后可在应用菜单搜索「Hoyo Center」。应用统一使用 ~/.cache/hoyo_center，不再按程序所在目录保存数据。

首次启动后，点击游戏下方的「选择安装位置」接入已有游戏或预览首次安装；不会自动扫描游戏目录，也不会自动开始下载。

所有应用配置与缓存统一存放在 ~/.cache/hoyo_center：

- config/：启动方案、外观偏好；根目录 config.json、games.json：更新设置和游戏位置。
- state/：账号快照、游玩记录、启动会话和研究数据；data/：着色器归档和快捷方式图标。
- shaders/、artwork/、chunks/、update-temp/、full/：预编译库、图片和下载缓存；logs/、instances/、tmp/：日志、窗口状态和临时文件。

旧数据直接移动，不保留旧路径或兼容软链接。系统钥匙串、游戏文件、Wine Prefix、菜单和桌面入口不搬迁。**此目录包含配置、账号快照和游玩记录，不能把整个目录作为可丢弃缓存清空。**

关闭窗口后程序仍在托盘运行，彻底退出请使用托盘菜单；独立 Wayland 合成器需有支持 StatusNotifierItem 的状态栏／托盘和通知服务。

### 5. 更新程序

先等待当前任务结束，再从托盘退出应用，然后在源码目录执行：

```sh
git pull --ff-only
./build.sh
install -Dm755 dist/hoyo-center \
  "$HOME/.local/bin/hoyo-center"
```

再从应用菜单启动即可，原有配置和缓存会保留。更新器负责游戏文件管理，**不包含 Wine／Proton，也不负责 Windows 游戏的运行环境配置**。

## 构建与验证

需要 Go 1.27.3+ 与上述 MyGo Linux 运行库。

```sh
./build.sh
go test -mod=mod ./...
go vet -mod=mod ./...
```

构建产物为 `dist/hoyo-center`。Go 源码位于 `internal/updater`、`internal/launch`、`internal/account` 和 `internal/desktop`；MyGo 使用原生 GPU UI 而非 WebView。测试只使用临时目录、本地 HTTP 和可控替代进程，不下载或修改真实游戏资源。迁移期保留的 Rust/GPUI 源码仅用于对照，不参与新构建。

## 数据与兼容

下载与预下载缓存默认统一存放在 `~/.cache/hoyo_center/`：`chunks/<游戏>/<版本>/<区服>/` 保存分片与资源包，`update-temp/` 和 `full/` 保存下载暂存。首次安装的事务暂存目录仍留在目标磁盘，避免跨盘发布；安装恢复记录不会作为缓存清理。可通过 `config.json` 的 `cacheDir` 指定其他缓存根目录；已有显式 `spoolDir`、`tempUpdateDir`、`fullDir` 配置仍受支持。

`games.json`、`config.json`、游戏目录、缓存、安装恢复记录和日志均不纳入 Git。迁移后的构建与运行只使用 Go，不执行旧 Rust 或 Python 后端；尚保留的 Rust 源码用于迁移对照。既有缓存与旧安装恢复记录的兼容支持仍保留。

官方元数据快照保存在 `hoyo-center-core/tests/fixtures/hyg-cn-1.0.0/`，不含游戏资源分片。旧 HoyoDown 后端的 MIT 许可声明保存在 `licenses/HoyoDown-MIT.txt`；`docs/maestro-archive/` 仅是历史归档，不是当前运行或构建指南。

## 开源协议

本项目原创代码采用 [MIT License](LICENSE)，版权署名为 `Copyright (c) 2026 busyoGG`。允许使用、修改、分发及商用，分发时须保留版权声明和许可文本，软件按原样提供，不作担保。

第三方代码保留各自的许可证与版权声明：`vendor/gpui` 使用 [Apache-2.0](vendor/gpui/LICENSE-APACHE)，旧 HoyoDown 衍生代码的原始 MIT 声明见 [licenses/HoyoDown-MIT.txt](licenses/HoyoDown-MIT.txt)。游戏图标、横幅、应用图标及官方元数据不因本项目采用 MIT 而被重新授权，相关权利归各自权利人所有。
