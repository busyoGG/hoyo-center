# 着色器预热依赖与发布限制

## 当前交付边界

目前 build.sh 只构建 Go 主程序；dist/ 仅有 hoyo-center。研究提取器不由 Go 链接或自动启动，未将 AnimeStudio/Ooz DLL、游戏字节码或预热缓存作为应用资源发布。**自动提取尚未交付**，不能把临时研究环境当成可分发依赖包。

## 本机源码核查

核查对象为研究目录中的 AnimeStudio，origin 为 https://github.com/Escartem/AnimeStudio.git，提交 76234e9f6f5a839504f41f9612719529fe2309a5；本地研究补丁另存于 tools/shader-probe/。以下是源码证据，不是完整法律意见。

| 部分 | 本机证据 | 发布处理 |
| --- | --- | --- |
| AnimeStudio 主项目 | 根 LICENSE：MIT，Radu / Perfare / Razmoth / Escartem 版权 | 若分发须保留通知；不能覆盖子组件单独许可 |
| Ooz Kraken 解码 | AnimeStudio.Ooz/kraken.cpp 文件头：GPL v3 或以后版本 | 不得按 MIT 组件打包；分发前满足适用的源码与许可义务 |
| Ooz 压缩代码 | compr_entropy.cpp、compr_kraken.cpp、compr_leviathan.cpp、compr_match_finder.cpp 等文件头：仅供教育用途、明确不是 GPL | 当前构建不得视为可自由分发的 GPL 或 MIT 解压库 |
| Ooz 实际构建 | CMakeLists.txt 的 OOZ_SOURCES 与本机 CMakeFiles/libooz.dir/link.txt 都包含 compr_*.cpp / compress.cpp | 关闭 BUN/EXE **不会**移除这些压缩源；当前 liblibooz.so 不能直接随应用交付 |
| SIMDe 等子组件 | 存在独立 SPDX / 版权信息 | 完整分发依赖审计仍待完成，不能用上层许可替代 |

## 下一项合理替代方案

1. 独立研究构建仅包含所需解码源的库，检查是否完全去除了教育用途压缩源与符号，再验证真实样本结果一致；这仍不使 GPL 代码变成 MIT。
2. 如以独立 GPL 提取工具交付，必须明确许可证、完整对应源码与修改、构建材料及所有子依赖，审计后再决定打包方式；仅拆成子进程不是自动豁免。
3. 若无法完成合规交付，则继续寻找许可明确的替代解码实现或用户提供的合法外部解码能力，不复制受限源码重贴 MIT 标签。

在这些事项完成之前，禁止把当前研究 Ooz 二进制放入 dist/，不将五款资源自动提取标成已交付。

## 仅解码构建实测（研究，不是发布批准）

新增 tools/shader-probe/build-decode-only.sh：明确只编译 kraken.cpp、bitknit.cpp、lzna.cpp，链接要求无未解析符号，检查 Ooz_Decompress 导出、不编译 compr_*.cpp / compress.cpp。不下载依赖、不改原库、不写 dist。

本机独立构建成功。将它放进提取器独立副本后，原神 03111883.blk 样本取得 674 份 DXBC、零错误，与原研究解压库输出逐文件 SHA-256 完全一致；受限进程峰值69.5MiB，未运行Wine或GPU。首个按地址空间1.5GiB限制的.NET尝试失败，改用同为1.5GiB物理内存的systemd MemoryMax后成功，原失败日志保留。

证据：研究目录 ooz-decode-only/comparison.json、sample-cgroup/extraction.log、sample-original/extraction.log。这只验证一个原神样本，不表示所有游戏格式已交叉验证。仍须核对所有实际编入的头文件／SIMDe许可、GPL对应源码与分发方式；不能把此构建转称MIT。

## 头文件闭包与扩样核对

编译器 -MM 得到18份项目源／头文件，逐份SHA-256与SPDX清单存研究目录ooz-decode-only/header-license-inventory.json。实际SIMDe头分别标MIT与CC0-1.0，闭包未发现教育用途标记；bitknit.cpp、lzna.cpp、stdafx.h未单列许可头，不能仅因没有限制字符串就宣称许可完全核实，仍需核对上游来源与GPL对应源码交付。

新旧解码库扩样：星布谷地同一块1738份字节码、绝区零同一块6份，均零错误且新旧逐文件哈希完全一致。崩坏3样本在两个库下均出现869条Shader解析错误，不计为成功；当前隔离提取器的类型布局与该版本不匹配，输出部分字节码不能掩盖错误。星铁首个样本无Shader／无字节码，不能用空集合相等宣称通过。首轮漏传--game参数导致的失败保留，修正参数后用新目录运行，不覆盖日志。

### 非空星铁扩样与崩坏3停止条件

改用星铁真实含Shader的3b583e52dd604848a7f49c1de9221d9a.block：8,459份去重字节码，新旧解码库均零错误、逐文件SHA-256一致，证据game-comparison-v3.json。此结论只覆盖该块，不替代全量复扫。

崩坏3连续三次对照仍有解析失败：初始869条；开启既有sentinel参数后869条；独立副本改用后续解析依赖后861条。停止这条参数／替换依赖试错路径。可疑假设是当前提取器兼容全部对象布局；不把失败算成解码库通过，也不修改正在执行任务的归档或工具。所有失败目录保留。

构建脚本新增编译器版本及编译器实际非系统依赖闭包(dependencies.mk)，便于后续逐源审核。该记录不等于许可批准；原版研究库和发布目录均未被替换。

### 崩坏3对象层解码等价对照

不再沿Shader布局参数试错，改用独立ObjectAudit：仅加载同一块69c505427b0baf2f.wmv，逐对象读取原始内容、输出来源／类型／长度／SHA-256，不构造Shader类型。旧库与仅解码库均读出9,667个对象，加载错误0，逐对象身份、类型、长度与哈希完全一致，证据ooz-decode-only/object-comparison.json。受限单核／1.5 GiB串行运行，无Wine／GPU，未替换旧库。这证明该块的对象层解码一致，不能把Shader布局解析失败改写成完整提取通过，也不能代替五款全量资源覆盖或许可批准。

### 上游来源固定与逐文件对照

GitHub内容API两次返回403限流，改用只读源码克隆，未构建／执行上游程序。固定zao/ooz提交ff5aeb9e45e362e8d6bb1199aa82406285dd2a18及powzix/ooz提交05038060aa68f9187ae9923b2388ca8db40e58d1。AnimeStudio内kraken.cpp、bitknit.cpp、lzna.cpp、stdafx.h与zao上游逐字节完全一致，来源与README所述zao fork一致，SHA256保留ooz-license-upstream/file-comparison.json。powzix版本不相同，不能将其许可推断直接套到当前文件。两份上游bitknit/lzna/stdafx同样没有逐文件许可声明，上游README也无统一许可授权段；确认来源不等于消除了许可边界不清。kraken明确GPLv3-or-later、压缩源码受限的事实不变。当前仅解码二进制仍未批准分发，下一步应寻找带明确整体授权的解码实现或取得权利人说明；不把无文件头误判成公有领域。

### Rust替代候选（许可与功能仍待验收）

crates.io检索oozextract 0.5.7声明MIT，支持Kraken/Mermaid/Selkie/Leviathan/LZNA/Bitknit；固定上游源码8acaeb2bc375dd56c413a83aae4e87156136fdac。源码Cargo.toml含MIT声明，但仓库根目录无独立LICENSE文件；仍需核对授权通知、来源及完整依赖许可，不凭元数据直接批准分发。另有primase-oozextract和kraken-decode标MIT，后者只针对特定Kraken流，不能假定替代完整格式。源码未进入项目或dist。离线受限构建因缺test-log-macros失败，随后在独立研究目录启动--locked受限构建下载固定依赖（单核/1.5GiB/无swap/最多600秒），不运行游戏、Wine或GPU，不替换旧库。后续须适配研究ABI并真实样本对照，现未成功验收。

### Rust候选首个真实解码样本通过

候选原库debug构建成功，另建研究ABI包装以Extractor::read_from_slice提供Ooz_Decompress，拒绝空指针／无效长度、捕获panic、返回长度不符即失败，无回退旧库。包装在独立提取器副本替换其解码DLL，仅研究目录。原神03111883.blk输出674份非空DXBC、错误0，与原库逐文件SHA256完全一致；单核/1.5GiB受限，峰值72MiB，无Wine/GPU。证据oozextract-abi/gi-comparison.json与gi-sample/extraction.log。

包装初次无锁离线依赖解析因pin-project-lite撤回版本失败；使用上游已验证锁文件构建成功，锁文件保留，不能把构建成功当依赖安全审计完成。尚缺其他游戏／压缩类型样本、授权通知及全部Rust依赖审计，未批准分发，旧研究库和dist均未替换。

### Rust候选五款样本结果及依赖声明清单

串行受限CPU对照：星铁8459份、星布谷地1738份、绝区零6份，均与旧库逐文件SHA256完全一致且Shader提取错误0；崩坏3对象审计9667个原始对象一致、加载错误0，不把旧Shader布局失败算成功。原神674份结果保留。证据oozextract-abi/games-comparison.json、bh3-object-comparison.json。这仅是五款样本，不替代全量覆盖；没有Wine/GPU、没有改旧库或dist。

cargo metadata默认包含其他平台依赖，离线因未缓存Windows包失败；使用--filter-platform x86_64-unknown-linux-gnu --locked取得54个解析包的声明清单（包含解析图节点，不能声称都是最终编入库的组件）。除自行编写的研究ABI外均有许可声明，含MIT/Apache/Unlicense/Zlib组合及unicode-ident的Unicode-DFS-2016附加义务。oozextract、nu-ansi-term未发现根目录通知文件，仍需核对包内其他通知／上游授权，元数据不是完整审计批准。清单license-inventory.json与完整dependency-metadata.json保留；仍未批准随MIT主程序打包。

### Rust研究包装复现工具入库（非依赖打包）

自写ABI与构建脚本位于tools/shader-probe/decoder-abi/lib.rs、build-rust-decoder.sh，不含第三方源码。脚本要求固定源码提交且tracked内容未修改、拒绝覆盖已有输出，保留编译器、锁文件、源码版本、Linux依赖元数据及二进制哈希，离线构建不隐式联网；应由systemd约束单核/1536MiB/无swap。独立复建成功9.8秒、峰值311.6MiB；ABI空指针、负长度、零输出、损坏流拒绝测试通过；输出已存在拒绝通过。只在独立研究目录生成库，未替换旧提取器或dist，依赖许可通知未闭环，禁止将此脚本成功视为可发布。

### Rust正常构建依赖与解析图区分

cargo tree --edges normal,build证据保存oozextract-repro-build/normal-build-dependencies.txt。test-log虽然只在#[cfg(test)]源码使用，却在上游Cargo.toml被声明普通依赖，因此normal build实际编译它及env_logger等；不能仅凭用途从发布依赖清单排除。nu-ansi-term不在本次正常构建树，前次54包解析图包含非当前编入节点，已分开记录；oozextract本身缺少通知的问题仍未解决。不修改上游manifest以掩盖义务。

### 正常构建依赖通知清单（尚未批准分发）

新增tools/shader-probe/stages/audit_rust_notices.py，仅按已保存cargo tree正常/build构建身份匹配metadata，逐份记录实际LICENSE/COPYING/NOTICE/COPYRIGHT文件大小和SHA-256，不把全解析图的非编入包混入。通知缺失、空文件、链接、身份缺失/歧义需明确处置；输出永远不自动批准分发。实际清单保存oozextract-normal-notice-inventory.json；nu-ansi-term未被本次正常构建选中，oozextract通知缺失仍保留；本项目研究包装无独立通知亦单列，不伪造上游版权归属。49项Python回归通过。未加入dist、未更换原研究库。

### 上游在线复核：通知缺失不是本地漏下载

固定提交8acaeb2bc375dd56c413a83aae4e87156136fdac本地仓库树无LICENSE/COPYING/NOTICE，README无额外授权全文。只读GitHub API /repos/lvlvllvlvllvlvl/oozextract/license返回404；根目录contents API成功返回，与本地树一致、无通知文件。因此不可把404单独当网络失败或猜测文件名继续试，也不以MIT SPDX声明冒充已取得完整通知。原始响应保留oozextract-upstream-license-check.json、oozextract-upstream-root-check.json。未发issue、未联系作者、未更换版本、未打包。

此候选的发布阻碍：需上游提供该版本可适用的许可证全文与正确版权归属，或改用授权完整且通过同等真实样本验证的解码器。现有MIT声明是许可线索，不据此补造作者/年份。该依赖问题不阻止继续研究已提取归档、缓存命中与GUI验收，但自动提取分发不能记完成。
