# 绝区零 DX11 离线预编译

## 当前状态

目标是资源程序覆盖，不要求游玩或录制。真实游戏是否能以 DX11 正常运行、启动读库与实际收益尚未验证；引擎存在 API 选项不能代替运行证据。现有 DX12 缓存与此路线无关。

- 复用已完整解析的 1,961 个基础 Shader 对象，按 D3D11 平台与程序索引重新读取，199,895 条索引、81,949 份去重图形程序，零错误。
- 106 个 ComputeShader 对象通过真实入口代码字段恢复 284 份 DX11 计算程序，零错误。
- 127 个热更新 Shader 对象，33,666 条程序索引、18,706 份去重图形程序，零错误。基础与热更新合计 83,905 份程序：78,279 PS、5,315 VS、11 HS、16 DS、284 CS。
- 历史热更新输入中 3 个 Data 块已不存在；对当前替代的 3 块只读补扫，均无 Shader／ComputeShader 对象。不得把缺失路径的异常当成完整扫描成功。
- 旧基础扫描 11,470 个输入当前仍存在，大小与修改时间一致；这是连续性核对，不是旧资源内容哈希证明。

## 提取与编译单元

`tools/shader-probe/stages/normalize_nap_dx11.py` 复用完整对象元数据与压缩载荷，按平台段、程序偏移、长度、关键词及 code 字段提取，不搜索整个对象中的 DXBC 魔数。D3D11 包装长度由首字节类型确定（1／6／38 字节），与既有读取器规则对应。

`build_nap_dx11_archive.py` 建立程序归档：独立 VS、CS、精确关键词与签名匹配的细分阶段链，以及同 Pass／tier、接口兼容的 VS＋PS 支撑组合。

DXVK 的 `registerShader` 会请求单阶段管线库编译；`compileFragmentShaderPipeline` 生成独立 fragment GPL，深度等状态动态化。普通支撑组合用于触发有效图形调用与离线编译，不声称这些组合就是材质在运行时实际选择的组合；也不声称覆盖所有 RT 格式或 PSO。D3D11 的 SemanticIo 未启用，接口按位置／寄存器匹配，片段 Position 由光栅化生成（`dxvk_shader_io.cpp`）。

## 正式任务接入

DX11 归档通过 `backend.json` 显式声明 `{"version":1,"backend":"d3d11-v1","game":"nap"}`。未声明的 nap 归档仍按既有 DX12 规则解析，不能误发布成 DX11。后端标记计入归档哈希、内容寻址副本及任务身份。

仅有明确 `-force-d3d11` 且不含 DX12／Vulkan 冲突参数的方案可以显式启用 DX11 库。程序不替用户改默认方案，也不会自动启用库。GUI 沿用现有布局与进度／取消／检查入口。

## 已完成的驱动小批验证

24 项（普通图形、真实细分链与计算）已通过原装 dwproton DXVK 正式任务流程：冷编译 24／24，新进程整库单批 118 次命中、0 未命中，6 份只读库哈希一致，ready、未启用。

证据：`~/.local/state/hoyo-center/shader-research/nap-dx11-smoke-final-audit.json`。

全量输入库存已闭环；全量编译、游戏实际 DX11 支持与真实读库仍未完成，不得把此小批当作全量验收。

## 全量运行（进行中）

归档 83,905 份程序／83,960 项编译单元，严格哈希与阶段预检通过。普通像素程序使用有效 VS 支撑编译，其中 34 份来自不同 owner 的兼容 VS，只证明独立 fragment GPL 的编译覆盖，不是游戏真实跨阶段选择。

运行目录：`~/.local/state/hoyo-center/shader-research/nap-dx11-full-cache/e3d28198f291-run-1988751214/`。冷编译 4096 项／批，复验整库单批，20 编译线程、20 核／16 GiB、禁止换页。未启动真实游戏、未启用库。全量结果以最终审计为准。

## 来源与重建

`nap-dx11-program-provenance.json` 记录 83,905 份程序的 234,157 条来源引用，缺来源 0；当前基础资源无新增未扫描块。计算来源包含 106 个对象、596 条入口记录。

修订后的单次归档构建器可复现相同 83,905 份库存，生成 83,880 项编译单元；正在运行的增量 v1 含 83,960 项，两者差异是兼容辅助 VS 的选择及冗余支撑组合，并非程序库存变化。运行中输入保持不变，不为缩减 80 项中断重跑。此差异见 `nap-dx11-reproducibility-audit.json`，不宣称两个任务清单逐字相同。

```sh
python3 tools/shader-probe/stages/normalize_nap_dx11.py --output /新基础归一化目录 /nap-state-all /nap-state-retry353 /nap-state-retry354
python3 tools/shader-probe/stages/normalize_nap_dx11.py --output /新热更新归一化目录 /nap-dx11-hotupdate-stages /nap-dx11-hotupdate-finish
python3 tools/shader-probe/stages/extract_compute_programs.py --renderer 2 --layout /layout.json --objects-list /compute-inputs.txt --output /新计算输出目录
# 构建器的 --compute 需要 inventory.json＋dxbc/；计算输入内容须与对应报告逐哈希一致。
python3 tools/shader-probe/stages/build_nap_dx11_archive.py --output /新归档目录 --compute /计算库存目录 --exact /精确特殊阶段配对/pairs.json /基础归一化目录 /热更新归一化目录
```

## 编译输入最终核对

`audit_nap_dx11_units.py` 实读全部编译单元：83,905 份程序全部被引用、未知引用 0，78,279 份 PS 全部被引用，PS 接口错误 0，最终预光栅化阶段缺 position 输出 0。该核对只验证编译单元，不代表所有材质选择或所有运行时状态。单次重建的 83,880 项清单也通过同一检查。

证据：`nap-dx11-compile-unit-audit.json`、`nap-dx11-reproduced-unit-audit.json`、`nap-dx11-provenance-closure.json`。

## 散装资源补齐（最新库存）

旧工具只在 bundle 加载完成时处理对象，散装 SerializedFile 不触发该回调，之前返回 0 对象不能当扫描成功。修正 `Stages.cs` 后，7 个散装资源实读 172 个 Shader 对象（尾部归零），另导出 122 个 ComputeShader；全部解析零错误。散装图形 6,118 份中新增 332 份（240 PS、91 VS、1 GS）；计算 515 份中新增 273。

最新完整程序库存 **84,510**：78,519 PS、5,406 VS、11 HS、16 DS、1 GS、557 CS。保留原任务所有输入，增补 **604 项编译单元／605 份新增程序**，最终任务 **84,564 项**。归档 `nap-dx11-final-incremental-archive-v4` 通过严格哈希与阶段预检。

基础任务通过后，`--seed-library` 在新任务目录复制其已验证库（身份必须相同，扩展清单必须完整包含种子输入），只冷编译新增单元，再对最终 84,564 项进行新进程整库单批复验。不会修改原库、不重新冷编译全部旧程序。

## 当前验收进度

块资源基础任务已验证：83,960 项、新进程整库单批、316,895 次命中／0 未命中，6 份库哈希一致，ready、未启用（`nap-dx11-blocks-final-audit.json`）。

包含散装资源的最终任务：`nap-dx11-final-cache/98285adddc79-run-1720714717`，已复用 83,960 项已验证缓存并实际冷编译新增 604 项，20 个增量批次全部成功。当前进行 84,564 项整库单批复验；是否通过以 `nap-dx11-final-audit.json` 为准，运行中不计作已验收。

最终库存 84,510 份程序均有来源，共 244,314 条引用；计算含 228 个基础／散装对象、1,199 条入口，热更新另 2 个计算对象的 3 份程序全部与库存重复。

真实游戏 DX11 可运行性、真实读库及命中证据仍未验收，须用户单独批准。当前默认 DX12 方案、游戏文件、用户 Prefix、原装 DLL 和已有游戏缓存均未修改。

## 最终离线验收（2026-12-06）

最终任务 84,564 项／84,510 份程序，新增 604 项实际冷编译成功；新进程整库单批 **318,749 hits／0 misses**，零失败，成功只读打开任务库，6 份库哈希不变。最终审计 `nap-dx11-final-audit.json` 与日志、报告逐项一致。

已发布：`~/.cache/hoyo_center/shaders/98285adddc79-run-1720714717`（约 800 MiB，ready、未启用）；发布副本逐文件 SHA-256 及当前驱动／版本／工具身份检查通过，凭据 `nap-dx11-published-check.json`。完整过程日志仍在研究目录原任务中，发布目录的 `source-task.json` 指向原凭据。

界面支持 DX11 后端标签、构建、进度、取消、检查与显式启用；仅对明确的 DX11 方案启用，当前默认 DX12 方案保持不变。构建输出 `dist/hoyo-center`，未替换已安装程序。

**仍未完成：绝区零本体 DX11 是否正常运行、真实游戏读取库及可观测命中证据。需要用户另行批准，未通过前不称为游戏收益验收完成。**
