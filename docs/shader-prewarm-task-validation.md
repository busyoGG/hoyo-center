# 任务入口实测（2026-12-04）

- 原神 7.2.0 的现有特殊阶段归档，766 组，任务自动分成 24 批；读取默认 Proton 方案，未执行任何游戏启动脚本。
- 首次 init 因隔离桌面退出时 Wine 后台服务清理未完成失败，未生成 ready.json。修正为在 Xvfb 生命周期内只结束任务独立 Prefix 的 wineserver，再让 service 退出；没有结束游戏 Prefix。
- 修正后从全新独立 Prefix 完成初始化、全部 24 批冷编译和 24 批新进程只读验证。主缓存合计 **1,691 hits／0 misses**；所有批次 RESULT 条数吻合、failed=0；FOZ 只读打开，哈希未变，发布 ready.json（仍未启用到游戏）。分批进程数量不同，所以命中次数不能直接与上次单进程 1,477 比较。
- 当前源码另用单组归档跑过全部任务链：ready，主缓存 3 hits／0 misses。此次包括内存采样日志、任务结束时重新检查 GPU／驱动身份，以及改为按归档哈希而非驱动身份保存 DXBC。766 组全量跑使用的是这些收尾调整前的同一编译／验证逻辑，未把单组结果冒充当前源码的第二次全量测试。
- Ctrl+C 实测：task.json 写 canceled，未发布 ready.json；只停止任务的 service，另一个正在运行的预热任务未受影响。
- go test -mod=mod ./...、go vet -mod=mod ./...、shader 包 race 检查及主程序构建通过。dist/hoyo-center --shader-prewarm --help 可用，不初始化主窗口。

研究输出存于 ~/.local/state/hoyo-center/shader-research/task-validation/、task-current-validation/、task-cancel-validation/。默认生产目录尚未写入预热库，现有缓存配置、游戏文件、游戏 Prefix、原装 DLL 均未修改。未替换项目根目录的直启程序。

仍待完成：从游戏资源自动提取并整合普通阶段预热、原生 UI、游戏启动时的只读库接入、真实游戏长帧验收。当前 CLI 明确是特殊阶段实验任务，不是完整原神预热功能交付。

### MyGo实际绘制与取消点击回归

用MyGo ui.NewTester生成1100x1000明暗主题图并检查返回、历史选择/缺输入提示；图像保留shader-research/shader-page-current-light.png与-dark.png。为测试器绘制，不是用户真实缓存任务。新增internal/desktop/shader_progress_ui_test.go验证运行态显示原始未命中进度、构建按钮禁用、未完成不提供启用、取消仅发给当前页面的任务context（独立context不受影响）；取消请求不能提前清除busy或发布ready，模拟worker结束后移除取消入口。未调用真实任务/Wine/GPU/游戏。页面TestShader系列race、全项目Go测试、vet及构建通过。不以此替代真实启用后的读库验收。

### 恢复任务状态凭据修正

只读发现正在恢复复验的旧任务task.json仍为历史failed，原因ResumeVerification仅成功时写状态。新代码完成身份/输入/工具核对后写building并清理旧失败提示/完成时间；退出按实际结果写failed/canceled或成功状态。状态写入不生成ready.json，不放宽复验发布条件；安全检查拒绝的任务不改状态。新增resume_state_test.go验证失败/取消/成功落盘且不发布缓存。全测、shader race、vet与构建通过。运行中的旧程序不替换、task.json不外部手改；修正从下一次恢复任务生效。

### 恢复任务拒绝单文件链接

validateResumeInputs先前拒绝dxbc目录链接，但os.ReadFile/digest仍跟随批次文件或单份DXBC链接。现两类输入都改用有Lstat/打开后身份检查/大小上限的readRepairFile：批次<=1MiB，DXBC<=64MiB，再核对精确内容/哈希。新增resume_inputs_test.go确认实体文件通过、指向相同字节的外部链接仍拒绝、外部文件不变；测试不执行这些字节。Go全测、shader race、vet及构建通过。运行旧任务不换程序、输入不改动。

### 日志自身完整性凭据

新批次VerificationBatchEvidence保存LogBytes与LogSHA256，记录留存日志实际内容；源日志读取改用有打开后文件身份/长度检查的有限读取，不跟随链接。清点工具--logs在新凭据包含该字段时严格核对；旧证据未凭空补造历史哈希，仍可核对计数但不声称有生成时完整性凭据。Go回归核对真实内容哈希，Python回归拒绝错误指纹；全测、race、vet、构建及53项Python通过。正在运行的旧任务不换程序，此能力下一次任务生效。

### 只读打开必须成功

原execute仅查找hoyo_pairs.foz与O_RDONLY文字，会把ENOENT尝试算成功。新增readonly_trace.go按PID解析完整/unfinished/resumed openat，必须数据FOZ以只读模式成功返回非负fd；只打开索引、失败/未结束、不同PID续行、可写打开均不通过。8组回归及Go全测、shader race、vet、构建通过。未改正在运行的旧任务；后续任务使用更严格判定，当前仍不提前发布。此项证明至少一份同名数据FOZ成功打开，不代表逐命名空间覆盖或命中率（仍由独立统计、哈希与路径审计承担）。

### 新打开判定的真实日志抽查

TestLocalReadOnlyTraceEvidence仅显式HOYO_TEST_MESA_RUN时读取既有strace，不执行Wine/驱动。初次试图扫全部旧日志超过30秒终止，未产出全量通过结论；改为首个及末尾3个已完成批次共4份样本，3.19秒全部确认数据FOZ成功只读打开。未完成批次不取样。证据shader-research/bh3-readonly-trace-real-check.log；不把4份抽查当全量或游戏实际读库验收。全测、race、vet通过。

### 成功打开限定到任务warm目录

只读打开判定新增root参数，拒绝目录外同名库、相似前缀目录、未规范化路径和无法解析的相对路径；execute传入本任务warm目录。13组回归及4份真实已完成批次日志抽查通过，后者3.05秒。不替换运行中旧任务。编辑中读工具附加文本曾误写入task.go尾部导致构建失败，已删除非源码尾部并重新通过全测/race/vet/构建；没有运行该错误版本。路径文本检查不替代库文件完整性、链接校验和全命名空间命中统计。

### 两轮准备与逐批可写清理组合回归

新增builtin_round_test.go，在临时目录依次执行两轮prepareReadOnly→seedBuiltinCache→模拟主可写新增→resetVerificationWrites。确认轮间warm重建不会遗留辅助目录导致冲突；上一轮辅助写入不污染下一轮冷基线；逐批清理只移除主mesa_shader_cache_db、保留辅助基线和全部只读库哈希；源冷基线不变且准备操作不发布。此测试仅验证文件生命周期，未调用驱动、不能证明首批额外未命中已解决。Go全测/race/vet/构建通过，当前任务不换程序。

### 日志发布判定拒绝歧义结果与溢出

checkLog改用有限普通文件读取，要求恰好一条RESULT（避免首条成功遮住后续失败），热验证计数按uint64显式检查解析错误、不再忽略Atoi溢出。任意辅助未命中仍拒绝；存在正命中以布尔值判断、不累加溢出。留存凭据Complete同样要求单结果，累计计数超uint64明确停止。7组日志回归覆盖重复成功/失败、命中/未命中溢出、辅助未命中与无统计，Go全测/race/vet/构建通过。当前任务程序不换，原通过条件不放宽。

### 恢复导入已完成轮次缺失快照（尚未切换实测）

新增resume_evidence.go，恢复在building状态前读取任务内verification-round-{1..3}.json，要求完整批数/总数、批次唯一、轮次/Complete一致；日志必须同轮证据目录普通文件并与完成数、命中/未命中凭据一致，新版哈希存在时校验；快照清单路径逐个匹配、拒绝重复/外部路径/链接/指纹变化及总量超64MiB。历史快照传入verifyBatchesWithRepairs，在新warm候选准备后、任何验证进程前合库。8组验证回归与真实421批历史证据只读加载通过（0.25秒）。Go全测/race/vet/构建通过，未切换运行任务、不改库。接下来仍需验证首个新进程前实际补键的集成回归与历史轮次报告不覆盖策略，之后才能执行恢复。

### 恢复首进程前合库与旧报告归档回归

resume_merge_flow_test.go用真实格式合成快照+替代执行器确认：传入历史快照后首个warm执行前候选索引已含新增键，不需先跑一轮未命中；源cold字节未变且验证函数不发布。新增archiveResumeReports，恢复状态building之前将已完成轮次报告存入任务内唯一verification-history-*目录，附大小/SHA-256清单；原报告不删除，不覆盖既有历史目录。测试两次恢复归档独立、旧内容保留，取消/链接报告拒绝。Go全测/race/vet/构建通过。尚未实际切换运行任务，后续须处理多次恢复时历史报告中独有快照的累计导入，不能仅保留当前报告引用。

### 多次恢复累计保留历史快照

resume_history.go枚举任务自己的verification-history-*普通目录，读取不超过3个报告的manifest并核对报告大小/SHA-256，限制历史数量，拒绝链接/非法报告名/重复名称/指纹变化。恢复同时读取历史与当前完整报告；相同报告哈希去重，同一日志凭据完全一致只导入一次、不一致则失败，不同尝试的独立证据累计进入后续合库。回归：重复归档不重复导入、覆盖当前报告后早期凭据仍在、篡改历史和目录链接拒绝；全测/race/vet/构建通过，真实421批再加载通过。未切换任务。保留快照原路径，不把历史目录当可执行输入；未经新进程实测不发布。

### 真实恢复导入→正式合库串联演练

使用HOYO_TEST_MESA_RESUME_IMPORT=1，把正式loadResumeRepairEvidence返回的历史凭据交给applyRepairSnapshots；330组真实快照在临时副本补727键，源warm逐文件哈希不变，1.51秒，全程未执行驱动。测试固定本份历史证据的组数/增量，变更须重新审计。Go全测/race/vet/构建通过。独立新版cmd/shader-prewarm入口以唯一文件名保存，路径在shader-research/bh3-next-resume-binary.txt，nm确认包含恢复导入/历史报告校验/归档/seedBuiltinCache/正式验证函数；未替换旧运行程序、未启动新版。当前旧任务补编译仍在继续，最终冷日志和驱动身份需切换时核验。

### 历史报告归档半成品隔离

archiveResumeReports先写唯一隐藏.verification-history-pending-*暂存目录，全部报告/manifest完成且未取消后再rename为可读取的verification-history-*。失败留下本任务自己的隐藏证据，不删除源报告，也不让下次恢复把半成品当完整历史。测试第一份已写而第二份链接报错时暂存仍保留，枚举器不导入；已有重复归档、篡改、取消回归继续通过。Go全测/race/vet/构建通过。独立下一次恢复入口重新构建，路径文件已更新；旧程序保持不变，未运行新版。

### 跨尝试历史键端到端回归

resume_history_merge_test.go在同一临时任务保留两次完整报告，各含不同真实格式缓存快照，当前报告只指向最新一次；正式历史加载返回两份独立凭据，applyRepairSnapshots合并后索引包含原键+两份历史键，重复应用保持字节一致，不生成ready.json。回归通过；Go全测/race/vet/构建通过。未新增驱动任务，未接入真实游戏。生产代码未变化，已准备独立恢复程序无需替换。

### 旧任务→新版恢复交接准备

execute取消路径核实：systemctl --user stop仅指向本批hoyo-shader-*单元；shell的wineserver -k继承任务WINEPREFIX，不对游戏Prefix执行。启动一次性只读交接监测bh3-handoff-monitor.py，记录旧PID/exe/完整cmdline与/proc start_ticks，持续核对避免PID复用；仅检测到启动监测后新增的下一轮准备/验证进度才向旧预热主进程SIGTERM，身份不符/退出/30分钟期限不发信号。每秒只读日志，结果保存bh3-handoff-monitor-result.json，不启动新版/游戏、不改缓存。目的保留当前补编译成果，避免旧程序再跑缺少辅助缓存基线的一整轮。新版须待旧任务退出、互斥释放、最终冷日志和当前身份核验后手动由代理启动。
