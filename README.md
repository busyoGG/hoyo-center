# 米哈游游戏增量更新器（Linux）

游戏本体保留在配置的安装目录，源码仓库不包含游戏资源、下载缓存或个人路径配置。

## 界面外观

界面保留原有深蓝配色、绿色更新卡片与紫色预下载卡片。仅应用菜单和侧栏的米游社兔子图标改为薄荷青底、深靛蓝线条、白色兔脸；这是非官方改色版本，素材来源与处理记录见 `gui/assets/app/source.json`。本项目不是米游社官方客户端。

详情页横幅使用四阶超椭圆角（72px 过渡范围），保留原有图片比例、标题叠加与底部渐隐；GPUI 0.2 通过页面底色角部遮罩绘制轮廓，不使用普通圆弧圆角。

## 初始化本机配置

首次克隆后复制 `config.example.json` 为 `config.json`、`games.example.json` 为 `games.json`，再设置已有游戏路径；未安装的游戏保持空路径。构建 Go：`cd HoyoDown && go build -o ../hoyodown ./cmd/hoyodown`；构建 GUI：`cargo build --release --manifest-path gui/Cargo.toml`。

本仓库跟踪 `HoyoDown/` 源码及本地修改，不是仅记录一个子模块指针。原有嵌套 Git 历史保留在本机；上层仓库不修改其提交或远端。

## 改哪里

1. games.json：改游戏目录 / config.ini 路径。
   - 每项字段：code（hk4e/hkrpg/nap/bh3）、name、config、dir。
   - 程序从 config 读 game_version 作为当前版本；从 dir 就地增量更新。
2. config.json：改全局设置。
   - region: 当前是 cn。
   - sophonRegion: 当前 CNREL。
   - threads: 下载线程，默认 4。
   - spoolDir: 分片缓存目录，默认 /home/busyo/Dev/hoyo-updater/chunks。
   - tempUpdateDir: 更新中的临时文件目录，默认 /home/busyo/Dev/hoyo-updater/update-temp。
   - fullDir: --full 整包下载目录，默认 /home/busyo/Dev/hoyo-updater/full。

不使用系统 /tmp。所有下载中间文件都留在项目文件夹里。

## 内存安全 + 断点复用

分片不再整体进内存：

- 缓存按 `chunks/<游戏代码>/<目标版本>/<区域>/` 隔离；完整分片直接复用，未完成的 `.chunk.part` 使用 HTTP Range 续传，不支持 Range 时安全重下。
- 后台检查发现当前任务有至少 128 个完整分片时自动打包；预下载完成后也会打包。采用不重复压缩的 `resources-*.pack` 和 `index.json`，索引记录游戏、版本、大小、分片偏移与完成状态。
- 首次整理逐项校验内容；包和索引安全落盘后才移除已收纳分片。旧根目录缓存可直接复用，未归属本次任务的分片和残缺分片不会清除。打包时需要额外的临时磁盘空间，空间不足保留原缓存。
- 日常状态检查核对官方版本标识、索引和包的大小、修改时间、变更时间、文件标识，不再逐片读取全量资源；包发生变化则重新核验，损坏或缺失不算已下载。真实更新仍逐项校验解压后的大小与 MD5。
- 下载、解压、校验及包内读取均使用有界流式缓冲；仅正式更新成功后清理本次游戏、版本、区域的缓存与临时目录，不清空共享根目录或其他游戏缓存。

## 当前识别到的游戏

| 游戏 | code | 当前版本 | config.ini |
|---|---|---|---|
| 原神 | hk4e | 7.2.0 | /home/busyo/Games/Genshin Impact/Genshin Impact Game/config.ini |
| 崩坏：星穹铁道 | hkrpg | 4.7.0 | /home/busyo/Games/Star Rail/Game/config.ini |
| 绝区零 | nap | 3.3.0 | /home/busyo/Games/ZenlessZoneZero Game/config.ini |
| 崩坏3 | bh3 | 9.1.0 | /home/busyo/Games/Honkai3rd/config.ini |

先确认最新版本号能查到，再决定是否真正更新。

## 用法

在 /home/busyo/Dev/hoyo-updater：

    # 1. 预览（不写游戏目录）
    python3 update.py

    # 2. 只更新崩坏3
    python3 update.py --game bh3

    # 3. 真正执行
    python3 update.py --apply

    # 4. 强制整包下载到 fullDir 再覆盖
    python3 update.py --game bh3 --apply --full

--apply 才会写游戏目录。成功后会把 config.ini 的 game_version 改成新版本，并先备份为 config.ini.bak。

## 仅下载资源（不安装）

- 已安装游戏：预下载官方下一版本的增量资源，不自动选择预下载版本进行正式更新。
- 未安装游戏：同一个预下载入口获取整包，优先官方预下载分支，没有时缓存当前正式版；界面明确标注来源，不把正式版冒充下一版本。
- 整包覆盖官方清单中的本体及全部资源分类，不生成运行元数据、不创建游戏安装目录、不登记路径或版本。首次安装是否受支持与资源缓存分开判断。
- 整包缓存位于 `chunks/<游戏>/<版本>/<区域>/full/`，保留断点续传、校验、自动打包、已下载状态及后台交互。安装引擎直接读取此目录中的包和旧分片，按确认计划的 URL、大小和 MD5 逐项验证，缺失或损坏时才走续传下载；不展开整包副本，不修改源缓存。
- 首次安装暂不支持的游戏在下载卡片和下载确认前明确警告：下载完成不会解锁安装，不能将资源缓存视作已安装或可启动。星布谷地国服 1.0.0 已接入官方整包安装；不猜测生成语音记录，首次运行仍可能需要游戏内更新，启动兼容性未实测。
- CLI 预检：`python3 update.py --game hyg --predownload`；加 `--apply` 才真正下载资源。GUI 使用紫色「版本预下载」卡片，无需选择空目录。

## 从预下载资源安装

星布谷地国服 1.0.0 和原神国服已验证版本可在详情页下方选择安装文件夹：主按钮选择父文件夹，安装到其下的官方命名子文件夹（星布谷地为 `PetitPlanet Game`，原神为 `Genshin Impact Game`）；“选择空目录”直接使用所选文件夹。两种入口均为文件夹选择器，选择后只预览版本与空间、不立即创建目录，两次确认后安装。已下载时显示“选择位置并从缓存安装”；资源包及旧分片会直接复用，缺失或损坏才补下。已有文件不会被覆盖，校验和路径登记成功后才显示完成；失败可显式重试。游戏内热更新与首次启动兼容性不在离线安装验证范围内。

默认安装子目录名取自官方 `getGameConfigs` 的 `installation_dir`：星布谷地 `PetitPlanet Game`、原神 `Genshin Impact Game`、星铁 `Star Rail Game`、绝区零 `ZenlessZoneZero Game`、崩坏3 `Honkai Impact 3rd Game`。命名调整不扩展首次安装支持范围，不重命名已有目录、不修改旧确认计划；需要新默认名称时重新选择父文件夹生成预览。

## 注意

- 默认不更新 pkg_version / .version，只更新游戏文件与 config.ini。
- 若出现官方 game ID，会被日志脱敏，不会打印。
- HoyoDown 源码在 HoyoDown/，已打补丁使增量更新请求带 tag=旧版本。
- 二进制 hoyodown 已构建好；改 Go 源码后需重新 go build -o ../hoyodown ./cmd/hoyodown。
