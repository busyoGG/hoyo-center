# 着色器预热任务（实验功能）

支持已提取的 D3D11 普通 VS／PS／CS 字节码与真实阶段配对归档；已接入 Go 任务、MyGo 实验页及显式启用后的启动前校验。**这不表示五款游戏都已完成预热验收。** 逐款证据见 [进度记录](shader-all-games-progress.md)。

绝区零只走 D3D12，尚缺完整 PSO／真实根签名输入；核心层拒绝 D3D11 替代。自动资源提取与依赖合规分发仍未交付，研究工具不能直接当发布组件。

## 1. 构建与准备

验证环境：AMD RX 7900 XT＋Mesa RADV。需要 systemd 用户会话、Xvfb/xauth、strace、vulkaninfo、MinGW 和已安装的 Proton，不自动下载依赖。

探针交叉编译：

    x86_64-w64-mingw32-gcc -Wall -Wextra -Werror -O2 tools/shader-probe/stages/compile_pairs.c -o /path/to/compile_pairs.exe -ld3d11 -ldxgi -lole32
    go build -mod=mod -o dist/hoyo-center .

无 GUI 工具可用 go build -mod=mod -o dist/shader-prewarm ./cmd/shader-prewarm 构建。Proton 须包含 files/bin/wine 和 files/lib/wine/dxvk/x86_64-windows/{d3d11,dxgi}.dll。任务使用所选方案原装工具、独立 Prefix，不执行方案脚本、不编辑方案。

## 2. 输入与运行

归档含 pre-raster-chains.txt 和 SHA256.dxbc。普通行如 vs=SHA256、ps=SHA256、cs=SHA256；特殊组合如 vs=SHA256 hs=SHA256 ds=SHA256 或 vs=SHA256 gs=SHA256，也支持 VS＋HS＋DS＋GS 链。必须依据真实变体配对，不随机拼接；任务逐文件核对哈希。

    dist/hoyo-center --shader-prewarm --game hk4e --archive /path/to/archive --probe /path/to/compile_pairs.exe --game-version 7.2.0

--game 支持 hk4e／bh3／hkrpg／hyg；--profile 选择对应游戏方案，留空使用默认 Proton 方案。版本须与归档一致。

--inventory /DXBC目录 会写入普通阶段清单并列出待配对特殊阶段，不是只读检查，也不代表预热完成。不要修改运行中任务输入。

## 3. 资源限制与验收

- DXBC 归档在 ~/.local/share/hoyo-center/shaders/ 下，驱动缓存在 ~/.cache/hoyo_center/shaders/ 独立任务目录；身份包含游戏版本、归档、原装工具、探针、GPU／驱动。
- 单核、单编译线程、1500 MiB 内存上限，每批32项、单步180秒；可用内存低于6 GiB、GPUActive较单步基线上升2 GiB或监测失效时只停自己的任务。GPU内核分配不完全受cgroup约束。
- Ctrl+C／界面取消只清理任务自己的进程与Prefix。失败或取消不发布可用标记，不自动启用。
- 每批新进程从空可写缓存复验，同时检查只读打开与库哈希。未命中先补编译；新版可校验真实缓存快照并在两轮之间合入候选库，随后整库重验，不把进度或队列结束算作命中通过。
- 主缓存和驱动内建辅助缓存分别留存计数。零顶点／零实例间接绘制只触发管线准备，不执行提取的游戏Shader逻辑，不代表完整游戏管线覆盖或长帧改善。

新版按轮保存 verification-evidence-N/、verification-round-N.json 和快照凭据，不覆盖旧证据；运行中的老进程不会因重建自动获得新能力。

## 4. 恢复与检查

原参数加 --resume-verification /任务目录，恢复已完整冷编译且未发布的任务；须匹配身份、批次、字节码及工具，不能并行另一预热任务，也不能替换输入冒充原任务。

原参数加 --check-library /任务目录，只读核对已发布库当前身份与完整性，不执行Wine、不创建Prefix、不改缓存、不启用。缺少完整性清单的旧结果不能直接视为可用。

## 5. MyGo 与启动接入

实验页支持选择归档／探针、运行、取消、刷新已发布任务和检查状态。只允许已发布任务经当前身份校验后两步确认启用；确认期间方案变化须重确认。真实环境下完整点击与游戏读库证据仍需验收。

启用保留手动Mesa／DXVK路径，映射副本拒绝覆盖已有文件。启动前重新核对游戏、归档、驱动、工具和副本；失败在会话落盘、后台服务启动前拒绝本次启动。读库环境仅作用游戏主命令。无显式启用记录时不检测驱动、不创建启用目录、保留原启动行为。

停用仅撤销方案启用记录，不删用户缓存或映射副本。真实游戏读库与长帧观察须先征得用户同意，不自动启动游戏或录制。

## 只读归档预检

dist/hoyo-center --shader-prewarm --check-archive /归档目录 只读取任务清单、字节码哈希与真实阶段；不会写inventory、读取驱动、运行Wine或创建任务。拒绝字节码链接及声明阶段不匹配。此检查不证明驱动编译或缓存命中。


## 绝区零计算 PSO 子集
正式 CLI 与 MyGo 任务页现支持选择 emit_compute_roots.py 生成的目录（roots.json、list.txt、dxbc/）及 compile_compute.exe。使用所选方案原装 VKD3D 的 d3d12.dll／d3d12core.dll 和 DXGI，独立 Prefix／缓存，不修改方案。
身份包含根签名清单、程序与工具／驱动身份；复验整库单批，取消／失败不发布。ready 仅表示这份计算归档通过；coverage 明确不含图形 PSO／运行时特殊绑定，nap 显式启用入口仍关闭，不代表整款游戏完成。
