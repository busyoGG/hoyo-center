# 原神着色器预热：本机缓存接入验证

## 范围与状态

已完成合成 Vulkan 机制验证，以及本机原神 7.2 真实 DXBC 样本的跨进程只读缓存验证。未启动游戏，未修改现有 Prefix、游戏文件、启动方案或真实缓存。研究输出均在 /tmp；项目新增可复现研究工具，尚未接入 GUI，也未部署真实预热库。

## 本机事实

- Vulkan 实际设备：AMD Radeon RX 7900 XT，Mesa RADV NAVI31；Mesa 27.0.0-devel，git-7866a3d4e5。不是 NVIDIA。
- 原神方案使用 dwproton。其 DXVK DLL 内版本字符串为 v3.1.1-198-g829e377d2d5cf4b-pcos。
- 方案配置了 DXVK_STATE_CACHE=1 与 DXVK_STATE_CACHE_PATH=/home/busyo/Games/WineSpace/ShaderCache/。
- 该目录有旧 YuanShen.dxvk-cache；仅文件存在不能证明当前版本仍读取它。
- 当前 DLL 包含 DXVK_SHADER_CACHE 与 DXVK_SHADER_CACHE_PATH；未找到旧 STATE_CACHE 环境变量字符串。是否重配置需结合实际运行版本确认，未自动迁移。
- 本机已有 ~/.cache/mesa_shader_cache_db；方案本身未设置 MESA_SHADER_CACHE_DIR。umu/Proton 启动时是否追加缓存环境仍待确认，不能仅凭启动器环境推定最终路径。

## 源码依据

- DXVK shader cache：<https://github.com/doitsujin/dxvk/blob/master/src/dxvk/dxvk_shader_cache.cpp>。
  getDefaultFilePaths 读取 DXVK_SHADER_CACHE_PATH；未设置时按平台默认目录选址，并根据程序路径生成缓存文件身份。同目录不代表不同 exe 使用同一 DXVK 缓存文件。
- Mesa disk cache：<https://gitlab.freedesktop.org/mesa/mesa/-/blob/main/src/util/disk_cache.c>。
  MESA_DISK_CACHE_COMBINE_RW_WITH_RO_FOZ=1 启用只读 Fossilize 库与普通可写缓存并用。
- Mesa Fossilize：<https://gitlab.freedesktop.org/mesa/mesa/-/blob/main/src/util/fossilize_db.c>。
  MESA_DISK_CACHE_READ_ONLY_FOZ_DBS 接受逗号分隔库名，读取成对的 NAME.foz 和 NAME_idx.foz。库名在实际生成的 mesa_shader_cache_sf 子目录中解析，不假定根目录文件可直接读取。
- 公共源码是机制参考；实际安装库 strings 确认支持上述变量，下面的运行测试验证本机行为。

## 最小实测

临时目录：/tmp/hoyo-shader-probe-EoPT2J/。

probe.comp 为自制计算着色器，probe.c 选择 AMD 独立 GPU，用 48 个 specialization constant 值创建计算管线。使用 vkCreateComputePipelines，未提供应用层 VkPipelineCache。各次测试均启动全新进程，不执行游戏代码。

1. 在临时 prewarm 根设置 MESA_DISK_CACHE_SINGLE_FILE=1，生成 foz_cache.foz 与 foz_cache_idx.foz。
2. 将两文件成对复制为临时 warm 根对应子目录中的 hoyo_prewarm.foz 与 hoyo_prewarm_idx.foz。
3. 新进程设置 MESA_SHADER_CACHE_DIR 为 warm，MESA_DISK_CACHE_COMBINE_RW_WITH_RO_FOZ=1、MESA_DISK_CACHE_READ_ONLY_FOZ_DBS=hoyo_prewarm，取消单文件可写模式；保留普通可写缓存行为。
4. 再以 MESA_DISK_CACHE_DATABASE=1 重做，验证数据库可写缓存也能与只读库共存。

| 测试 | Mesa 统计 | 创建 48 个管线的 CPU 时间 | wall 时间 |
| --- | --- | --- | --- |
| 空多文件缓存 | hits 0 / misses 48 | 0.043141 s | 0.039886 s |
| 多文件可写＋只读预热库（含 strace） | hits 96 / misses 0 | 0.003769 s | 0.007197 s |
| 空数据库缓存 | hits 0 / misses 48 | 0.075979 s | 0.073277 s |
| 数据库可写＋只读预热库 | hits 96 / misses 0 | 0.002229 s | 0.002246 s |

Mesa 的 96 次命中是内部查询次数，不是 96 个不同管线，也不能直接作为游戏缓存键重合率。这里只证明这批测试管线无磁盘缓存未命中。样本小、单轮结果，不作为性能承诺。

strace 记录两个预热文件以 O_RDONLY 打开；库文件校验未改变。warm-db 未产生 mesa_cache.db / mesa_cache.idx 条目文件。冷数据库则产生了这些文件。

## 路径方案

- 保留现有 DXVK 目录和旧文件，不删除、不搬走、不假装新 DXVK 已读取旧文件。
- 字节码归档放 ~/.local/share/hoyo-center/shaders/；不供游戏运行直接读取。
- 预热生成使用 ~/.cache/hoyo_center/shaders/ 下的独立任务目录。
- 对 Mesa，在最终生效的可写缓存根对应只读缓存目录中部署配对预热文件，保持驱动创建的目录布局；游戏继续写其原有可写后端。
- 不能只设置独立预热根然后声称保留了原可写路径；MESA_SHADER_CACHE_DIR 同时影响可写与只读库寻址。本次只验证临时根，实际游戏根尚未确认与部署。
- 用户已有 MESA 环境配置优先，启用时只合并只读库配置，不自动切换可写后端。
- NVIDIA 的 __GL_* 规则应作为另一后端单独验证，不能应用于本机 RADV。

## 后续验收

先核对当前原神资源格式与 AnimeStudio 提取支持；取得真实 DXBC 后，以独立 Prefix 和相同 DXVK 做 D3D11 预热。验证跨进程缓存读取、创建着色器与图形管线编译的差别，以及不同程序名/选项产生的键差异。最后经用户同意才进游戏测帧时间；不能把当前合成计算测试当成原神预热成功。

## 原神 7.2 真实资源与 DXBC 实测

本机 config.ini 版本 7.2.0。StreamingAssets/svc_catalog 是约 202 KB 的 ShaderVars 路径文本，不是 DXBC 归档，也不是资源块偏移表。基础 AssetBundles/blocks 共 2,041 个 .blk（约 57.48 GiB），Persistent 热更新块共 373 个（约 1.05 GiB）。不能只读 svc_catalog 就宣称已获得所有变体。

AnimeStudio 来源 https://github.com/Escartem/AnimeStudio ，实际提交 76234e9f6f5a839504f41f9612719529fe2309a5。当前 .blk 内是 Blb3 bundle，资源解压后能读取标为 Unity 2017.4.30f1 的 SerializedFile。上游项目目标 net9.0/net10.0，本机 .NET 9 构建需覆盖 TargetFrameworks=net9.0；预置 Ooz DLL 是 PE，Linux 不能直接加载，改为从同一源码构建 libooz，并以 AnimeStudio.Ooz.dll.so 名称供临时提取器加载。

- 按体积取前 80 个基础块和前 80 个热更新块试读，在基础块 00/03111883.blk 发现 7 个 classID=48 的 Shader 对象。
- 从这些对象中检出 674 份去重 DXBC：470 个像素 Shader（stage 0）、204 个顶点 Shader（stage 1），字节码合计 3,188,404 字节。检查容器长度、chunk 偏移与 SHDR/SHEX 阶段，再由真实 D3D11Create*Shader 验证可用性。
- 另读完其余 293 个热更新块；本次所读全部 373 个热更新块中未发现 classID=48/72 的对象，读取错误计数为零。这不证明热更新永远没有着色器，也不证明其他 classID、外部资源或 SVC 引用已全部覆盖。
- 整理后的提取器按 bundle 回调释放资源，重新处理目标块得到同一组 674 个 SHA-256 文件名。没有将游戏字节码、第三方源码或二进制放进仓库。

### 同款 DXVK 的冷／暖缓存对照

以启动方案实际指定的 /usr/share/steam/compatibilitytools.d/dwproton 为来源，复制其 dxvk/x86_64-windows/d3d11.dll 与 dxgi.dll 到临时工具目录，Wine 也来自该 Proton。版本日志确认为 v3.1.1-198-g829e377d2d5cf4b-pcos。另一个用户目录下的同名 dwproton 包含不同 DXVK，不将该包的初步结果纳入本机同款对照。

临时 D3D11 工具只创建 Shader，不调用 Draw/Dispatch。强制 native d3d11/dxgi；关闭 DXVK 自身持久 Shader 缓存，隔离 Mesa 层效果。独立 Prefix，全新缓存根，筛选实际 AMD GPU。生成阶段使用单文件后端，将配对 foz 复制成 hoyo_prewarm；读取阶段使用数据库可写缓存与只读库合并。

| 新进程测试 | Create*Shader | RADV 磁盘缓存统计 |
| --- | --- | --- |
| 空缓存生成 | 成功 674 / 失败 0 | hits 0 / misses 674 |
| 空可写库＋只读预热库 | 成功 674 / 失败 0 | hits 1157 / misses 0 |
| 测试程序改名为 YuanShen.exe＋另一空可写库＋同一只读库 | 成功 674 / 失败 0 | hits 1157 / misses 0 |

改名测试中的 YuanShen.exe 是自制探针副本，不是真实游戏。只排除了这组创建路径中 exe 名称导致缓存不共享的现象，没有模拟游戏特定配置。1157 是 Mesa 内部查询次数，不是不同着色器数，不能当作游戏命中率。

strace 确认预热库及索引以 O_RDONLY 打开；读取前后 SHA-256 相同。RADV 数据文件 991,452 字节、索引 74,064 字节。新建可写库没有产生 mesa_cache.db/mesa_cache.idx 条目文件；初始化还会枚举 llvmpipe 并创建少量额外文件，不将其当成 AMD 着色器结果。

研究目录：/tmp/hoyo-shader-extract/。仓库工具的独立重跑目录：/tmp/hoyo-shader-repro-cache-2/；该次仍得到冷 674 未命中、暖 0 未命中，674 份全部创建成功。工具入口见 tools/shader-probe/README.md。

### 必须补齐的编译完成判据

对相同 674 份 DXBC，若 Create*Shader 后立即释放设备退出，虽返回全部成功，冷缓存却只记录到 214 次未命中；等待 3000 ms 后再释放，本组样本记录到 674 次。这证明 DXVK 的后台编译不能用 Create*Shader 成功数作为完成量，也不能直接把固定等待当成正式实现。

源码参考 doitsujin/dxvk 的 069a0ce158b54319d29efdf89d847346624755d4：registerShader 将单 Shader library 加入后台队列，支持 graphics pipeline library 的设备可预先编译；stopWorkers 会停止取队列并 join 已在执行的任务，不保证未开始任务都完成。正式大批量预热需要可观测的队列排空／完成握手，再原子发布库；3000 ms 只服务此次受控样本，不能用于 GUI 的“预热完成”。该源码是机制参考，不声称与本机 pcos 分支逐行一致。

### 当前结论与后续

第一关通过：这批真实原神 DXBC 在同款 DXVK / RADV 下可生成并由新进程只读命中驱动库。仍未证明已覆盖全部游戏着色器，未验证游戏运行时特殊选项、完整管线组合或长帧改善。创建单 Shader 库不等于提前完成游戏的所有管线链接。

下一步先补完整资源定位与可靠编译结束判据，再做正式 Go 工具/任务和启动配置接入；实际游戏长帧对照需另行征得用户同意。研究提取器用 C# 调用 AnimeStudio，仅是开发验证工具，主应用仍为 Go/MyGo，不新增运行时依赖。AnimeStudio 的原生 Ooz 文件头是 GPL-3.0-or-later，且当前 NuGet 依赖有漏洞警告；正式依赖与授权方案需单独确定，不直接把整套工具塞进 MIT 应用。

## 第二轮：全部 .blk 扫描与后台编译排空

### 资源扫描范围

将全部 2,041 个基础 .blk 逐 bundle 读取，结合上轮已读完的 373 个 Persistent 热更新块，共覆盖本机当前 2,414 个 .blk。基础文件合计 61,713,428,543 字节。基础扫描遍历 19,721,175 个对象，找到 1,857 个 Shader / 23 个 ComputeShader 对象，读取错误为零。含着色器的基础资源块共 27 个。热更新块本次版本中未检出这两类对象。

取得 104,202 份 SHA-256 去重 DXBC，合计 1,153,904,884 字节；像素 86,187、顶点 17,059、细分求值 636、细分控制 183、计算 136、几何 1。原始容器匹配数 126,411（含重复）。归档都留在 /tmp/hoyo-shader-full-scan/dxbc，不进入仓库。扫描仍限定 .blk 中的 Shader/ComputeShader 对象，不声称已覆盖外部存储、其他对象类型或全部 SVC 引用。

研究提取器新增 --scan YuanShen_Data，自动枚举基础和热更新目录，输出 inputs.json / summary.json 标明范围；不启用 split 合并或依赖自动写入。重新验证 CLI 能从临时目录中的样本链接得到同一组 674 份 DXBC。

### 编译排空接口验证

本机 DLL 版本字符串中的上游 commit 829e377d2d5cf4b07455412fcabed66a1bf4390c 可从 doitsujin/dxvk 检出。基于此版本构建临时研究版，而不是使用当前最新源码猜测 ABI。新增 HoyoQueryCompilerTasks 导出，仅从由同一 DLL 创建的 ID3D11Device 读取 PipeTasksDone / PipeTasksTotal。补丁不修改编译、着色器代码或缓存键；pcos 下游的其他补丁未完整复刻，不能称为用户 DLL 的逐字节副本。

在提交完一批所有 Create*Shader 后抓取总任务数，轮询直到已完成等于该固定总数，才释放设备。查询失败、总数变化、无任务或 120 秒截止返回非零；截止时间只用于失败，不会被当成成功。不会在原装 DLL 上通过偏移或内存布局强行读取。

674 样本冷测从 completed=276 / total=674，等到 674 / 674 后退出，整个创建和排空约 0.288 秒，无固定 3 秒等待；另一次脚本冷测从 205/674 开始，终点相同。原装 DLL 使用 --query 明确输出 COMPILER_QUERY_UNAVAILABLE 并返回 4，不会退回计时后伪报排空。

### 全量冷／暖对照

按 Shader 阶段和 SHA-256 排序，每进程最多 4,096 份，26 批依次处理。这是为了限制 DXVK 的 Shader 常驻内存，不保留十万 Shader 在同一设备中。生成阶段所有批次都确认队列排空，进程返回零，没有 Shader 创建或驱动错误日志。

| 路径 | 创建成功 / 失败 | 编译任务排空 | RADV 磁盘统计 |
| --- | --- | --- | --- |
| 研究版＋空缓存生成 | 104,202 / 0 | 26/26 批确认 | hits 0 / misses 103,353 |
| 研究版＋新可写库＋只读预热库 | 104,202 / 0 | 26/26 批确认 | hits 206,165 / misses 0 |
| 用户原装 pcos DXVK＋另一新可写库＋同一只读库 | 104,202 / 0 | 原装无查询接口；本轮按样本等待参数读取 | hits 206,165 / misses 0 |

最后一行是自制工具读取，不是真实游戏运行；原装 DLL 不具有排空接口，不声称对其执行了同样的完成握手。其逐批磁盘统计与研究版重读一致，证明这组已走到的 Shader 创建路径可共享缓存。原装版仍为 v3.1.1-198-g829e377d2d5cf4b-pcos，未被替换。

RADV foz 数据 387,793,714 字节，索引 12,661,136 字节，合计 400,454,850 字节（约 381.9 MiB）。研究版和原装版读取前后预热文件哈希均未改变。全量冷测 26 批 wall 合计约 150.5 秒（含 Wine 启动，不包括提取与构建）；不据此承诺真实游戏性能。

冷 miss 数比 DXBC 数少 849，不能把二者等同。820 份几何／细分阶段缺少配套顶点阶段，DXVK 的 canCreatePipelineLibrary 不会为它们单独生成完整预光栅库；另有 29 份顶点 Shader 未观察到独立驱动缓存查询，可能与位置输出／编译键合并等条件有关，未逐条完成归因。零暖 miss 不代表这 849 份已被驱动预编译。必须通过正确阶段配对与实际选项继续核实，不能随意拼接阶段，也不能把“任务已处理”改称“所有游戏管线已预热”。

复现产物：/tmp/hoyo-shader-query-full/（研究版全量冷/暖、results.json / warm-results.json）、/tmp/hoyo-shader-stock-read/（原装读取）、/tmp/hoyo-shader-query-script-check-2/（脚本独立重跑＋strace）。复现源码与版本固定补丁在 tools/shader-probe/。

本轮完成的是 .blk 范围扩展与研究工具排空握手，不是 GUI 上线。正式应用若使用额外预热 DLL，需要与所选兼容工具的版本／构建选项配对；不同 Proton 或驱动应生成不同库，不能无条件跨版本复用。未改游戏文件、用户 Prefix、真实缓存目录或启动方案，未启动真实游戏。

## 恢复研究：新格式阶段配对（离线）

窗口即时回放／捕获链路导致的 GPU 内存异常独立处理后，按用户要求恢复研究源码。原有游戏配置、Prefix、DXVK 与缓存不变，未恢复临时绕过设置。工作目录改为 `~/.local/state/hoyo-center/shader-research/`，不再只依赖会被清理的 `/tmp`。本轮没有启动 Wine／Proton／Vulkan 探针、录制或真实游戏。

### 新格式布局

类型哈希 `8EA866E8248B6A3228054C208F671D38` 虽声明 Unity 2017.4，包含 additional 标志、程序哈希、依赖索引、分离的全局／局部关键词、64 位 requirements、实例结构缓冲表，以及仍未解释的 16 字节尾部。Pass 还包含三个额外程序槽，保留内容但不猜名称。

将 Pass 的额外数据视为固定 12 字节尾部只会让小对象偶然通过，已弃用，当前按三个程序表读取。上游 Shader 构造函数会吞掉 EndOfStreamException，曾造成“未抛异常即成功”的假象；研究补丁改为报告异常，以实际元数据、引用和 DXBC 校验为准。

另一个关键是 dependent blob index：部分变体的代码长度为零，但明确引用另一条字节码。例如 Terrain VS blob 117 引用 116；接通这层后，不再误报为 DXBC 缺失。

### 单块实测结果

输入是本机原神 7.2 基础资源 `AssetBundles/blocks/00/06939758.blk`。

- 65 个新格式 Shader 的阶段元数据读取完成，0 解析异常；包含约 161 MiB 的最大对象。
- 24,900 条 D3D11 阶段引用全部解析到有效 DXBC，引用边界与真实阶段检查通过。
- 按同一对象／SubShader／Pass、全局关键词、局部关键词和 tier 精确匹配，共 2,974 组 VS／HS／DS／PS 组合，去重为 1,598 组字节码组合，涉及 2 个 Shader 对象。
- 配对覆盖该块全部 196 份去重细分字节码：HS 16、DS 180；上下游输入／输出及 HS／DS 补丁常量通过检查。生产者可输出更多数据，深度 Pass 的 PS 也可没有输入，不能要求签名数组完全相等。
- 解析单元限制 1500 MiB、配对限制 700 MiB，均禁用 swap、限制为一个 CPU 配额。本轮配对运行约 1.8 秒、峰值约 402 MiB。限制不保证其他资源块都能在同一额度内处理。

工具及固定上游补丁见 `tools/shader-probe/stages/`；本地产物为 `stages-output/objects/`、`stage-pairs/pairs.json` 与去重 DXBC，不入库。

**对象尾部仍有未解释数据，不能称为完整 Shader 格式支持；本轮只是离线阶段配对，不代表实际管线创建、驱动预热或游戏内卡顿改善。** 下节记录后续全量配对结果。

## 2026-12-04：全量离线阶段配对闭环

仍不运行 Wine／Proton／Vulkan、不启用录制，不改启动方案、Prefix、游戏资源或现有缓存。产物保存在独立持久研究目录，未接入主程序。

### 完整性与内存限制

- 扫描全部 2,414 个基础＋热更新块。初次扫描 1,856 Shader、23 ComputeShader；三处出现受限托管堆的 OutOfMemoryException，不能记为零错误。
- 10119056.blk 单独重跑成功，读取 3 Shader，其中两份对象初扫已读到；按输入路径＋CAB＋PathID 去重合并后共 1,857 Shader。
- 基础与热更新的 24230448.blk 各有一个解压后 445,421,180 字节 CAB。上游提取器同时保留解压流和 CAB 副本，超过本轮 768 MiB 托管堆额度。研究补丁把超过 64 MiB 的两层流放进显式指定的研究 spool 目录（DeleteOnClose），两处重跑成功，均没有 Shader。未提高总内存上限；补扫峰值约 876 MiB。
- 初次扫描及补扫的 summary 和错误日志分别保留，不把初次错误抹掉。合并重新清点 **104,202 DXBC**：PS 86,187／VS 17,059／DS 636／HS 183／CS 136／GS 1，与先前全量提取完全一致。
- 扫描进程总内存上限 1,500 MiB、无 swap、单核配额；配对进程上限 900 MiB。研究 spool 结束后无残留文件。

### 配对结果

| 指标 | 结果 |
| --- | ---: |
| 校验成功的图形阶段引用 | 448,355 |
| 同 Pass／关键词／tier 且签名匹配的组合 | 15,502 |
| 去重完整字节码链（含 PS） | 5,959 |
| 去重预光栅化链（不含 PS） | 766 |
| VS＋HS＋DS 链 | 765 |
| VS＋GS 链 | 1 |
| 已配对特殊阶段（HS／DS／GS） | 820／820 |
| 不输出 SV_POSITION、已配入组合的 VS | 29／29 |
| 未匹配特殊阶段／引用错误 | 0 |

唯一 GS 属于 miHoYo/Hidden/DebugVertexDensity，已找到同 Pass 的真实 VS／PS；它的输出是 OSG5，检查器支持 stream 0 布局。PS 的 SV_IsFrontFace 等由光栅化阶段产生，不能强求上游 Shader 输出，否则会误报已配对细分链。另一个 Pass 同时包含普通 VS/PS 和细分变体，其中两条普通阶段记录不需要细分配对，单独计数而不误报。

上游 DXVK 的 dxvk_shader.cpp 明确要求：组合中有 GS／HS／DS 时必须有 VS，且最后一个预光栅化阶段必须输出位置。因此 29 份不输出位置的 VS 单独创建时不能获得独立管线库，但在本轮实际配出的链中不再是最终阶段。这解释了旧实验的独立编译缺口，**仍不等于已证明这些链能在驱动中成功编译**。

本地产物：stages-merged/inventory.json、scan-sources.json、stage-pairs-final/pairs.json、coverage.json、pre-raster-chains.txt 及去重 DXBC。源码及补丁在 tools/shader-probe/stages/，资源和产物不入库。

### 下一关与实测结果

用独立研究工具按 766 组真实预光栅化链创建组合管线库，检查实际 Vulkan pipeline handle 非空／编译成功；随后应以原装 DXVK 新进程验证只读库命中。不得用 CreateShader 成功或编译队列排空替代这两项证据。完成后仍需另行验证真实游戏长帧改善。

## 2026-12-04：用户授权与游戏并行验证，组合管线验证未整体通过

用户明确授权并行测试。绝区零保持运行；没有发现 vshot replay。使用新建 pair-validation/prefix、独立 cold/warm 缓存、Xvfb 隔离显示（不暴露到用户桌面）、单 DXVK 编译线程、单核 CPU 配额、1,500 MiB cgroup 内存上限及 90／180 秒超时。不创建交换链，不 Draw、不 Dispatch；没有在 GPU 上执行提取的 Shader。

研究版基于固定上游 829e377d2d5cf4b07455412fcabed66a1bf4390c。HoyoCompilePreRaster 只接收同 DLL 创建的 D3D11 Shader，通过 DXVK 正常管线库入口同步 acquirePipelineHandle，明确检查非空 VkPipeline，再 release。补丁没有绕过 canCreatePipelineLibrary 的合法性判断。诊断补丁增加拒绝原因日志，均未部署到游戏。

### 结果

| 项目 | 实测 |
| --- | --- |
| 全部 766 组逐组调用 | 1 组成功，765 组失败 |
| 唯一 VS＋GS 组合 | 非空管线句柄，冷库 0 hits／2 misses |
| 新研究版进程，空可写缓存＋只读库，重复几何组合 | 非空句柄，4 hits／0 misses |
| 预热库文件 | strace 确认为 O_RDONLY；运行前后 SHA-256 一致 |
| 765 组 VS＋HS＋DS | 均在 DXVK 检查阶段拒绝，未进入该组合驱动管线编译 |
| 拒绝日志 | HOYO rejected stage 2 patch=0 position=0 xfb=0（stage 2 为 Vulkan TCS） |
| 原装 pcos DXVK 对组合库的重读 | **尚未验证** |

研究版元数据中的 HS patchVertexCount 为 0，而 canCreatePipelineLibraryForShader 要求 1～32。样本原始 DXBC 确实声明输入／输出控制点数为 3；此固定上游版本的 IR 元数据转换代码没有给 patchVertexCount 赋值，因此不能简单归因于资源配对错误。该发现只适用于已构建的上游研究版；不能在未核对 pcos 补丁前断言用户原装版本也有完全相同问题。没有通过修改元数据或跳过检查强行报成功。

独立 VS 注册时另外出现 29 条 ExportsPosition 检查拒绝，与此前 29 份无位置输出 VS 相符；它们并不是这 765 组失败的新原因。离线阶段配对仍然成立，但**“820 份都有配对”不等于“820 份都已生成驱动缓存”**。

### 资源与收尾

每 0.5 秒采样总内存、GPUActive／GPUReclaim；可用内存低于 6 GiB 或 GPUActive 高于各轮基线 2 GiB 时，只停止名为 hoyo-pair-probe 的研究 cgroup，不按进程名结束游戏。采样未触发阈值，几轮采样的 GPUActive 最高约 0.42 GiB、可用内存最低约 13.0 GiB（不代表采样间隔内绝对峰值）。独立 Prefix 初始化和构建另受各自 cgroup 上限限制。

研究服务与探针已退出。原装 dwproton d3d11.dll／dxgi.dll 的前后 SHA-256 一致，没有修改游戏 Prefix、启动配置或用户缓存。日志与结构化摘要在持久研究目录 pair-validation/，包括 validation-summary.json、all-cold.log、geometry-cold.log、geometry-warm.log、open-warm.log 和 watch-*.jsonl。

**首轮结论：并行验证可以在本次约束下执行；几何组合在研究版上编译及只读命中通过，细分组合预热未通过，原装 DXVK 组合命中当时未验收。** 后续验证如下。

## 2026-12-04：细分编译及原装 DXVK 自生成缓存闭环

### 研究版元数据修正

IR 的 SetTessControlPoints 定义包含 def、inCount、outCount 三个操作数。SPIR-V 输出顶点数使用 outCount（操作数 2），GPL 的 patchVertexCount 则应读取 inCount（操作数 1）。固定研究版本的元数据转换没有处理这一指令；补上该传递而不绕过 canCreatePipelineLibraryForShader 检查。765 组细分的输入点数分别是 3（503 组）和 6（262 组），不是全部硬编码成 3。

单组成功后扩大到 32 组，再跑全部 766 组：均获得非空 Vulkan pipeline handle。独立研究版新进程读取只读库：1,819 hits／0 misses，文件只读且哈希未变。该项证明研究版本编译机制，但不是最终可部署库。

### 兼容性反例与原装方案

原装 dwproton pcos DXVK 读取修正研究版生成的库，全部 766 组调用完成，但主缓存为 **13 hits／765 misses**。因此研究版与原装的生成路径／缓存键不能直接视为兼容，不部署研究版库；具体键差异未继续拆解，不能只凭版本字符串接近断言兼容。

新增 --stock-zero 研究模式：不加载研究导出、不替换原装 DLL，创建一个 1×1 离屏目标（无窗口／交换链），绑定实际 VS/HS/DS 或 VS/GS，按 DXBC 声明设置 3／6 控制点 patch 或 triangle topology，绑定全零 indirect 参数缓冲区，通过 DrawInstancedIndirect 触发原装 DXVK 管线准备，再等待 EVENT query 与检查错误日志。vertexCount 和 instanceCount 都为 0，提取的游戏 Shader 没有 GPU invocations。它仍提交空工作，并非“完全不调用 Draw”；不把 EVENT 完成当成直接取得 VkPipeline handle 的证据，实际编译缓存查询另由 Mesa 冷暖计数验证。

| 路径 | 结果 |
| --- | --- |
| 原装 DXVK 冷跑 32 组 | 32 完成，无错误，主缓存 0 hits／32 misses |
| 原装 DXVK 扩大到 766 组（复用上述冷库） | 766 完成，无错误，主缓存 51 hits／739 misses |
| 只读库由原装冷库复制；新原装进程＋空主可写库 | 766 完成；主缓存 **1,477 hits／0 misses**；辅助缓存 0 hits／2 misses |
| 仅预置前轮的独立 radv_builtin_shaders 辅助库，再以空主可写库重跑 | 766 完成；主缓存 **1,477 hits／0 misses**；辅助缓存 **5 hits／0 misses** |

只读 RADV 库约 1.3 MiB（含索引），strace 确认 O_RDONLY，运行前后 SHA-256 未变。最后一轮不是“所有缓存完全为空”：显式预置了单独的驱动内建辅助库，主游戏着色器可写库为空。两种条件分别记录，不能隐藏那 2 次辅助 miss，也不能用辅助预置替代主库只读命中证据。

### 资源与结果边界

绝区零保持运行，未发现即时回放。上述多轮采样：GPUActive 最高约 **0.66 GiB**、可用内存最低约 **11.4 GiB**，未触发研究服务停止阈值。所有研究服务退出，原装 dwproton DLL 校验仍与之前一致。没有修改游戏 Prefix、启动配置或现有缓存；各实验共用的是独立研究 Prefix。

产物在 tess-validation/、stock-pair-validation/、stock-pair-self-read/、stock-pair-final-read/；结构化摘要 tess-compatibility-summary.json。复现源码 compile_pairs.c、run_pairs.sh、watch_probe.py；独立补丁 dxvk-tess-metadata.patch 保留根因修正，dxvk-pair-compile.patch 保留研究接口与诊断，未部署到用户兼容工具。

**本关通过：820 份特殊阶段与 29 份无位置输出 VS 的真实配对已被用于成功的研究版组合编译；766 组同样可由原装 DXVK 触发编译并在新进程读取其自生成的只读缓存。** 不表示全部完整图形管线／像素状态组合都已预热，也未验证真实原神进程命中或游戏长帧改善。正式预热优先用目标方案的原装兼容工具生成，而不是假设临时研究版产物兼容。



