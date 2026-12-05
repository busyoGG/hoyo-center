# 全游戏着色器预热：验收清单

目标：Hoyo Center 所管理的原神、星铁、绝区零、崩坏3、星布谷地全部具备真实可用的着色器预热，而不是只显示一个可点击入口。

## 必须完成（尚未全部满足）

1. 每个游戏的基础／热更新资源适配，提取有效着色器与必要阶段／PSO 状态；记录读取失败与覆盖范围，不把扫描成功当完整覆盖。
2. 按实际方案分开 D3D11／DXVK 和 D3D12／VKD3D；原装目标工具生成、可靠完成判定、新进程只读库命中、失败不发布。
3. Go 任务统一进度、取消、资源限制、缓存身份／失效／重建；普通阶段与特殊阶段整合。
4. MyGo 原生入口与可读状态；只在显式启用后将已验证缓存接到启动环境，保留用户缓存路径优先级。
5. 五款逐一验收；测试、构建、实际启动环境构造与只读命中证明，不能用原神替代其他游戏。

## 最新状态（后文保留历史记录）

- 崩坏3：15,790 项／494 批新进程复验完成，70,740 命中、0 未命中，6 份库哈希一致；已验证、未启用。真实游戏读库未验收。
- 星铁：28,642 项／896 批新进程全量复验通过，125,539 次命中、0 未命中，6 份只读库哈希一致；已验证、未启用。证据 sr-real-graphics-final-audit.json。
- 原神：104,119 项／26 个 4096 分组批次第 2 轮新进程整库复验通过，424,321 命中、0 未命中，日志／报告一致、6 份只读库哈希一致。原始 407 批冷日志与旧轮 58,112 项及 1 次未命中证据全部保留；定向补编译后通过。证据 gi-real-graphics-final-audit.json。已验证、未启用。
- 星布谷地：9,992 项／3 批候选归档新进程复验通过，39,891 命中、0 未命中，6 份库哈希一致；未启用。候选归档不代表全部运行时组合。
- 绝区零：354／354 份独立计算程序的普通有效绑定根签名／计算 PSO 全部创建成功；整库单批新进程复验 810 命中、0 未命中，6 份只读库哈希不变。图形 PSO 与运行时空资源／标志资源变体仍未覆盖，不代表绝区零全游戏通过。
- 所有缓存未启用。当前加速：保留 openat 追踪，使用 strace --seccomp-bpf 避免无关系统调用的 ptrace 停顿；再以 Xvfb displayfd 就绪信号替代每批固定 3 秒等待；星铁最近 9 批实测中位耗时 14.2→3.44 秒（约 4.1 倍），未重启任务。后续队列同样采用此优化与 20 线程／20 核／16 GiB 配置。依赖分发许可与真实启动读库验收仍未闭环。

## 历史证据（按时间追加，较早进度不代表当前状态）

原神特殊阶段 766 组任务闭环已通过，但普通阶段任务整合、自动提取、GUI 与实际游戏读取仍待接入。

其余四款使用本机资源只读检查：星铁 ENCR .block、绝区零 mhy1 .blk、崩坏3扩展名为 .wmv 的资源块、星布谷地 .blk，AnimeStudio 对样本 bundle 均可解包。单样本无 Shader 不代表没有 Shader；正在串行全扫。

扫描输入：星铁 12,130 文件约 72 GiB，绝区零 11,470 文件约 61 GiB，崩坏3 840 文件约 32 GiB，星布谷地 1,936 文件约 10 GiB。上限单核／1,500 MiB，输出独立持久目录，不修改游戏。

崩坏3首轮840文件扫描结束，提取13,481份去重DXBC（PS 10,746／VS 2,593／CS 129／DS 8／GS 3／HS 2），3项资源读取错误（零长度解压段、单块额度不足及其后续读取错误）仍待修复，不称完整覆盖。

星布谷地Shader内部实际使用Zstandard而非旧LZ4；已根据0xFD2FB528帧头选择Zstd解压。真实样本成功提取VS／PS且零错误，原先失败扫描已停止，正在hyg-v3重新全扫（50% CPU配额）。已取得947份去重字节码，但有3项读取／解析错误，尚未完整通过。

星铁扫描到325个Shader时发现旧SubProgram布局不匹配，已暂停该旧路径而非继续产生大量无效错误；真实原始对象里有LZ4压缩的DXBC特征（DXBC后续头字段混入压缩token），需要从程序分段表重建，不可直接扫描字串当容器。目前hsr-layout保存3个失败对象与真实样本供定位。

绝区零继续全扫，已读815块、提取1966份去重容器、零读取错误（中间进度，非最终覆盖）。这仅为资源提取，不证明D3D12 PSO预热。独立克隆的vkd3d-proton固定16ff748bd71a8662ac993fdf66f79370357608c4用于只读研究，其缓存保存压缩SPIR-V、驱动blob及PSO兼容哈希，没有完整原始PSO描述，不能直接拿已有vkd3d-proton.cache重建全PSO。

AnimeStudio独立工作树改为允许合法空解压块，并将大块临时解压文件明确写入当前研究目录，避免第三方库默认写在输入文件旁。仓库提取器版本v4记录--game、--list-file、内部LZ4／Zstd解压及诊断；不打包该外部依赖。

绝区零存在 vkd3d-proton.cache，不能把该缓存当完整 PSO 输入，也不能将 D3D11 探针命中冒充 D3D12 验证。VKD3D 的 PSO／根签名及只读库路线仍在研究。

运行目录 ~/.local/state/hoyo-center/shader-research/multi-scan/；每款 inputs.txt、result.log、summary.json 供复核。任务串行运行，当前不启用任何新预热设置到游戏。

## 本轮新增实测（仍未完成全游戏）

- 绝区零11,470文件扫描结束：1961 Shader／106 Compute，82,233份去重DXBC，0读取错误。仅提取成功，仍缺D3D12根签名／完整PSO与读库验证。
- 崩坏3两处失败源块以修正版补读，26,821对象、0 Shader、0错误；没有遗漏新增Shader。普通PS／VS／CS共13,468份已整理为任务归档。少量GS／HS／DS的真实阶段组合仍需处理。
- 星铁程序表已接通LZ4共享字典，4 Shader真实样本提取12份去重DXBC、0错误。全扫得到27,623份去重容器，但123项错误未闭环：大量为合法空Shader（已实测通过空平台表判定），另有资源流误识别与少量程序表未覆盖。15源文件补扫仍5错误，不称完整。
- 星布谷地增加Zstd共享字典识别（字典魔数与frame dictionary ID匹配），原失败样本72 Shader／7 Compute提取444份、0错误。v8全扫进行中，已3497份且暂0错误，待末页统计。
- 通用D3D11任务支持单VS／PS／CS与原特殊阶段归档共用进度、取消、缓存校验；新增--game及游戏身份隔离。崩坏3三阶段真实样本冷编译＋新进程只读验证通过，ready.json保留原始证据；未启用到游戏。首次烟测版本标签8.8.0并非本机版本，不可作9.2.0交付依据，已依据config.ini的9.2.0重新启动全普通阶段任务。
- 编译探针对普通阶段使用零顶点绘制／零组DispatchIndirect，仅触发管线准备，不执行游戏Shader逻辑；全量完成与命中尚待结果，不能由三样本推广。

新扫描日志stdout／stderr分开保存，避免file与append同时写同一文件导致中间诊断被覆盖。最新目录hkrpg-v7、hyg-v8、hsr-retry、bh3-retry；上一版混合日志不作为失败定位的唯一依据。

### 最新全量结果

星布谷地v8扫描1936块结束：752 Shader／48 Compute，10,025份去重DXBC（PS 8609、VS 1063、CS 349、GS 4），零读取错误；普通阶段10,021份归档已备。星铁v9补扫已消除合法空Shader与.resS误识别，15块剩4个Shader布局未识别，都在69ed5fc9b2b6961bd0e25397d9f86353.block，不可忽略；其中一个87.5MB对象程序表／字节码存储需要进一步核对，另3个小对象未确认是否无平台代码。崩坏3全量普通阶段9.2.0任务继续，未完成前不发布全量ready。

仓库全Go测试通过（go test -mod=mod ./...），shader包vet通过，MinGW普通阶段探针-Wall -Wextra -Werror编译通过。上述仅证明工具回归，不替代五款游戏预热与启动读库验收。


### 星铁外部程序引用修复与普通阶段复验（2026-12-04 后续）

星铁剩余4个对象已在同一资源块的重扫中闭环：803 Shader／73 Compute，65,489个有效容器、18,567份去重DXBC、0错误。其中大对象的D3D11平台信息表有13,921条程序元数据、空内嵌代码表，尾部引用13,921个classID=1328319099外部程序对象；外部对象存放压缩字节数组、解压长度与压缩标记。用所属Shader的37,488字节共享LZ4字典解压，13,921条全部得到有效DXBC（2,728份去重）。其余3个对象的完整平台尾部没有程序代码，2个仍有Shader依赖引用；未把它们当成可编译代码。补扫相较原块增加1,550份去重字节码，之前的提取清单不足，已启动全12,130输入v11重扫以检查其他外部引用，不能仅以该块结果宣布全量完成。

复现：stages/sr_platform_tail.py、stages/extract_sr_external.py；生产研究提取入口Extract.cs同步接入尾部结构／引用解析。校验完整数组范围、程序元数据与引用数量、对象类型、解压长度、有效DXBC，不再靠旧Pass布局猜版本。

崩坏3普通13,468份冷编译结束，首次复验batch-0128主缓存出现3次未命中，任务正确失败而未发布ready；源码表明DXVK退出会跳过未取出的后台队列，尚未证明就是本批原因。新增整库复验／定向重编译闭环，最多3轮仍失败则不发布；复验判据升级为所有报告的驱动缓存均零miss（包含辅助缓存）。支持恢复完整冷编译但未发布任务，校验归档、工具与驱动身份并互斥；当前恢复复验在跑，不算成功。

MyGo实验页已接入归档／工具选择、进度与取消；绝区零D3D12仍禁用构建，尚未实现自动提取／显式启用游戏读库。全Go测试与vet通过，不替代界面和逐款验收。


### 独立批次验证修正

只读复验原本允许后续批次复用前批的验证可写缓存，存在掩盖只读库遗漏的风险。现改为每批新进程开始前仅移除任务 warm/mesa_shader_cache_db（不触碰 FOZ）；测试验证只读文件保留、拒绝链接目录。停止旧 resume3 并启动 resume4 从首批重新复验，旧中途计数不作为最终验收证据。prepareReadOnly 每轮刷新任务自己的副本；已发布目录拒绝刷新。恢复入口限制为缓存根直接子目录并拒绝 cold/warm/prefix 链接。

资源 inventory 改写 ordinary-stages.txt，避免覆盖既有 pre-raster-chains.txt 特殊阶段配对清单，新增回归测试。星铁v11仍在全量扫描；本次快照已到3951 Shader／186 Compute、29173去重DXBC、零错误，非最终数。

星布谷地特殊GS所在三块首次阶段布局尝试：253对象可解析、42对象布局失败。此处是阶段元数据解析失败，不推翻已有Zstd字节码提取的零错误；不得把未解析对象跳过并称阶段配对完成。Stages工具允许显式指定游戏类型；需继续针对实际布局／压缩表适配，GI配对脚本不能直接通用。


### 星铁全扫收尾与星布谷地真实阶段表

星铁 v11 全 12,130 输入完成：3,951 Shader／186 Compute，119,475 有效容器，29,173 去重 DXBC，0 读取错误。阶段分布 PS 22,277／VS 6,180／CS 659／DS 35／HS 15／GS 7。29,116 份普通阶段归档已准备，57 份特殊阶段仍需真实配对及编译，不能称全游戏预热完成。

星布谷地三个 GS 源块中 253 个对象的旧 SubProgram 列表为空，但 Player 子程序表有真实引用。Stages.cs 增加 Player 表导出；normalize_hyg_players.py 仅处理有 GS 的四个所有者，验证单段 Zstd、解压长度、三字段 offset/length/segment 程序表边界，按 DX11 类型筛选后规范化供签名校验。35 条阶段引用、7 个精确关键词及签名组合通过，去重为6组预光栅化链，无未匹配项；与全量10,025份提取结果交叉检查，4个GS哈希全部覆盖。其余42个对象尾部布局失败仍保留，不以此冒充完整对象解析；目前四个特殊字节码已全部由成功解析的拥有者配对。

星布谷地统一阶段归档含普通10,021份与6组真实组合，共10,025个去重DXBC。任务现在同时读取 ordinary-stages.txt 和 pre-raster-chains.txt，显式检测重复链，新增组合回归；旧单清单归档兼容。尚未启动该完整归档的GPU编译，崩坏3严格复验仍在受限推进。全Go测试、vet、shader race与构建通过。


### 星铁阶段所有者定位与恢复输入校验

根据 v11 逐条来源定位，57份特殊阶段来自两个资源块、11个Shader所有者；已保存 sr-special-inputs.txt。直接沿用现有 Shader Pass/SubProgram 解析器的受限尝试失败（越界／错误数量），未产出可信阶段元数据，已停止该尝试；下一步应对拥有者原始字段与程序索引逐项定位，不能靠扫描到的DXBC随机拼接。

星布谷地6组GS烟测尝试被全局任务互斥正确拦截（已有崩坏3复验），未启动第二个GPU编译任务，不能称编译成功。当前仅准备好原装DXVK输入归档。

恢复验证新增实际输入校验：每批文本必须与规范化归档严格一致，任务dxbc路径下每个文件必须匹配SHA-256，避免仅检查源归档与旧日志却误验被改变的任务副本。回归覆盖批次文本和字节码被修改的拒绝路径。测试、vet、shader race通过。

### 星铁单对象阶段偏移跟踪

Stages新增HOYO_STAGE_ID只读筛选，避免调试时反复解析全部对象。对星铁几何Shader -2525249665758257043 单独受限跟踪：Pass程序掩码读取到偏移2048，第一程序表2052、第一SubProgram2056；第二程序表2188、SubProgram2192，随后在第二阶段参数布局失去对齐。由此下一步收敛到SerializedSubProgram参数字段，而非资源解压或尾部程序索引。尚未得到可信配对；不绕过失败。

研究工具编辑时曾将截断读取标记／工具提醒误带入源码，已移除，并恢复研究Shader.cs被截断的末尾；研究工具重新编译零错误。后续大文件仅作定点编辑，不用受限读取结果整体覆盖。仓库Go测试与vet通过，研究错误没有影响游戏文件、正常启动DLL或正在复验的独立任务。

### 星铁首个真实阶段对象解析通过

单对象逐字段核对证明该星铁格式TextureParameter不含旧解析器假定的SamplerSpace字段：错误读取会使下一字段多消耗4字节，进而把ConstantBuffer数量误读为160。研究开关HOYO_SR_TEXTURE_NO_SPACE=1下，Hidden/Debug/DebugWireframe对象成功解析至末尾remaining=0，1个VS／1个GS真实引用，parsed=1 failed=0 errors=0。仅证明此对象的布局，尚未对另外10个所有者推广，也尚未解码引用并检查签名／编译。研究补丁记录为animestudio-sr-stage-research.patch，依赖原有研究树；不是游戏DLL补丁。

SubProgram ShaderRequirements改64位的尝试没有解决问题，已撤回。调试期间发现增量构建可能复用旧产物及未匹配的插桩；已显式重构建核对，以上通过证据来自sr-stage-export2，而非之前失败日志。恢复工具输出支持SR平台信息表，不将空compressedBlob误当解析失败。崩坏3严格复验继续，未发布。

### 星铁部分预光栅化链验证（覆盖未闭环）

扩展阶段导出后对两个源块受限解析，653对象解析、44对象失败（含额度不足）；不能以此替代已零错误的字节码提取，亦不能宣称对象解析全面完成。成功对象中9个特殊所有者可按平台代码数组与LZ4共享字典解码，385条阶段引用有效。

初次全阶段校验108项关键词不一致，定位为PS专用关键词与上游不同。新增显式--pre-raster-only模式，仅对VS/HS/DS/GS精确关键词、阶段类型与接口/补丁常量签名校验，不放宽为随机配对，不把此模式称完整图形管线。63组真实变体通过，去重19条预光栅化链，28份特殊字节码已配对，零未匹配。

与全扫57份特殊字节码交叉核对仍有29份未覆盖。来源涉及基础/另一资源块同PathID的不同资源版本及未被该Pass引用的程序，不能把28份局部覆盖推广到57份；已在sr-normalized-all/inventory.json保存全量特殊清单。相关工具normalize_sr_stages.py负责显式代码索引、压缩掩码、长度验证，不扫描排序后猜配对。后续需分别解决另一版本布局及未引用程序的真实来源。

### 星铁另一资源版本及提取来源核对

另一类型28377802CFE4043E033F24A9DCE15464与D114...布局不同：保留纹理参数SamplerSpace，Pass尾部有额外关键词状态表；平台区前有两个零字，部分对象末尾带额外0/1字。字段意义未全命名，研究开关显式校验，不作为通用布局无条件推广。按特殊所有者单独重读，完整消费对象并验证程序表。Scene_NPR的432组真实变体、16条预光栅化链通过，13份特殊阶段覆盖；其他所有者合并后特殊57份中55份已配对。

剩余两个哈希b97c2f...（基础LiquidPuddle GS）与8d37ae...（另一版本Terrain HS）仅出现在压缩字典原始字节，未找到对应的解压程序索引。前者完整容器在字典中，后者头部在字典中并可越过字典边界被全对象原始扫描拼成容器。旧Extract先Scan(raw)再解码程序，可能将非程序字典误计；因此不靠删清单宣称完成，已修正SR Shader仅扫描显式解压分段/外部引用，启动hkrpg-provenance-v12全量重扫（原12130输入、单核1.5GiB），等待来源闭环。

此阶段仍未启动星铁GPU预热；崩坏3严格复验持续，未发布新缓存。

### 任务隔离补强与后台进度

prepareReadOnly拒绝冷缓存中的符号链接与非普通文件，避免把外部文件复制进预热库；恢复入口增加dxbc目录链接检查。新增链接文件/目录拒绝回归。全项目go test -mod=mod、shader race、vet、构建、diff check通过。普通go test受遗留vendor目录不一致阻止，使用既有-mod=mod，不修改vendor或依赖版本。

星铁hkrpg-provenance-v12仍受限重扫且当前读取错误0，未提前发布清单。崩坏3严格复验已到4064/13468，仍执行每批新进程空可写缓存策略，不以后台运行计作验收通过。

### 绝区零现有VKD3D缓存结构只读核对

新增tools/shader-probe/inspect_vkd3d_cache.py，对现有vkd3d-proton.cache做只读、有界结构清点，不启动游戏/驱动。21,064,272字节，SHA256 8eb6cff7e53fbced46e09f87f79319703f8ca79c806175e0f923afca42b332b9，VKS4：71,174条pipeline blob，chunk 5(PSO compatibility)=71,174，chunk 6(shader identifier)=142,307，chunk 4(shader metadata)=142,307。无SPIR-V/driver-cache数据条目。工具明确不校验内部checksum，仅结构清点不当有效缓存验收。

对照vkd3d-proton cache.c/vkd3d_private.h，compatibility数据保存state_desc/root_signature哈希与字节码哈希，不是完整D3D12描述/根签名本体；因此不能单独从这个缓存重建真实PSO，不把游戏既有缓存复制当完成预热。82,233份资源DXBC仍需资源PSO/根签名或其他真实来源关联，绝区零后端仍未完成。新增合成边界测试，覆盖正常计数、截断和chunk越界；没有写游戏缓存。

### 星铁程序来源重扫闭环与组合归档

hkrpg-provenance-v12读完12,130输入，问题块69ed5fc9因托管堆额度不足产生两条错误；在相同1.5GiB总额度、扩大托管堆上限后独立补扫完成（803Shader/73Compute、18,300去重、0错误）。全量与补扫合并后的真实程序：28,633份（PS 21,931 / VS 5,988 / CS 659 / GS 6 / HS 14 / DS 35）。特殊55份全部由49条真实预光栅化链覆盖，无未配对项。归档hkrpg-complete-stage-archive，普通28,578条与特殊49条组合；尚未运行此整库GPU预热。

旧29,173清单与新程序来源清单差540份，旧全对象扫描会把压缩字典/其他非程序区域当作可执行程序，现不再计入。排除哈希保存rejected-raw-scan.json，不删除旧研究数据。前述57份特殊的两份疑点亦因此剔除，并非忽略真实未配对Shader。资源版本不变只读重扫，不动游戏资源。

组合形态分布：7条VS/GS、34条VS/HS/DS、8条VS/HS/DS/GS。任务归档形态校验补齐后者，新增缺HS、缺DS、错序拒绝测试；探针本已支持绑定这四阶段，是否实际命中仍待原装工具验证。未发布ready。

### 崩坏3特殊阶段离线配对收尾

13份特殊阶段定位到6e57743682aa866c.wmv和69c505427b0baf2f.wmv。原解析阶段表正确，尾部compressedBlob的4字节-1标记后接真正blobDataBlocks。研究开关HOYO_BH3_SENTINEL=1读取后，两个源块870 Shader解析failed=0/errors=0；28,279条阶段引用校验，15组真实变体、11条去重预光栅化链覆盖全部13份特殊阶段、未匹配0。未启动GPU验证，签名配对不是驱动编译验收。

正在复验的bh3普通归档保持不动，另建bh3-complete-stage-archive：13,468普通条目和11条特殊组合。初次合并因旧普通清单命名为pre-raster-chains.txt失败，已按实际格式重建新归档，未修改旧输入。工具补丁保存；特殊阶段原装DXVK命中仍待互斥任务释放后实测。

### 后端边界防误用

GUI已禁用绝区零D3D11构建，但CLI/核心normalize仍接受nap，存在把已验证D3D11归档误发布成绝区零ready的路径。现从核心明确拒绝nap，回归验证Run不会创建缓存目录；这不是实现D3D12，而是阻止错误成功。CLI说明同步更新普通与配对阶段归档支持范围。星铁分段归一化补充负偏移、压缩长度、掩码长度和程序数量界限。Go全测、shader race、vet和构建通过。原装工具、现有游戏配置未改动。

### 原装探针按GS声明选择输入拓扑

离线读dcl_gs_input_primitive：星铁6份GS中4三角形/2点，星布谷地4份中3三角形/1点；旧compile_pairs.c仅允许primitive=3，无法覆盖这些真实点输入。探针新增显式点/线/三角形/邻接输入映射，未知枚举拒绝；有HS仍由控制点数选择patch topology。使用零顶点间接绘制，不执行Shader逻辑。新二进制另存compile_pairs-topology.exe，未替换正在复验任务的工具或改变其身份。交叉编译无警告，原装工具GPU验证尚未执行。

### 缓存发布清单完整性

Result新增library_files：仅在完成编译/只读复验/身份核对后，记录warm中每个只读FOZ的相对路径和SHA256，Run/Resume均写入ready。新增ValidateLibrary作为后续显式启用/启动前检查基础，拒绝缺清单旧任务、文件缺失/增加/修改和外部链接；验证过程可写数据库变化不影响RO身份。未接入游戏启动，不能算gui-launch完成。回归覆盖篡改、丢失、增加、链接、RW变化；Go全测、race、vet、构建通过。

旧的崩坏3复验进程继续使用它启动时的旧二进制，输入/工具/锁未变，不打断重启；若其最终发布缺清单，启用逻辑应拒绝直用，需额外审计回填或按新版重新验收。当前复验5344/13468。

### 当前身份只读检查入口

新增CheckPublished/CheckCurrent及CLI --check-library，检查ready状态、身份Key自洽、当前游戏/版本/归档/工具/驱动一致与库文件完整性，不写ready/配置或运行Wine。回归逐一改变游戏、驱动、版本、归档、Wine、D3D11、DXGI、探针身份均拒绝；失败状态拒绝，检查前后ready字节不变。Go全测、shader race、vet、构建通过。尚未接入游戏启动启用开关，不计gui-launch完成。

### 实验页缓存状态检查

MyGo预热页在本窗口任务成功后显示“检查缓存状态”，后台只读检查驱动/工具/归档/文件清单，失效提示不可用并要求重建，绝不自动启用。检查时重新读取当前默认方案与当前游戏版本，避免拿构建时旧参数误报仍有效；无有效Proton方案拒绝。检查不显示无效取消按钮，不允许同时构建。当前仅保持窗口内结果，跨重启任务列表、启用开关和最终界面操作验收尚未完成。Go测试/vet/构建通过，不把编译当视觉验收。

### 跨重启发布任务目录

新增Published只读枚举缓存根目录下的直接任务目录，按完成时间排序并按当前游戏过滤，跳过损坏/失败/非自洽身份、链接目录或链接ready文件；目录路径取实际扫描路径，不信任JSON中的directory。目录列表不作兼容性证明。MyGo页新增“刷新已发布任务”，可选历史任务再选择对应归档/探针进行当前身份检查，不会选中即启用。缺失根目录不创建缓存。目录、排序、跨游戏隔离与损坏记录回归通过，Go全测/race/vet/构建通过。页面尚待实际点击验收，显式启动读库尚未完成。崩坏3复验5760/13468，未发布。

### MyGo交互渲染回归

新增TestShaderPageCatalogueAndReturn/TestShaderPageD3D12Disabled，用隔离fixture及ui.NewTester实际渲染/点击历史任务、缺输入状态检查、返回，确认不会选中即启用、缺输入不启动后台任务、绝区零禁用D3D11构建。生成/tmp/hoyo-shader-page-{light,dark}.png，无真实账号/游戏/缓存访问。检查浅色图后修正返回按钮为左上角紧凑按钮而非整行拉伸。此为MyGo测试渲染与点击，不冒充桌面真实窗口验收或真实库启用验证。Go全测、vet和构建通过，严格复验仍推进中。

### 绝区零嵌入根签名离线核查

对82,233份归档DXBC逐份验证容器总长/分块表/分块范围并枚举标签：零结构错误，SHEX65238、SHDR16995、ISGN/OSGN82226、ISG1/OSG1各7、PCSG27、SFI0120；RTS0嵌入根签名为0。清点结果存持久研究目录nap-dxbc-chunks.json。说明当前“只提取DXBC”产物不能直接提供D3D12根签名；并非证明原始资源不存在真实PSO信息。既有VKD3D缓存仅哈希、字节码无嵌入根签名两条已核查路径均不能补齐完整PSO，后续必须从资源渲染状态/绑定元数据取得真实关联，禁止臆造。此扫描纯CPU只读，没有启动游戏/Wine/GPU，未改用户配置。

### 绝区零真实Pass状态样本读取

Stages元数据导出新增m_State/passType/passName/programMask，保留原有阶段引用。不再只输出DXBC。对基础资源1060729598.blk的miHoYo/Scene/BlitAdd做1核/1536MiB受限离线解析，1 Shader/1 Pass，remaining=0、failed=0、errors=0，峰值26.4MiB。导出真实8路混合/写掩码、深度、剔除、模板状态与阶段引用，样本存nap-state-sample/objects。首次构建需指定net9.0（本机SDK9不支持依赖的net10），首次解压因输出目录缺libooz失败；从既有独立研究构建复制Linux so到解析器输出目录后成功，仅测试目录写入。GPL libooz未打进项目MIT产物。

这仍不是完整D3D12 PSO：当前Pass状态尚缺运行时附件格式/样本数、真实根签名/绑定布局等，且材质覆盖值不能用任意默认值代替；仅拿到一份真实状态来源，未运行GPU编译。普通/计算Shader可行路线仍需逐项核对Unity D3D12绑定规则。崩坏3严格复验6336/13468。

### 绝区零绑定元数据样本

阶段导出补充channels/SerializedProgramParameters/常量缓冲区绑定/纹理/缓冲区/UAV/采样器。BlitAdd样本重读仍remaining0/errors0，VS含b0/b1常量缓冲区、PS含纹理槽0/采样槽0，取得真实资源绑定依据。平台数组为D3D11及未知枚举25，另一阶段类型出现PS5NGGC/未知33：这些枚举不能未经确认便称为D3D12。新增audit_pso_inputs.py按解析产物报告已有状态与缺项，强制complete_pso=false，记录根签名布局、运行时附件/采样数、材质覆盖/输入布局仍未知。报告nap-pso-input-audit.json；不把“有绑定槽”当成“已知引擎完整根签名”。Go全测/vet/构建通过，无GPU操作。崩坏3复验6464/13468。

### 引擎嵌入根签名核查与监测失败保护

只读枚举绝区零UnityPlayer.dll（39278368字节，SHA256 42122045d7dc0ac94eb724606fef6dc466fbe5d3ad6c9ee2f7ff2abef7f4abdd）嵌入的有效DXBC容器：36个、RTS0为0，证据nap-unity-embedded-dxbc.json。只排除“直接取嵌入容器根签名”这一条，不证明运行时未创建根签名；完整PSO仍未实现，不进行猜测性GPU预热。

执行层补强：拒绝未知阶段于任何目录写入前，监测中读取meminfo失败改为停止自己的单元并报错，不在失去监测后继续编译；基线复用启动前成功读取值，避免忽略二次读取错误。未知阶段无副作用回归、Go全测/race/vet/构建通过。运行中的旧复验进程不受新二进制替换影响，仍6624/13468。

### 中途复验审计：进度不等于通过

对当前崩坏3warm日志按全部Mesa统计行汇总：211个完成批次中205个至少一次未命中，4548命中；不是通过状态。大部分为1-3次、最高9次，仍需完成既定定向补编译与整库复验，当前缓存未发布。中途审计nap研究目录同级bh3-interim-misses.json。初次临时统计脚本误将正则数字转义，经直接查看日志修正；不采用那个空统计结果。正式checkLog一直使用hits/misses完整正则且任一miss拒绝，未受临时统计影响。

新版verifyBatches在进度中展示累计待补批数，并在每轮结束写verification-round-N.json保留完整批次清单，再核对RO哈希/补编译/整库复验。正在跑的旧进程不显示新进度，也不替换其二进制以免扰动。Go全测/race/vet/构建通过。

### 后台任务与事件完成边界复核

对照独立DXVK源码dxvk_pipemanager.cpp：worker退出时明确“Skip pending work”，事件完成仍不能证明所有背景pipeline库任务排空；当前211批中大量少量miss与这个风险一致，但尚无每条miss的任务归因，不宣布根因已确定。修正探针对事件结果同时要求done=true，并查询设备移除原因，避免S_OK但完成标记未置位或设备失效被误报；交叉编译-Wall -Werror通过，另存compile_pairs-eventchecked.exe，不影响旧运行进程。不靠延长固定等待凑通过，也不放宽零未命中标准。下一步必须以定向补编译后的新进程结果判断，而非只看零绘制事件。

### 可复用日志清点工具

新增summarize_verification.py，汇总全部Mesa统计行，不要求固定MESA前缀；不完整/失败/缺统计日志另计，拒绝链接与超大日志，永不发布ready。临时fixture验证多统计行累计、尾部辅助miss不能漏计、失败/缺统计拒绝；对当前227批完成日志读得4882命中/421未命中、221批需补，另1批正在写入。不把这份快照当最终失败数或零未命中验收。DXVK后台退出行为已核对，当前没有公开队列排空接口的证据，仍等待补编译后实测闭环，未放宽成功标准。

### 排除统计双计解释

对照保存的Mesa disk_cache.c disk_cache_get：先查foz_ro_cache，未命中再查可写库，最终仅在buf仍为空时增加miss统计。因此当前miss不能解释为“可写库先miss但RO已命中”的双计假象；仍按真实未命中处理，不放宽校验。新增test_summarize_verification.py四项持久回归，覆盖尾部辅助miss、失败/缺统计/未完成日志、零miss仍不发布ready、链接拒绝，4/4通过。崩坏3本轮检查7424/13468，尚未进入定向补编译，不能提前声明修复。

### 启动读库路径约束核实

Mesa fossilize_db.c create_foz_db_filenames始终使用cache_path/name.foz，即便动态列表也通过这个函数；不能把独立绝对路径直接塞READ_ONLY_FOZ_DBS假定可用。正式接入必须在保留原可写缓存根的前提下将已验证RO库映射进对应驱动子目录（显式启用、独立文件名、拒绝覆盖/链接冲突），或取得另一种已实测机制，不能直接覆盖用户MESA_SHADER_CACHE_DIR。当前未做这种映射，现有缓存设置保持不变。

崩坏3任务库清点含三种驱动命名空间：RADV主体约14.1MiB、llvmpipe约7KiB、NAVI31仅头部16字节；不能看到多个Mesa统计行就全部归为RADV目标着色器。当前原装冷编译与验证都含这些命名空间，辅助miss仍须验证闭环，不能静默忽略。本轮检查7552/13468，未发布。

### 无副作用读库映射规划

新增PlanMount：先CheckPublished检查当前身份与库哈希，再为每份驱动命名空间FOZ生成独立hoyo_<完整身份key>文件名与目标路径，不执行复制/写入/启用。保留原MESA_SHADER_CACHE_DIR、DXVK新旧缓存路径与手动RO库列表；逗号追加新库名，保留SINGLE_FILE，按需添加RO合用。手动禁缓存、禁合用、缓存根不一致、陈旧库、未知命名空间均拒绝，不静默覆盖。临时目录回归确认环境map不变、目的目录未创建、当前身份失效拒绝。首次编译因代码生成转义插入NUL失败，改为IndexByte检查0/13/10后修复；Go全测/race/vet/构建通过。仍未执行真实映射，未接入启动；下一步需实现显式安装的无覆盖/撤销与独立探针读库验证。

### 显式安装/撤销基础实现（仅临时目录验证）

新增InstallMount/UninstallMount：重新检查身份、生成映射规划，复制至同目录临时文件/sync/哈希确认/chmod0400，再用同文件系统link实现原子不覆盖发布；不删除或替换任何已有目标。逐级拒绝链接目录，失败/取消回退仅删除本次创建且字节未变化的副本，保留父目录与被改写副本。当前是库API，尚无GUI调用和启动接线，不会自动触碰真实缓存。回归覆盖安装/撤销、二次安装拒绝、第二文件冲突后的部分回退、原手动文件保留、取消无副作用、链接根拒绝、被改写文件撤销时保留。Go全测/race/vet/构建通过；真实读库探针与实际界面确认尚未验收。当前拒绝链接路径是保守限制，不承诺支持用户缓存根符号链接。崩坏3复验7904/13468，未发布。

### 映射副本启动前只读校验

补CheckInstallation：不只相信原始库ready/hash，还重新生成期望映射，核对回执路径/无重复、目标文件及逐级父目录无链接、目标/回执/源库SHA一致。不创建目录、不自动修复或启用，目的副本丢失或变化立即拒绝。新增临时目录回归验证副本篡改/丢失/伪造回执路径拒绝、检查不补写文件；Go全测/race/vet/构建通过。仍无游戏启动接线，未运行预告的映射GPU读库测试，不能把此单测算命中证据。崩坏3占用任务互斥继续8064/13468；不为新烟测打断正在跑的全量复验。

### 撤销时父目录替换防护

UninstallMount先统一预检：Created目标必须属于同一内存Installation.Plan的期望映射，且逐级父目录仍为非链接目录，再开始删除。避免安装后父目录被替换成符号链接时沿链接删除外部字节相同文件。回归验证只伪造Created路径拒绝/保留手动文件，父目录改名后插入链接拒绝/原副本全保留。此回执仍是内部可信内存结构，不将用户提供JSON直接当可信撤销授权；抵御并发恶意替换的完整dirfd方案尚未实现，不宣称沙箱安全。Go全测/race/vet/构建通过。全量复验8128/13468仍在第一轮。

### 绝区零全量Pass/绑定元数据离线扫描启动

从原始result.log每块累计shader计数增量筛出354个含Shader块，对应1961个对象（不是重扫所有11470输入）。Stages新增--inputs显式清单参数，解析工具重建成功，沿用独立Linux libooz仅研究目录。hoyo-nap-state-offline.service以CPUQuota100%/MemoryMax1536M/Swap0/Nice15扫描，输出nap-state-all、日志nap-state-all.log。首次快照18/354块、104 Shader、failed0/errors0；部分是无程序的Unity内建Shader，只按对象实际字段记录，不将其当管线。任务仅CPU离线，与现有崩坏3受限复验并行，未启动Wine/GPU或改动资源。完整扫描结果尚待核对，不把中途零错误当最终成功。

### 绝区零状态全扫尾部失败与流式补扫

354块全扫结束：1959对象解析成功、1对象失败、2读取错误，compute100。末两块1347987702（JsonSerializer.Serialize生成完整字符串OutOfMemory）和2247452452（MemoryStream分配OOM及后继块错误）。不能宣称零错误，也不把后继Unsupported type算游戏损坏。状态汇总中途1943个JSON/2769Pass/267412条阶段引用、无未知尾部，但不是最终完整覆盖。

改用JsonSerializer.Serialize(Stream,...)避免完整JSON字符串副本，工具重建成功；先独立重扫1347987702，单核/1536MiB/Swap0，不并行启动两个大块。第一补扫输出nap-state-retry353，第二块待第一结束后处理。新增summarize_pso_metadata.py统计真实状态/绑定与未知阶段枚举，complete_pso固定false。原游戏与缓存均未改。

### 绝区零两块补扫均成功

第二块2247452452独立补扫：1对象miHoYo/Scene/Lit（172379844字节）、remaining0/failed0/errors0。原354块成功1959对象，加两块补扫共1961，与初始提取对象计数一致。原错误日志保留，不覆盖成虚假“首次全扫零错”。JSON输出132.62/131.31MiB，超过统计脚本128MiB防护上限；将单文件上限明确改为256MiB，并在独立MemoryMax1536MiB/CPU100%的summary单元汇总三份产物，当前尚在运行，不提前宣称最终统计零尾部/零损坏。汇总支持多根且重复身份报错；新增3项小fixture回归通过，complete_pso始终false。崩坏3本轮检查8576/13468。

### 最终图形状态汇总与计算对象缺口核对

受限汇总完成：1961对象、2866 Pass（全部有真实m_State）、425686条程序引用（包含平台副本，不是去重Shader数）、无尾部未解析、无损坏JSON。complete_pso=false；平台25/类型33/35/36仍未确认，不擅自标D3D12。

图形筛选含100个Compute，而初扫106：按累计compute增量对拍，差额6对象来自5个只含Compute的块（1611612864/165735436/686285993/512068465/3351087764），证据nap-compute-coverage.json。原始DXBC全扫覆盖它们，图形状态扫描不覆盖其绑定解析，二者不能混为一谈。AnimeStudio当前无ComputeShader解析类，Stages新增可选HOYO_EXPORT_COMPUTE_RAW=1导出class72原始对象+来源/类型哈希，明确parsed=false，用于后续真实绑定布局研究，未实现Compute根签名。

### 计算Shader原始对象样本

独立受限导出纯计算块1611612864成功，class72原始对象7468字节，源类型/身份保存nap-compute-sample/objects。对象名CSSkinnedMeshBake，可见kernel名CSAnimationToTexture及$Globals/outputTexture/boneData，4处DXBC标记（不直接当4真实程序），初始容器扫描去重2；这还只是原始布局线索，不能把可见字符串自动解释成完整D3D12绑定。扩展导出内嵌TypeTree节点，实测该对象typeTree=null，故无可直接套用的序列化字段树。解析器重建/样本重读成功，峰值84.5MiB，无游戏/Wine/GPU启动。下一步需按公开Unity计算Shader布局对齐并验证对象消费到末尾，而非按字符串猜根签名。

### 纯计算块绑定布局：6对象完整读取

从PyPI下载UnityPy 1.25.4 wheel（MIT，LICENSE保留于wheel）及tpk_ar 0.2.4源包，均只存独立研究目录，不安装系统包/不进入发行产物。浏览器CDP不可用、GitHub原始猜测路径404/API403，转为包内公开lzma.tpk布局验证。固定使用其中2017.1.0.1.1 release class72结构：5个纯计算块的6个对象均完整消费到末尾，无额外尾部；导出46条元数据指定的代码载荷，全部DXBC容器长度及chunk边界校验通过。renderer整数2/18各23条，不把它们视为46个独立D3D12 PSO。已读取CB、纹理、采样器、输入/输出缓冲区、线程组与常量参数。旧布局counter.offset在纹理上呈现维度样值，语义尚未交叉验证，不能将字段名称直接当真实引擎根签名。

工具compute_metadata.py要求显式提供布局、拒绝尾部与越界/无效DXBC，不自动挑一个“能读完”的布局。7项Python回归通过（含现有汇总测试）。summary位于nap-compute-extra/summary.json；全部读取为独立systemd单核/1.5GiB内存上限，无Wine/GPU操作。完整根签名、图形运行时PSO参数、106对象全量计算绑定覆盖仍未完成；这一轮只闭环先前遗漏的6个对象。崩坏3复验检查9664/13468，仍未发布。

### D3D12输入修正：DXIL遗漏与106计算对象交叉核验

关键修正：原82,233清单只识别SHEX/SHDR，不能称完整D3D12字节码清单。6计算样本46载荷中23条实际为DXIL（DXBC只是容器魔数）；新增dx_container.py检查DXIL ProgramHeader/LLVM bitcode边界、PSV资源范围和线程组。C#提取/Inventory补充DXIL识别（D3D11结果不变），独立样本原提取2变4，2条DXIL与2条传统程序均通过离线检查。未运行任何编译探针。

以明确固定的公开class72布局重扫354图形块+5纯计算块：原日志在2247452452内存不足伴随Unsupported错误，独立同额度补扫成功、原错误保留。最终106计算对象完整消费到尾部、0解析失败，716条DXIL kernel的PSV线程组与Unity线程组一致，CBV/SRV/UAV/采样器槽位逐项相等。首次10项失败细分为字节载荷误套100000“元素数”上限，以及纹理关联采样器漏算；前者改为按原始字节边界限制，结构数组仍限制100000，后者通过PSV逐项核对texture旧名counter.bindpoint。没有把buffer同名字段随意解释成采样器。

nap-compute-all/parsed-summary.json保留每个对象来源和程序哈希/绑定；nap-compute-retry354独立保留补扫。完整图形DXIL覆盖仍须重新提取审计，不能以716条计算DXIL代替全部。PSV只提供资源使用信息，不提供引擎实际root parameter/descriptor table布局；完整D3D12 PSO仍未获得，不构造猜测根签名。崩坏3检查10432/13468、未发布。14项Python测试、Go全测/vet/build(-mod=readonly避免已有vendor不一致)、diff检查通过。

### 图形DXIL补提取与崩坏3辅助缓存审计

359块重新提取的首轮129503去重、1959图形/106计算对象，末尾1347987702与2247452452在内存额度失败（4条日志含后继格式错误）。两块在独立同额度进程补扫成功，分别20586/19652容器去重、每块1图形Shader、错误0，首次错误全部保留。按内容SHA-256合并后169716容器，DXBC-tokenized 82233（PS76625/VS5297/CS284/HS11/DS16），DXIL 87483（PS79390/VS7708/CS354/HS11/DS20），0容器校验错误、0嵌入根签名。旧82233计数因此确为传统程序子集，而非完整D3D12输入。新增audit_containers.py及4项回归，输出每份程序来源、哈希、大小和阶段；证据nap-dxil-coverage-provenance.json。仅离线提取/容器审计，未编译D3D12缓存、未还原实际根签名。

崩坏3当前复验347批完成，其中334批有未命中，不能声明通过。源码进一步核实RADV disk_cache_meta通过disk_cache_create_custom创建radv_builtin_shaders数据库，而该custom路径不接通普通disk_cache_create中的FOZ只读合并逻辑；prepareReadOnly只复制foz_cache*.foz，未包含custom数据库。源文件独立保存radv_physical_device.c（2932-2935）与disk_cache.c（290-323）。这解释了为何部分辅助缓存不能由现有FOZ挂载覆盖，但不能把所有未命中都归此类：每批未命中分布0:13/1:104/2:194/3:26/4:5/5:2/8:1/9:1/12:1。仍需分辨主库缺失与内建库，不能放宽全零校验或仅改统计口径。当前任务不打断、不改它的探针或输入，失败不发布保持。

### 崩坏3主库缺失不能归咎于全部辅助缓存

更具体反证：warm-batch-9920日志统计依次14hits/12miss、0/0、5/0；其他批末组稳定5/0。当前累计custom radv_builtin_shaders数据库1154字节，5条有效键。可见部分主库未命中发生时辅助库已命中，故不能用“都是辅助”放宽校验。任务继续第一轮检查到11744/13468，不打断，不修改其输入/DLL或缓存。此前每批清mesa_shader_cache_db的隔离规则保持。

新增只读150秒证据采样服务（Python MemoryMax128MiB/CPUQuota10%）仅复制任务warm内非空、小于2MiB的mesa_cache.db到独立证据目录，不修改任务目录。捕获radv_builtin_shaders快照1154字节、5键，audit_mesa_db.py按明确32字节键/MESA_DB v1/完整长度与Mesa CRC校验成功。首次研究脚本因换行转义失败，修正后运行，不影响原任务。数据库审计是只读证据工具，未加入挂载/游戏启用；custom库即便预置副本也不是“只读FOZ命中”，不得混报。

新4项Mesa数据库边界/CRC测试，累计22项Python回归，Go全测/vet/build通过。当前准备等全轮结束按原闭环定向补编译；若仍失败需继续分析退出时后台任务完成判据，不以固定延时凑通过。

### 复验逐轮证据留存

新版verifyBatches为每轮每批warm日志保存独立副本、汇总完整性/所有Mesa命中未命中计数，并在verification-round-N.json中写入副本路径；定向补编译cold日志亦保留。重复恢复使用独立临时文件名，不覆盖前次证据。日志/证据目录拒绝符号链接，日志限制16MiB；仍先查真实完成与全零未命中才发布，新增诊断不改变通过条件。新增3项Go测试覆盖多行统计累计、重复留存、外部链接/路径拒绝。Go全测/race/vet/build/diff通过。

运行中的旧崩坏3任务未热替换，仍使用原工具；为避免它自动进入下一轮覆盖首轮证据，已只读复制380份已完整结束日志与SHA-256到独立bh3-first-pass-log-snapshot（尚未结束部分不冒充完整）。当前检查12160/13468、未发布。后续新版任务才自动逐轮留存，不能声称旧进程已经采用新逻辑。

### Root-signature static research

See docs/shader-root-signature-static-research.md. Multiple serialization paths and a compressed-descriptor decoder located; complete root signatures and PSOs remain unproven. BH3 entered strict verification round 2; unpublished.

## BH3 second-round cache-file audit

Second-round snapshot at 7,360/13,468: 230 completed batches, 222 batches with nonzero misses in their first cache-statistic block (303 misses total). Block ordering alone does not prove driver namespace; no publication allowed. Read-only FOZ audit of the current task copies validates 14,516 RADV entries and 10 llvmpipe entries against index references, payload boundaries and Mesa CRC32 (zlib CRC XOR 0xffffffff); NAVI31 file has zero indexed entries. No corruption or duplicate short keys found. This rules out detected file corruption, not missing cache keys or unfinished compilation. Initial generic zlib CRC assumption produced false errors and was corrected against Mesa's CRC convention before recording the result.

Added tools/shader-probe/stages/audit_foz.py with valid, truncated/corrupt, and duplicate-key regression tests. 34 stage Python tests pass. Evidence: ~/.local/state/hoyo-center/shader-research/bh3-readonly-foz-audit.json. No writes to task libraries or user caches; running verification untouched.



<system-reminder>
63 spent tool outputs (~33k tokens) are reclaimable. Make a ctx_reduce pass now over the outputs you've already used, then continue.
oldest reclaimable: §4832§ codemode · §4833§ codemode · §4834§ codemode · §4835§ codemode.
</system-reminder>
## BH3 missing-key snapshots and isolated candidate

Captured two complete main writable Mesa DB snapshots without modifying the running task. Four validated entries (9215, 109, 109, 2730 bytes) carry the current RADV driver identity; none of their 40-hex FOZ key prefixes are present in either the cold source or read-only library. Evidence: bh3-main-write-evidence and bh3-main-write-key-comparison.json under the persistent research directory. This establishes actual generated main-cache entries missing from the current archive, not a statistics-only failure. It does not yet identify which shader or background task generated each key.

Read Mesa disk_cache_os.c: both disk_cache_write_item_to_disk_foz and disk_cache_db_write_item_to_disk preserve the same create_cache_item_header_and_blob payload; both readers use parse_and_validate_cache_item. A research-only merge helper now validates source FOZ, snapshot DB CRC, exact driver headers and conflicting short keys, then rebuilds NEW output bytes retaining opaque payloads unchanged. It never changes live task or user cache files. Two merge tests; 36 total stage tests pass.

Built isolated bh3-candidate-library/candidate{,_idx}.foz with four additional keys and source provenance; structural validation passes. NOT driver-tested, NOT published or enabled. The active task remains unchanged and retains the mutex. This candidate is a test of collecting actual driver-generated misses, not invented shader/PSO data. Next: prove candidate reuse in a fresh isolated process when the active task releases, then integrate per-batch captured misses into bounded repair rather than merely repeating the original cold inputs.

## Go snapshot-conversion foundation

Added internal/shader/mesa_snapshot.go: pure, bounded Mesa DB v1 snapshot-to-FOZ v6 conversion (no filesystem access, no enabling/publication). Validates complete entries, CRC, exact expected driver identity, conflicting payloads and 64-bit FOZ lookup collisions. Keeps opaque driver-produced payloads unchanged. Aggregate input limited to 128 MiB. Synthetic conversion/deduplication, truncation, CRC, driver mismatch and short-key-collision tests pass. Go full tests, shader race, vet and build pass with GOFLAGS=-mod=readonly (plain go test sees the existing incomplete vendor tree; dependencies were not rewritten).

This helper is not yet connected to per-batch collection or repair; the current active task was not replaced. Candidate driver-use validation remains pending, so no success claim or ready cache. BH3 second-round progress observed at 8,608/13,468.

## Per-batch writable evidence retention wired in

New tasks now retain complete main writable DB files after each warm process exits and before the next batch clears its writes. VerificationBatchEvidence records the retained paths; repeated attempts create unique copies. Snapshot capture rejects links/special files and changed source size/identity, honors cancellation, limits each file to 64 MiB, each batch to 128 MiB and task evidence to 512 MiB. Failure stops the new task without publishing. Snapshots remain diagnostic, not automatically trusted or merged.


[Showing lines 1-333 of 1180 (50.0KB limit). Use offset=334 to continue.]
### 后续任务批次提速（2026-12-05 14:44）





[Showing lines 1-340 of 347 (50.0KB limit). Use offset=341 to continue.]
### 绝区零首个实际 D3D12 子集（7 份资源无绑定计算程序）
- 从已验证的 354 份计算程序中按真实入口元数据与 DXIL PSV 均无绑定筛出 7 份（20 条入口记录）；52 字节根键全部为 0、唯 +0x30=0x40，按已核实的引擎路径生成 version-1 空根签名／flags=0，非猜测图形 PSO。
- 新增独立研究探针 tools/shader-probe/stages/compile_compute.c，使用原装 dwproton VKD3D d3d12.dll／d3d12core.dll 与 DXVK dxgi.dll 副本。首次缺 native DXGI 导致设备初始化失败，补齐隔离目录副本后 7 个 CreateComputePipelineState 全部同步成功，原游戏和原装 DLL 未修改。
- 单批新进程复验：RESULT total=7 failed=0；Mesa 总计 113 hits／0 misses（含设备内部对象，不能声称 113 个目标 PSO）；成功只读打开任务内 RADV／llvmpipe 库，6 份 FOZ 哈希未变。原生 VKD3D stream cache 此轮故意使用空的独立目录，不能据此宣称其 stream cache 已验证。
- 证据目录 shader-research/nap-empty-root-driver-tra6atyd/final-audit.json；日志与 trace SHA-256、原装 DLL 身份已保存。首次错误 warm 目录映射导致 63 misses 的日志仍保留，纠正为 mesa_shader_cache_sf 后才出现零未命中，不混用失败结果。
- 尚缺其余 347 份计算程序绑定编码与所有图形 PSO 覆盖；没有生成 ready.json、没有启用。这是 D3D12 小子集驱动通路突破，不是绝区零完成。

### 绝区零计算阶段整批推进（354 份，未启用）

7 份空根签名 → 20 份输出 UAV → 41 份无 CBV → 47 份 CBV/UAV → 354 份计算程序，后续集合包含前面子集，不累计相加。原装 VKD3D 同步 CreateComputePipelineState 全部成功；最终冷编译约 15.4 秒（含独立 Prefix 初始化），整库一批新进程复验约 4.3 秒。810 次命中包含设备内部缓存对象，不等于 810 个目标 PSO；已逐哈希核对 354 条目标创建记录、6 份库哈希不变与任务目录内成功 O_RDONLY 打开。

CBV 输入已连通：每内核数组初始化 -1，按名称匹配资源 CB 表后写入本内核槽位，提交前复制该内核数组并清零设备计数；不是把整份 variant 的所有内核取最大值。SRV/CBV 共表→采样器表→UAV 表顺序来自本机引擎构造代码；当前仅覆盖普通有效资源绑定，未覆盖空资源／特殊标志输入的运行时变体。根签名导出入口 tools/shader-probe/stages/emit_compute_roots.py，驱动探针 compile_compute.c。未重复跑全测。

最终凭据：~/.local/state/hoyo-center/shader-research/nap-allcompute-driver-wwud8owh/final-audit.json。这是 Mesa 驱动只读库命中，不冒充 VKD3D 原生 stream-cache 复用验收。绝区零图形 PSO、正式任务接入与真实游戏读库仍待完成；所有缓存未启用，未启动真实游戏。


### 绝区零计算子集接入正式任务流程（本轮）
- Go 正式入口现支持 nap 的 D3D12 计算归档（roots.json＋list.txt＋dxbc/），仍拒绝用 D3D11 任务代替；图形 PSO／运行时特殊绑定未覆盖，界面保留禁止启用。
- 原装 d3d12.dll、d3d12core.dll、dxgi.dll、Wine、探针、完整根签名清单及程序哈希进入身份键；缓存进度、任务独立取消、内存监测、冷编译与整库单批复验复用正式流程。
- 正式任务 354／354 个计算 PSO 编译成功，首轮整库单批新进程复验 808 次命中／0 次未命中（包含设备内部缓存对象，不等于 PSO 数）；日志与报告一致，只读打开确认，6 份库哈希一致。审计：~/.local/state/hoyo-center/shader-research/nap-formal-final-audit.json。
- 实际取消测试：隔离初始化期间发正常取消，任务为 canceled，无 ready.json；证据 nap-formal-cancel-audit.json。未影响此前已验证库、真实游戏或配置。
- 本轮只运行 shader／desktop 相关测试、vet 和构建；不重跑四款已经通过的归档。五款总目标仍未完成，绝区零图形 PSO 与真实游戏读库待验收，所有缓存未启用。


### 绝区零计算子集：任务生命周期证据（同一轮）
- 失败不发布：用故意立即失败的探针（sha256 c0277830…）跑正式任务，状态 failed、无 ready.json、cache 根下只有该任务自己的一个目录。证据 nap-fail-audit.json。
- 取消不发布：隔离环境初始化期间取消，状态 canceled、无 ready.json，此前已验证库未受影响。证据 nap-formal-cancel-audit.json。
- 身份失效：同一目录用 --check-library 复核通过；把探针换成 d3d12.dll 后立即被拒绝（“游戏版本、归档、兼容工具或驱动已变化，请重建预热库”）。证据 nap-formal-identity-check.json。
- 资源限制与内存监测：正式任务 39 个采样点，最低可用内存 21,934 MiB，远高于 6 GiB 停止阈值；任务以 MemoryMax=16G、MemorySwapMax=0、CPUQuota=2000% 运行。
- 清理范围：刷新只读库前先拒绝已发布目录，删除仅限任务自己的 warm 目录。
- 界面：新增页面检查，nap 计算路线显示“D3D12 仅计算 PSO”，可构建／检查，但 ready 状态也不出现“启用到当前方案…／停用当前方案”。
- 仍缺：绝区零图形 PSO 需要的真实附件格式与每顶点输入布局属运行时状态，静态 Pass 状态不含格式字段（已核对全部 state 字段：只有混合／深度／剔除／模板／fog／tags／LOD）。获取它必须观测真实运行，属需用户授权项。

### 交付审计（离线可核部分）
逐款由证据文件重新计算，写入 ~/.local/state/hoyo-center/shader-research/delivery-audit.json：

| 游戏 | 路线 | 项数 | 批 | 命中 | 未命中 | 激活入口 |
| --- | --- | --- | --- | --- | --- | --- |
| 原神 | 直接 | 104,119 | 26 | 424,321 | 0 | 有 |
| 星铁 | 直接 | 28,642 | 896 | 125,539 | 0 | 有 |
| 崩坏3 | 直接 | 15,790 | 494 | 70,740 | 0 | 有 |
| 星布谷地 | 直接（候选归档口径） | 9,992 | 3 | 39,891 | 0 | 有 |
| 绝区零 | 仅计算 PSO（部分覆盖） | 354 | 1 | 808 | 0 | 无（界面不提供） |

- 崩坏3 历史未命中（旧归档 round 1：13,468 项、377 次未命中、usable=false）已由归档重建解决，新归档 15,790 项 round 1 的 494 批逐批 Misses=0。
- 启动环境构造（离线，用真实已发布库）：四款 D3D11 库都能生成只读合用环境；手动禁用 Mesa 缓存、手动 MESA_SHADER_CACHE_DIR 指向别处、游戏版本变化三种情况都被拒绝，不覆盖既有缓存设置。证据 launch-env-audit-gi/sr/bh3/hyg/nap.json。
- 绝区零按设计不提供启用入口（界面只显示构建与检查）。
- 门槛：Go 全测、go vet、构建通过；dist 只含 MIT 二进制，GPL 的 libooz 仅存在于研究工具脚本，未打包。
- 明确未完成：真实游戏读库与长帧观察（需用户授权启动游戏）、绝区零图形 PSO（附件格式与顶点布局属运行时状态）。

## 绝区零图形 PSO：静态可达的部分与实测边界

- 引擎日志确认游戏自身使用 D3D12 磁盘管线缓存：`psowarmup: pipelineCachingSupported=1, D3D12_SHADER_CACHE_SUPPORT_AUTOMATIC_DISK_CACHE=8`；游戏目录 `vkd3d-proton.cache`（21 MB，昨日启动时更新）即该游戏的 D3D12 管线缓存，已只读复制为校验基准（原始文件未改）。
- `pso_cache.bin` 仍不存在（引擎支持但未写出）。
- 图形探针改用真实来源根签名后：`tools/shader-probe/stages/compile_graphics.c` 新增 `rs=<引擎根签名 .rs>` 输入，用 vkd3d-proton 从游戏进程转储的串行化根签名反序列化重建。
- 实测：运行时抓取的 17 条图形管线中 **11 条成功创建**（此前 17 条全失败，失败原因是 `dxil-spirv: Failed to remap CBV/SRV`）。
- 剩余 **6 条**失败 `E_INVALIDARG`（无 vkd3d 日志）：全部是带逐顶点输入的 VS；已单独复现（同一 VS + 无关 PS 仍失败），按 DXIL ISG1 掩码推导的布局（R32G32B32A32/R32G32、单/双 slot、APPEND 偏移）全部被拒。结论：缺这份 VS 的真实 D3D12 元素描述，不能靠签名反推。

### 关键修正：图形 PSO 17/17 全部创建成功
- 根因不是缺数据，是 D3D12 规则：**使用非空 InputLayout 的 PSO 要求根签名带 `D3D12_ROOT_SIGNATURE_FLAG_ALLOW_INPUT_ASSEMBLER_INPUT_LAYOUT`**，缺失时 `CreateGraphicsPipelineState` 直接返回 `E_INVALIDARG` 且 vkd3d 不打印原因（这也是之前 6 条"带顶点输入的 VS"全部失败的原因）。
- 修正：`compile_graphics.c` 的 `make_root` 加该 flag；`root_from_blob` 在反序列化出的描述上补该 flag 再序列化。
- 实测：`g2.txt`（运行时抓取的 17 条图形管线，逐顶点布局取自抓取）→ **RESULT total=17 failed=0**，零 `dxil-spirv` 报错。
- 新进程复用证据：冷跑与热跑各 `17/17`，Mesa 磁盘缓存均为 9 MiB、vkd3d 缓存均 5080 字节（第二轮无新增，说明复用）。
- 含义：格式／附件／逐顶点布局必须来自**运行时抓取**（静态资源确实没有），但只要抓到，就能用原装 vkd3d-proton 完整重建该 PSO。

### 图形 PSO 一键流水线：capture → 输入 → 冷编译 → 热复用审计
- 新增 `tools/shader-probe/stages/nap_graphics_pipeline.py`：把「解析抓取 → 生成探针输入 → 冷跑 → 热跑 → 审计」串成一条命令，未解析项如实列在 `skipped`，不填默认值。
- `build_graphics_pso_inputs.py` 现在可直接用抓取目录里 vkd3d 自己转储的 `.dxil／.dxbc`（与 `.spv` 同名），不再依赖归档反查；并补上 `43 → DXGI 29` 与「多附件同状态视为独立混合可表达」两条规则；探针输入统一追加 `root=64,64,32,16`。
- 实测（本次标题界面抓取，31 条状态）：**输出 23 条 → 冷跑 23/23 创建成功、0 失败；热跑 23/23、Mesa 磁盘缓存字节数不变（8,474,494）、vkd3d 写缓存合并后为 0 → `warm_reused_cache: true`**。
- 剩余 8 条为 `unresolved-stage`（该次抓取里没有对应 shader 转储），保留为缺口，不用猜测补。
- 审计落盘：`nap-runtime-capture/nap-graphics-audit.json`（含探针 sha256、根签名规格、两次运行明细）。
- 覆盖范围取决于抓到的管线：进战斗／场景需要一次带抓取的正常游戏会话，之后这条命令可以直接产出整批图形 PSO。

### 绝区零图形 PSO 接入正式任务流程（d3d12-graphics-v1）
- 新后端 `internal/shader/graphics.go`：归档 = `graphics.json`（抓取 sha256、抓取状态数、输出数、未覆盖项计数、程序 sha256→扩展名、行哈希）＋ `graphics.txt`＋`dxbc/<sha256>.<dxil|dxbc>`。校验要求：未覆盖项计数之和必须等于「抓取状态−输出」，程序登记与引用一致、每个程序哈希匹配、字节码阶段属于 vs／ps／gs、每行含 `rt=` 与 `root=`，任一行被改动即失败。
- 任务入口：`--game nap` 时按归档类型分派，图形走 `compile_graphics.exe`＋d3d12／d3d12core／dxgi 原装 DLL，身份含后端名、归档哈希、游戏版本、探针与三个 DLL 哈希、GPU／驱动身份；复验按整库一批。
- 端到端实测（23 条真实标题界面管线，抓取 sha256 已登记）：冷编译 `RESULT total=23 failed=0`，热复验 `total=23 failed=0`、Mesa 统计 `hits = 171, misses = 0`，任务 `state=ready`、6 份只读库哈希落盘，coverage 明确写「抓取中缺失的管线仍属未覆盖」。
- 打包脚本 `tools/shader-probe/stages/build_graphics_archive.py`；一键流水线 `nap_graphics_pipeline.py`（抓取→输入→冷／热→审计）。
- 边界不变：未启动真实游戏、未改游戏文件／Prefix／原装 DLL／用户缓存，缓存未启用。缺口仍是抓取覆盖面（进战斗／场景才出现的管线）。

### 绝区零图形后端：取消／篡改／库复核（task-lifecycle 证据）
- 取消：`kill -TERM` 于初始化阶段 → `state=canceled`、`message=context canceled`、**无 ready.json**，cache 根下只有该任务自己的目录与 `task.lock`，未发布可用缓存。
- 归档篡改：把 `graphics.txt` 第一行 `samples=1` 改成 `samples=2` → `--check-archive` 直接报「图形 PSO 清单行内容与登记不符」。
- 已发布库复核：`--check-library`（只读）重算身份一致（archive 47a272…／probe c4468e…／d3d12 16290…／NAVI31 驱动），6 份库文件哈希与 ready.json 一致。
- 界面：nap 页据后端区分——计算归档仍不可启用，图形归档可显式启用且页面如实写出「未抓取的管线保持未覆盖」。

### 绝区零格式静态可行性（结论：仅部分可行）
- 描述构造器 `0x18057c1c0`：8 个 RTV 由 `record+0x40…+0x5c` 逐 4 字节拷入 `desc+0x244..`，DSV 从 `+0x60`，采样数从 `+0x90`；PSO 路径内没有格式常量表。
- 全 `.text` 反汇编扫描（约 5 亿字节文本）：写该 8 槽布局的候选 514 处，全部是结构体拷贝／清零循环，未发现把 DXGI 格式字面量写进这些槽位的初始化函数。
- 找到 Unity 格式 → DXGI 格式的静态映射表构造器（`0x1806d3930` 起，例如 `+0x1d8=0x5e`、`+0x978=0x3b`、`+0x984=0x3e` 等成对写入）。所以「枚举→DXGI」这一段是静态可得的。
- 缺口在最前面一环：每条 PSO 记录的 8 个 RTV 格式由绑定时的渲染目标描述填入，序列化 Pass 数据里没有该字段，无法离线复刻。
- 结论：静态只能拿到映射规则，拿不到具体管线用的格式；覆盖仍以只读运行时抓取为准。
### 绝区零图形 PSO：任务生命周期三项实测（失败不发布／取消不发布／身份变化失效）
- 失败不发布：用不可用的探针（`/bin/true`）跑 23 条归档 → `state=failed`，data 根下无 `ready.json`，cache 根只有任务自己的 `8d553b6cf930-run-…` 与 `task.lock`。
- 取消不发布：运行中发 `SIGINT` → `state=canceled`、`message=context canceled`，无 `ready.json`，cache 根只有自己的目录。
- 身份变化失效：同一归档同版本同探针键 `7b6fb2f511ac…`；版本改 3.0.1 → `3ba6fee3c98e…`；探针二进制改一字节 → `41fa2a677e48…`。键变即新库目录，旧库不被复用。
- 新库一侧：23 条全部通过时 `ready.json` 记录 6 份库文件哈希，与审计一致。
- 汇总写入 `delivery-audit.json`（新增 `nap_graphics`、`_cancel_graphics`、`_failure_graphics`、`_identity_graphics`）。
- 真实读库验收工具就绪：`tools/shader-probe/stages/verify_enabled_read.py`。`--prepare` 记录启用库基线（键、6 份库文件哈希，哈希不符即退出）；`--trace <strace -e openat 日志>` 统计库文件打开：要求存在只读打开、无写／创建打开、库哈希不变，否则 `verdict=fail`。合成样本实测：只读打开 → `ok`；写打开 → `fail`。真正验收需用户授权后对游戏进程执行一次 `strace -f -e trace=openat`。

## 绝区零：预热开关排查结论（无需开关）+ 光追根因

**结论：不需要开关。** 引擎本身默认写 `Player.log`（`~/Games/WineSpace/ZZZWine/.../LocalLow/miHoYo/绝区零/Player.log`），其中已有 `psowarmup` 与 `d3d12:` 行。

已观测证据（2026-12-05 实际运行）：
- `psowarmup: pipelineCachingSupported=1, D3D12_SHADER_CACHE_SUPPORT_AUTOMATIC_DISK_CACHE=8` → 游戏走 D3D12 自动磁盘缓存。
- UnityPlayer.dll 内预热阶段日志格式（未开启，需更深开关）：
  `d3d12-PSO-WarmupStage-JobSendMessage: shaderName=%s, VS=%zu, PS=%zu, keywords=[%s], passType=%d`，
  另有 `psowarmup: init mNumPsos = %d`、`psocache.warmup.log`、`RTHitGroupPSOWarmupLog`、`d3d12.asyncpso.*`。
- 这些开关串在 UnityPlayer.dll 中被保护/打包（`.upx0`/`.gehcont`），静态 xref 为 0；game 目录 `config.ini` 是启动器渠道配置，不含图形开关。**因此不追开关。**

**缓存格式对齐（可用作离线判据）**：游戏目录 `vkd3d-proton.cache`（21,090,024 B）与探针写出的 `vkd3d-proton.compile_graphics.exe.cache` 头相同：
`VKS\x04` + `MESA-BLAKE3`。即 vkd3d-proton 磁盘缓存与探针缓存同格式、可互换。
把游戏缓存改名喂给探针后，同一状态仍触发 ***.write*** 插入（344 B）→ **键不匹配**，与既有结论一致：根签名不同则键不同。

**光追根因（用户报的 RT 异常，非缓存问题）**：
```
d3d12: could not create a Ray Tracing Pipeline State Object (0x80070057)   // E_INVALIDARG
d3d12: 1 of 17 ray tracing hit group collections are unavailable (raygen shader: ExecuteTrace)
d3d12: Persistent HitGroup SBT preparation failed; dispatch skipped.
d3d12: Ray tracing dispatch is blocked ... (blockedBy=prepareFailed)
```
RTPSO 创建即失败 → hit group collection 大量缺失 → SBT 准备失败 → RT dispatch 被跳过。
属 vkd3d-proton DXR 路径与游戏版本不匹配，不是 Mesa／着色器缓存脏。


### 根签名问题是否波及其他游戏：不涉及

- 根签名是 **D3D12** 概念。internal/shader/task.go 里只有绝区零走 D3D12（WINEDLLOVERRIDES=d3d12,...、VKD3D_SHADER_CACHE_PATH），
  原神／星铁／崩坏3／星布谷地走 D3D11＋DXVK（d3d11,dxgi=n、DXVK_SHADER_CACHE=0）。
- DXVK 的缓存键由 shader 哈希＋渲染状态＋顶点输入布局构成，**不含根签名**。
- 反证：四款已完成新进程整库命中复验且零未命中（星铁 125,539／原神 424,321／崩坏3 70,740／星布谷地 39,891 次命中）。若存在键不一致，新进程复验会几乎全 miss。
- 新观察：游戏目录 vkd3d-proton.cache.write 7,448 B（12-05 22:39）→ 游戏正在往同一个库插入条目。


### vkd3d 缓存命中判据（离线可用）与绝区零负结果

判据：在 `VKD3D_SHADER_CACHE_PATH` 目录跑完探针后看是否出现 `*.cache.write`。出现＝未命中（要插入新条目），不出现＝命中。

自测（空目录、同一状态）：
- 第 1 次：出现 `.write`（344 B）
- 第 2 次：日志 `Promoting write cache to read cache`，生成 `.cache`，无 `.write`
- 第 3 次：`No write cache exists`，无 `.write` → 稳定命中，判据成立

用游戏自身 21 MB 缓存（改名 `vkd3d-proton.compile_graphics.exe.cache` 后喂给探针）：
- 原始抓取状态：`.write` 344 B → MISS
- 对照（改 blend 参数）：`.write` 344 B → MISS

结论：我们的条目与游戏库键不一致，根签名（或等价键输入）仍是唯一缺口；该缺口离线不可解。

**技术修正**：根签名是 D3D12 层对象，现有只读 Vulkan 层看不到它 → 「v3 层抓根签名」这条方案本身不成立；
要拿根签名只能在 D3D12 侧拦截（任务自有目录内代理 DLL，不改原装 DLL），属需要用户授权的路线。

\n### 绝区零计算 PSO：用游戏自身缓存做离线命中验证（部分命中）\n\n方法：`VKD3D_SHADER_CACHE_PATH` 指向游戏 `vkd3d-proton.cache` 的副本（改名 `vkd3d-proton.compile_compute.exe.cache`），跑 `compile_compute.exe`；\n跑完 `.cache.write` 的大小按约 **216 B/条** 计条目数——写入条目越少＝命中越多。\n\n实测（354 份计算程序，`nap-allcompute-driver-wwud8owh/list.txt`）：\n| 缓存 | .write 大小 | 条目 | 命中 |\n| --- | --- | --- | --- |\n| 空缓存 | 76,512 | 354 | 0 |\n| 游戏缓存 | 55,992 | 259 | **95 (26.8%)** |\n| 后半 177 | 38,280 → 28,344 | 177 → 131 | 46 |\n| 前半 177 | 38,280 → 27,696 | 177 → 128 | 49 |\n\n结论：约 **95/354** 份计算 PSO 与游戏自身缓存的键完全一致 → 引擎源码推导的根签名模型在这批上成立；其余 259 份仍是 miss，需按程序调整根签名（描述符计数／偏移）。\n单条抽样（`root=0,0,0,2`，`001f00fd…`）为空缓存与游戏缓存同为 264 B → 该条属 miss。\n\n这一步把「计算侧可用性」从不假思索的假设变成可量化、可离线复现的指标。\n
\n### 逐程序离线命中分类（游戏自身缓存做靶）\n\n方法：单程序单次运行，缓存目录指向游戏 `vkd3d-proton.cache` 的副本；**跑完不生成 `.cache.write` ＝命中**（该键已在游戏库中），生成＝未命中；探针编译失败单独记 `compilefail`。8 路并发。\n\n**计算侧（354 份，`nap-allcompute-driver-wwud8owh`）**\n- 命中 **48**、未命中 306（此前按 .write 体积推算的 95 是错的，单程序存在性判定为准）。\n- 命中分布在大量不同 root 模式（`0,0,0,1`、`0,1,0,6`、`12,1,2,12` 等都有），说明引擎推导的根签名模型不是系统性错误。\n- **口径**：命中＝键确认一致（硬证据）；未命中＝**不确定**（游戏可能从未编译过该条）。\n\n**图形侧（抽样 64／1,146，`run-scene/graphics-inputs.txt`）**\n- 命中 **0**、未命中 63、编译失败 1。\n- 这里未命中是**硬结论**：这些图形管线是我们从游戏运行时创建点抓下来的，游戏一定编译过；0 命中 ⇒ 我们的图形根签名与游戏不一致。\n\n⇒ 绝区零图形预热的现有条目，游戏读不到；计算侧至少 48 份可用。\n
\n### 门禁复核与构建口径\n\n- 现象：仓库根有 Rust 用的 `vendor/` 目录，Go 1.27 在裸 `go build ./...` 时按 vendor 模式判不一致（缺 `vendor/modules.txt`），构建报错。\n- 这是既有环境问题，不是本轮改动引起：`build.sh` 一直用 `go build -mod=mod`。\n- 复核结果（本轮）：`GOFLAGS=-mod=mod go build ./...` 通过、`go vet ./...` 通过、`go test ./...` 全绿；`./build.sh` 构建通过；`dist/hoyo-center` 已安装到 `~/.local/bin/hoyo-center`（`Hoyo Center 0.1.0 (Go + MyGo)`）。\n
\n### 绝区零图形根签名：静态定位到构造器，导出规则（值仍需运行时/逐管线推导）\n\n证据（UnityPlayer.dll，ImageBase 0x180000000）：\n- 字符串 `D3D12SerializeRootSignature` @ RVA 0x1c41a90，`CreateRootSignature` @ 0x1c41ab0，`RootSignature.cpp` @ 0x1c41a7e。\n- 仅 3 处代码引用（0x5b4e90 / 0x5b4efc / 0x5be542），都在错误日志路径上。\n- 真正的序列化调用在 0x5b4e65：`mov 0x1a397b4(%rip),%rax` → 全局 0x181fee620 存 D3D12SerializeRootSignature 指针，紧接着 `call *%rax`，rdx=1（VERSION_1）。\n- 包含该调用的函数起点 **0x1805b4866**（前有 `CC CC CC CC` 填充；prologue `mov %rcx,0x8(%rsp)` + push rbx/rsi/rdi/r12-r15 + `sub $0xa8,%rsp`）。\n\n构造器行为（反汇编读出）：\n- 入参 struct（rcx→rsi）里按 **6 个寄存器空间** 描述每类的有无与数量：字节 0x18–0x1d、0x1e–0x23、0x24–0x29 各 6 个「该空间是否使用」标志，另有一组计数，\n  末尾 `cmp $0x6,%rsi` 确认循环 6 次；每个空间按标志追加 descriptor range，RangeType 依次写 2 / 3 / …，偏移字段来自 `0x10(%rbp)` 等运行时值。\n- 结论：**根签名由运行时结构体（每空间 是否使用 + 数量）驱动**，不是常量表；这与「格式来自运行时 PSO 记录」是同一类结论。\n\n可静态取得的部分：规则本身（6 空间 × SRV/UAV/CBV/Sampler 的 range 组装顺序）。每条管线的具体数量取决于该管线 shader 用到的寄存器空间 → 可由 DXBC/SPIR-V 的绑定元数据推导，属下一步可验证方向。\n
\n### 五份 ready 库重新对账（本轮，只读）\n\n工具：`tools/shader-probe/stages/audit_ready_task.py`（逐批核对日志、命中计数、库哈希）；汇总落盘 `~/.local/state/hoyo-center/shader-research/registry-ready-audit-20261205.json`。\n\n| 游戏 | 任务目录 | 项数 | 批数 | 命中 | 未命中 | 日志 | 报告一致 |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n| 原神 | gi-real-graphics-full-cache/1e6c021db647-run-2936006680 | 104,119 | 26 | 424,321 | 0 | ✓ | ✓ |\n| 星铁 | sr-real-graphics-full-cache/5407cd6600ee-run-3012306239 | 28,642 | 896 | 125,539 | 0 | ✓ | ✓ |\n| 星布谷地 | hyg-real-graphics-full-cache/9fa6511323d0-run-658814381 | 9,992 | 3 | 39,891 | 0 | ✓ | ✓ |\n| 绝区零（计算） | nap-formal-cache/516ed98507ce-run-1527792915 | 354 | 1 | 808 | 0 | ✓ | ✓ |\n| 崩坏3 | graphics-full-cache/54e3ad4dfd22-run-87670355 | 15,790 | 494 | 70,740 | 0 | ✓ | ✓ |\n\n全部镜像仍为 **ready 未启用**；工具自述范围明确不含启用、游戏读取与帧时间。\n
\n### 绝区零图形根签名：D3D12 侧代理 DLL 已就绪并离线验证通过\n\n研究目录 `/home/busyo/.local/state/hoyo-center/shader-research/nap-d3d12-proxy/`（不进入游戏目录、Prefix 或兼容工具）：\n- `d3d12_proxy.c` / `d3d12.dll`：转发代理，8 个导出全部转给 `d3d12_real.dll`（原装 vkd3d-proton 副本），只钩 `D3D12SerializeRootSignature` 与 `D3D12SerializeVersionedRootSignature`，把**完整序列化 blob**（hex）连同参数／range／静态采样器结构写 `HOYO_PSO_ROOTLOG`。\n- `game/`：游戏根目录的**符号链接农场**（43 个条目全指向原文件），只额外放 `d3d12.dll`（代理）与 `d3d12_real.dll`。Wine 把符号链接所在目录当作 exe 目录，因此代理被优先加载，而游戏文件一个字节未改。\n- `rsgen.py`：日志 → 去重根签名 `.rs` 文件＋manifest；`nap_root_cross.py`：既有图形输入 × 候选根签名 的笛卡尔积；`nap_root_oracle.py`：跑原装探针并用「是否出现 `*.cache.write`」做命中判定，且**只有 `PSO_CREATED` 才可判定**，否则记 `not-evaluable`。\n- `run-capture.sh`：按用户既有启动方案（`umu-run`＋dwproton＋`ZZZWine`＋`-use-d3d12`）运行农场 exe，只多两个环境变量（日志与独立缓存目录）。\n\n离线实测（未启动真实游戏）：\n1. 探针在代理下正常出图：日志写出 `{"seq":1,...,"blob_len":68,"blob_hex":"44584243…"}`，`DXBC` 头即 D3D12 序列化根签名。\n2. 该 blob 喂回探针 `rs=` → 反序列化成功（无 `ROOT_FAIL`），PSO 仅因根签名与该 shader 不匹配返回 `80070057`，符合预期。\n3. oracle 判据守护生效：0 条 `PSO_CREATED` 时判 `not-evaluable`，不会把失败误判成命中。\n\n待办：等用户按 `run-capture.sh` 跑一次游戏（进战斗 1–2 分钟、正常退出）后，取真实根签名重编译 1,146 条图形输入并做离线命中判定。\n
\n### 库身份失效：四款 D3D11 库 + 绝区零两条后端全部实测（只读）\n\n工具：`hoyo-center --shader-prewarm -check-library <任务目录> -archive <归档> -probe <探针> -game <id> -game-version <版本>`。\n关键细节：`-probe` 必须给**任务目录里那份**探针（身份里的 `probe_sha256` 指向它），用别处的 `compile_pairs.exe` 会因哈希不同一律判「已变化」。\n\n| 库 | 版本 | 同身份 | 版本+1 |\n| --- | --- | --- | --- |\n| 原神 | 7.2.0 | 通过（输出库文件哈希） | 拒绝：「游戏版本、归档、兼容工具或驱动已变化」 |\n| 星铁 | 4.7.0 | 通过 | 拒绝 |\n| 星布谷地 | 1.0.0 | 通过 | 拒绝 |\n| 崩坏3 | 9.2.0 | 通过 | 拒绝 |\n| 绝区零计算 | 3.4.0 | 通过（`nap-formal-identity-check.json`：身份与哈希有效、改探针被拒） | — |\n| 绝区零图形 | — | 通过（本轮早前实测：改探针字节即换身份键） | — |\n\n证据：`library-identity-audit-20261205.json`。全程只读，未启用任何库。\n
\n### 星铁对象闭环复核（只读，逐份对账）\n\n对 `sr-real-graphics-archive-t9v8iteo` 做全量对账（证据 `sr-object-closure.json`）：\n- 归档 `.dxbc` 文件 28,651 份；`pre-raster-chains.txt` 引用 25,863 份、`ordinary-stages.txt` 引用 6,637 份；\n- 两路并集 28,651 份 = 全部文件，**未引用程序 0 份、引用缺文件 0 份**；\n- 之前列为「未纳入任务的 11 个无 position 输出 VS」全部出现在阶段链里（25,863 中），并非漏编译，只是不作为独立任务登记。\n\n结论：星铁当前归档**无未闭环对象**；验证契约里所指的「剩余 4 个对象」是同资源块重扫的旧指代，该块已于早期闭环（见本文件第 64 行记录）。\n
\n### 资源限制与监测证据汇总（只读）\n\n| 库 | memory.jsonl 采样 | 运行期最低可用内存 | 观测到 GPU 活跃峰值 |\n| --- | --- | --- | --- |\n| 原神 | 9,608 | 15,046 MiB | 482 MiB |\n| 星铁 | 21,649 | 19,268 MiB | 472 MiB |\n| 星布谷地 | 661 | 21,373 MiB | 432 MiB |\n| 崩坏3 | 21,425 | 19,698 MiB | 516 MiB |\n| 绝区零计算 | 39 | 21,934 MiB | 371 MiB |\n\n证据：`task-resource-monitor-audit.json`。监测记录为任务自身写入（`memory.jsonl`），全程未出现内存耗尽或换页异常；预热额度为 20 逻辑核／16 GiB、禁止换页，接续任务沿用同一配置。\n\n「重建」入口实现说明：界面主按钮「构建并验证」即为重建入口——身份变化时后端返回「请重建预热库」，用户按同一按钮即以当前身份重新生成新库，旧库保持原样不被复用；驱动侧另有一份内容寻址归档独立保存（`task.go` 中 `Preserve the content-addressed source independently of driver cache rebuilds`）。\n


### 图形归档支持真实根签名（`rs=`），替代虚构 `root=`

背景：用虚构根签名规格（`root=64,64,32,16`）编译出的条目，其缓存键与游戏不一致，游戏读不到（见上文图形侧 0 命中）。

本轮改动（`internal/shader/graphics.go`）：
- 清单新增 `roots`（sha256 → `.rs`）；根签名 blob 存放在归档 `dxbc/<sha256>.rs`，与其他程序一样做哈希校验。
- 图形管线行可写 `rs=dxbc/<sha256>.rs`，此时不再需要 `root=`；同时给出两者直接报错。
- 校验：未登记的根签名被拒、登记与引用不一致被拒、根签名内容被改即哈希不匹配。
- `files` 清单包含根签名，因此任务目录快照与内容寻址归档会一并复制、逐份校验。

工具侧（`tools/shader-probe/stages/build_graphics_archive.py`）：新增 `--root-map <json>`，键为 1 基输入行号（或原行 sha256），值为运行时抓到的序列化根签名文件；生成归档时自动去掉 `root=`、写入 `roots` 与 `rs=`。

实测（离线）：
1. 用真实抓取的 2 份 `.dxil` ＋ 1 份根签名 blob 打包 → `emitted=1, code=2, roots=1`，生成 `rs=dxbc/b232c5ed….rs`。
2. `hoyo-center --shader-prewarm --check-archive` 通过：`Lines=1, Files=3, Stages={ps:1,vs:1}`。
3. 改动那份 `.rs` 一个字节 → 立即报「根签名哈希不匹配」。
4. Go 测试新增 `TestGraphicsArchiveAcceptsRootSignatureBlob`、`TestGraphicsArchiveRejectsUnregisteredRoot`、`TestGraphicsArchiveRejectsMixedRootSpec` 全部通过；`go vet`、`go test ./...`、`./build.sh` 通过，`dist/hoyo-center` 已安装。

⇒ 用户按 `run-capture.sh` 抓到真实根签名后，可以直接生成「游戏可读」的图形归档，无需再改代码。


### 离线闭环已验证：抓取日志 → 二分解析根签名 → 生成 `rs=` 归档 → `--check-archive` 通过

三段串起来跑通（全程离线、只用任务自有 `/tmp` 缓存与测试 Prefix，未启动游戏）：

1. **探针新增 `rswrite=<path>`**（`tools/shader-probe/stages/compile_graphics.c`）：按 `root=` 构造根签名时把**序列化 blob** 原样写出，得到带正确 flag 的真实根签名文件。实测写出 208 B、开头 `DXBC`，再以 `rs=` 回灌仍然 `PSO_CREATED`（往返一致）。
2. **`nap_rootsig_pipeline.py` 重写**：按状态**二分判定**（整批零 `.cache.write` ⇒ 命中；有写入就对半拆到具体状态），每轮用独立缓存目录并只从游戏缓存重新播种（防止自己上一轮写下的条目造成假命中），新增 `--root-map-out`。
   实测 3 个状态、1 份根签名：`resolved=2 pending=[2]`，5 轮完成，`root-map.json` 正确输出 2 条。
3. **`build_graphics_archive.py` 收尾**：`--root-map` 里没解析到的行整行丢弃（连同它的 shader 不登记），计入 `skipped.unresolved-root-signature`。
   实测 3 行输入 → 打包 `emitted=2, code=2, roots=1, skipped{unresolved-root-signature:1}`，`--check-archive` 返回 `Lines=2, Files=3, Stages={ps:2,vs:2}`。

⇒ 用户跑完 `run-capture.sh` 后，一条命令即可得到「键与游戏缓存一致」的图形归档，不再有手工环节。
注意：探针源码已变更（`rswrite=`），新的绝区零图形任务身份会随之变化；现有 23 条图形库本来已知无效（0 命中），重建不影响已通过的四款。

## 2026-12-06 · 绝区零图形：根签名与管线一一对应抓取 + 直通归档流水线（离线全链路已验）

**改了什么**
1. D3D12 代理（`nap-d3d12-proxy/d3d12_proxy_v2.c` → 农场里的 `d3d12.dll`）：在 `CreateGraphicsPipelineState` 那一刻同时记录 真实序列化根签名 blob（`root` 行）、VS/PS 字节（`psodump/<stage>-<hash>.bin`）、8 个 RTV 格式、DSV、采样数、逐 RT 混合、剔除、深度/模板、`a2c`/`ibl`、拓扑、逐顶点布局（含语义名与格式）。根签名不再事后二分反推。
2. 探针 `tools/shader-probe/stages/compile_graphics.c`：`rs=` 走**直接** `D3D12CreateRootSignature`，原样吃游戏写出的 blob（不再反序列化后重写 flag）；新增 `topo=`、`st=`（模板 11 项）、`a2c=`、`ibl=` 解析并落到 PSO 描述。
3. 新脚本 `build_graphics_archive_from_proxy.py`：抓取日志 → `d3d12-graphics-v1` 归档（`graphics.txt`／`graphics.json`／`dxbc/`），未覆盖项如实计数，`captured_states = emitted + skipped`。
4. 新脚本 `nap_graphics_from_proxy.py`：一条命令串起 转换 → `--check-archive` → 原装 vkd3d-proton 冷编译 → 热跑复用 → 审计 json。

**离线实测（合成抓取，未启动游戏）**
- 转换：`captured_states=3, emitted=2, skipped={per-instance-input-layout:1}`
- 归档自检：`Lines=2, Files=3, Stages={ps:2, vs:2}`
- 冷编译 `total=2 failed=0`；热跑 `total=2 failed=0`；vkd3d 缓存 640 B → 640 B（复用生效）
- 正式任务流程（`--game nap`，临时 cache/data 根）：`state=ready`，编译 2/2、命中验证 2/2、6 份只读库哈希落盘、身份含新探针哈希 `c985549e…`
- 门禁：`go vet -mod=mod ./...`、`go test -mod=mod ./...` 全通过；提交 `fd3400b`

**仍未完成**：真实抓取一轮（进战斗后正常退出）才能把战斗期管线纳入覆盖；在此之前绝区零图形覆盖面仍以已抓取状态为限，缓存不启用。

## 2026-12-06 · 绝区零图形首轮真实抓取：24 条管线带真实根签名，键与游戏缓存核实一致

- 抓取：run-capture.sh（用户已配置的 umu-run＋dwproton＋ZZZWine＋-use-d3d12，另加代理与独立缓存），约 4 分钟；rs-live.jsonl 19 条根签名＋24 条 gps（全部 hr=0，7 条带逐顶点布局），psodump 35 个 shader 文件；抓完用 TERM 结束本次实例。
- 归档：build_graphics_archive_from_proxy.py -> captured_states=24, emitted=24, skipped={}, code=32, roots=16。
- 正式任务流程：state=ready，编译 24/24、命中验证 24/24、0 未命中；身份 1b7aaa0bee0d1a79…，探针 c0f33a69…，6 份只读库哈希落盘。
- 游戏键一致性（决定性判据）：以游戏自身 vkd3d-proton.cache（21,090,024 B）与 .cache.write（61,320 B）播种到临时目录复跑探针，RESULT total=24 failed=0，.cache.write 仍 61,320 B（0 新增写入）→ 这 24 条键就是游戏的键。只用 .cache 播种会出现 7,152 B 新增写入，那是上一轮会话未合并的条目。
- 探针补齐：il= 支持逐顶点／逐实例分类与步进率；blend= 单字段承载全部渲染目标（归档禁止重复字段）。
- 如实缺口：覆盖＝抓取范围（本次标题／登录界面 24 条），战斗／场景管线未覆盖；缓存未启用。

## 绝区零图形/计算 第 2 轮抓取（标题 + 登录 + HIA 大厅场景）

- 新代理在 PSO 创建时同时记录根签名与管线状态；本轮 308 条 gps、25 条 cps、51 个根签名 blob。
- 图形：282 个状态去重后 173 条可编译（108 条缺根签名 blob 如实跳过），任务 173/173 编译 + 173/173 新进程验证，state=ready，未启用。
- 计算：25 个状态去重后 21 条，任务 21/21 通过，state=ready，未启用。
- 游戏自身缓存对账：用游戏 vkd3d-proton.cache(22:12) 与本会话 live-cache(00:43) 播种后，标题界面 139 条 0 新增写入（键命中，已证）；大厅新增的 34 条来自 01:10 那局、该局被强杀未刷盘，暂不可判定。负向对照：空缓存 3 条 → 936 B 写入，判据有效。
- 探针修正：compile_compute.c 的 rs= 路径需在空格处截断（原先整串当路径导致 fopen 失败 → E_FAIL 0x80004005），并补序列化根签名 blob 的反序列化回退。

## 绝区零根签名：确定性与静态可推性（离线）

- 对 nap-d3d12-proxy/rs-live.jsonl 中 308 条图形 PSO 记录做分组统计：按 (VS,PS) 分组共 99 组，每组恰好 1 个根签名（没有任何一组对应多个根签名）；按 PS 单独分组出现 1 组两个根签名，说明 VS 也参与决定。
- 结论：根签名是 (VS,PS) 的确定函数。对已抓到的配对可直接复用根签名，无需二分反推。
- build_graphics_archive_from_proxy.py 增加配对复用：某条管线缺根签名 blob 时，用同 (VS,PS) 已抓到的根签名补齐，输出 recovered_roots 计数。合成用例 recovered=1 通过；真实本轮抓取 recovered=0（108 条缺 blob 的状态，其配对本身也没抓到过 blob），如实保留为缺口。
- 根签名 blob 均为 208 字节 DXBC+RTS0 容器，内容为偏移式序列化（首个字段后跟偏移表），与标准 D3D12_ROOT_SIGNATURE_DESC 平铺布局不一致；因此「按 shader 寄存器用量静态推导根签名」的规则尚未解码出来，属于未证成项。

## 绝区零根签名结构解码（离线，原装 vkd3d 反序列化）

- 新工具 tools/shader-probe/stages/rsdump.c：调用原装 d3d12.dll 的 D3D12CreateRootSignatureDeserializer，把抓到的序列化 blob 还原成描述并打印。
- 51 个抓到的根签名 blob 全部反序列化成功（0 失败），证据 nap-d3d12-proxy/nap-rootsig-descriptors.json 与 .txt。
- 结构结论：根签名 = VS 部分 + PS 部分。param0 可见性为 VERTEX、只由 VS 决定；param1（srv+cbv）与 param2（sampler）可见性为 ALL、只由 PS 决定。29 个 VS 各自对应唯一 VS 部分、37 个 PS 各自对应唯一 PS 部分，冲突数均为 0。
- 表内计数随 shader 变化（srv 最多 24、sampler 最多 16、cbv 最多 5、uav 最多 3），不是固定模板。
- 静态全量推导仍未证成：需要从 DXIL 元数据读出每条 shader 的绑定计数，llvm-dis 拒绝 DXIL 的 LLVM 3.7 bitcode，PSV0 的资源表布局还没解码。

## 绝区零抓取增量合并与着色器资源可见性（离线）

- build_graphics_archive_from_proxy.py 新增 --merge：把新一局的抓取并入已有归档，保留 dxbc/ 目录，去重后输出 added 计数；无新增时证据文件与合并前逐字节一致，库身份不会白变。
- nap_graphics_from_proxy.py 新增 --merge 透传，一条命令即可「再抓一局 → 并入同一归档 → 校验 → 冷编译 → 热复用」。
- 离线实测：先从真实日志生成 173 行归档，截断到 50 行模拟旧归档，再 --merge → emitted=173、added=123，graphics.txt 与全新构建完全一致；--check-archive 通过（Lines=173、Files=125、ps/vs 各 173）。
- 顺带确认：VKD3D_SHADER_DUMP_PATH 能拿到 vkd3d 的 SPIR-V 与根签名转储；PS 的 SPIR-V 里资源是 DescriptorSet 0 的普通描述符变量（带 heap 槽位），因此「某条 shader 用了多少资源」是可机械统计的，为继续验证「根签名能否由 shader 静态推导」提供了入口。

## 绝区零计算侧缓存键对账（离线，新增判据）

- 新工具 `tools/shader-probe/stages/nap_compute_cache_oracle.py`：把游戏自身的 `vkd3d-proton.cache` 播种到独立缓存目录，用原装 vkd3d-proton 跑一批程序，出现 `*.cache.write` 即该批至少有一条未命中；对未命中的批做二分，直到定位到具体条目。复用单个 Xvfb（`--display`），单批约 0.8 秒。
- 抓取得到的 21 条真实根签名计算归档：**21 条全部命中、0 新增写入**（1 批收敛）。
- 早期「由引擎规则静态推导根签名」的 354 条计算库：整批复跑写出 55992 字节新条目；逐条二分判定 **命中 64 / 未命中 290**（687 批）。该库不随交付发布，覆盖口径已从 354 改为 21（见 `docs/shader-coverage-report.md`）。
- 负向对照：空缓存播 3 条会产生写入，判据「有写入＝未命中」成立。
- SPIR-V 侧无法反推根签名资源数量：vkd3d-proton 把根签名压成 descriptor heap 形式，`.spv` 里只有 14 个 `OpVariable`、无 image/sampler 类型，per-resource 描述符不存在（与既有结论一致）。

## 2026-12-06 崩坏3「未命中」结案与发布库完整性

验证契约点名的「崩坏3 全量验证出现缓存未命中」已结案，证据 `shader-research/bh3-miss-closure.json`：

- 已发布的崩坏3 库 `54e3ad4dfd22-run-87670355`（15,790 项）自带 `verification-round-1.json`：494 批全部 Complete、
  hits 70,740、**misses 0、missed_batches 0**。
- 契约里的未命中属于被否决的 round-1 运行（13,468 项、377 未命中、`usable=false`，从未发布）
  以及其中间修复快照（5 处未命中）。它们不是当前库。

同时重跑 `shader-research/published-library-integrity-check.json`：6 份发布库（原神 104,119／星铁 28,642／崩坏3 15,790／
星布谷地 9,992／绝区零图形 23／绝区零计算 83）的 6 份库文件哈希全部一致、state=ready、enabled=false。
一台旧 schema（identity version 2，崩坏3 8.8.0）的重复库 `11bca76a91c3` 已移出默认缓存根至 `shader-research/superseded/`，
界面不再显示重复行。

## 2026-12-06 第三方方案核对：SCSKiller（GPL-3，只读参考，未引入任何代码）

来源：github.com/BlueHeisenberg/SCSKiller（Windows 原生，4.9k★）与其 Linux 非官方移植 Shaderless。读取方式为只读）；
**未复制其代码，仅记录公开技术事实**，避免把 GPL-3 组件混入本项目。

对本项目直接有用的四条事实：

1. **Unity DX12 静态拿不到根签名，业界结论与我们一致。** 其 `UnityReader` 注释原文：Unity 的 d3d11 平台 blob 同时被
   DX11／DX12 播放器使用，「No root signatures ship (Unity builds them at run time): DX12 needs a recording」。
   其 `plan-rules.json`（根签名重建规则表）没有任何 Unity 条目。也就是说：市面最成熟的工具对 Unity D3D12 也只做
   「静态列 shader + 运行时录制管线」，与我们采用的路线相同。此前那条「静态挖格式」可以彻底收口。
2. **Mesa 的缓存键是内容 + 驱动 build，不含 exe 名**（原文：`MesaLinux` 一节「Mesa keys its cache on content and the
   driver build, so the warm and the game take the same variables」）。这解释了为什么我们的 `hoyo_pairs.foz` 由
   `compile_graphics.exe` 生成、却能被游戏进程读取；也说明驱动 build 变化必须让库失效——我们身份键已含驱动。
3. **vkd3d-proton 自己的翻译缓存文件名可能带 exe 名**（原文：`vkd3d-proton.<exe name>.cache` 位于
   `VKD3D_SHADER_CACHE_PATH`）。本项目实测该版本的绝区零写出的是不带前缀名的 `vkd3d-proton.cache`／
   `.cache.write`，故现有对账方法成立；但换 vkd3d-proton 版本后必须重新确认这一点，否则「启用」时文件可能对不上名。
4. **AMD 侧细节（Windows 驱动）**：其 D3D12 缓存按阶段、非状态无关，且用「创建耗时 < 3 ms 判为命中」；
   Mesa/RADV 走的是内容键，与本项目判据（缓存零新增写入）一致，我们的判据更严格，无需改动。

结论：不引入第三方组件；绝区零图形继续按「抓取 + 归档 + 真值对账」推进，静态一侧已无剩余可行路径。

## 2026-12-06 启动读库路径离线验证（不启动游戏）

用真实 Mesa 走了一遍「启用后游戏读库」的那条路径，证据 shader-research/mount-read-path-proof.json：

- 按 shader.PlanMount 的同一命名把发布库（绝区零计算 83 条）拷成只读副本 hoyo_KEY.foz 与 hoyo_KEY_idx.foz，
  设置 MESA_SHADER_CACHE_DIR ＋ MESA_DISK_CACHE_DATABASE=1 ＋ MESA_DISK_CACHE_COMBINE_RW_WITH_RO_FOZ=1 ＋
  MESA_DISK_CACHE_READ_ONLY_FOZ_DBS=hoyo_KEY。
- 对照（可写单文件新缓存）：RESULT total=83 failed=0，新建 10 个缓存文件 —— 探针确实在编译、驱动确实在记。
- 游戏侧挂载（只读库）：RESULT total=83 failed=0，新建 0、变化 0 —— 83 条全部由只读库供给，没有任何写入。

图形库（23 条）同样跑了一遍：对照新建 10 个缓存文件，游戏侧挂载 RESULT total=23 failed=0，只读根下只多出两份 Mesa 记账索引（mesa_shader_cache_db/index、radv_builtin_shaders/index），没有任何 shader／pipeline 条目新增。

未证明的只剩一件：真正启动 ZenlessZoneZero.exe 读这份库（需用户同意后做）。用户现有 Mesa 缓存目录未被写入。
