# GI 7.2 阶段配对（离线研究）

只解析资源与核对 DXBC 签名，不调用 Wine、Proton、Vulkan，不生成驱动缓存。主程序不依赖这些开发工具。字节码与产物不入库。

## 运行

先按上级 README 准备 AnimeStudio 和 libooz。补丁对应固定上游提交 76234e9f6f5a839504f41f9612719529fe2309a5，仅应用一次。项目根目录执行：

```sh
repo="$PWD"
work="$HOME/.local/state/hoyo-center/shader-research"
git -C "$work/AnimeStudio" apply "$repo/tools/shader-probe/stages/animestudio-gi72-layout.patch"
git -C "$work/AnimeStudio" apply "$repo/tools/shader-probe/stages/animestudio-research-spool.patch"
mkdir -p "$work/spool"
dotnet build tools/shader-probe/stages/Stages.csproj -p:AnimeStudioDir="$work/AnimeStudio" -p:TargetFrameworks=net9.0 -p:RuntimeIdentifier=linux-x64 -m:2
cp "$work/ooz/liblibooz.so" tools/shader-probe/stages/bin/Debug/net9.0/linux-x64/AnimeStudio.Ooz.dll.so
mkdir -p "$work/stages-output"
cd "$work/stages-output"
systemd-run --user --wait --pipe --collect --unit=hoyo-shader-stages --setenv=DOTNET_GCHeapHardLimit=0x30000000 --setenv=HOYO_RESEARCH_SPOOL="$work/spool" --property=MemoryMax=1500M --property=MemorySwapMax=0 --property=CPUQuota=100% --property=Nice=15 --working-directory="$PWD" /usr/bin/dotnet "$repo/tools/shader-probe/stages/bin/Debug/net9.0/linux-x64/Stages.dll" "/path/to/game/YuanShen_Data/StreamingAssets/AssetBundles/blocks/00/06939758.blk"
systemd-run --user --wait --pipe --collect --unit=hoyo-shader-pairs --property=MemoryMax=700M --property=MemorySwapMax=0 --property=CPUQuota=100% --property=Nice=15 /usr/bin/python3 "$repo/tools/shader-probe/stages/pair_stages.py" "$work/stages-output" "$work/stage-pairs"
```

.NET / Python 仅为开发研究依赖。解析支持本轮验证的单段、未压缩 D3D11 程序表；配对输出 pairs.json、coverage.json、去重 DXBC 与 pre-raster-chains.txt（只含 VS/HS/DS/GS，供下一轮实际管线库验证）。

全量扫描时，将 Stages.dll 后的单个块路径替换为 `--scan "/path/to/game/YuanShen_Data"`，读取基础和 Persistent 热更新块；输出目录应使用新的独立目录，例如 stages-full。生成 inventory.json，重新独立清点全部有效 DXBC 的 SHA-256 与阶段，不依赖旧 /tmp 日志。对象输出名按输入路径＋CAB＋PathID 哈希，防止基础／热更新的相同 PathID 互相覆盖。

全量运行使用额外的 .NET GC heap hard limit（768 MiB）控制托管堆，配合 systemd 1500 MiB 总限制；第一次未设 GC heap 上限时观察到内存抵达 cgroup 上限并变慢，停止后重跑。上限不是对所有资源的读取成功保证。全量扫描的三个读取错误均为此额度下的内存不足；一处单独重跑成功，另外两处同为解压后约 425 MiB 的非 Shader CAB，使用 research-spool 补丁后成功读取、没有 Shader。该补丁仅在显式设置 HOYO_RESEARCH_SPOOL 时把超过 64 MiB 的解压流写入指定研究目录（DeleteOnClose），不往游戏目录写临时文件。分批补扫应保留每次 summary 和错误日志，按对象输出名及 DXBC 哈希合并，不能直接抹掉初次扫描的错误。

## 规则与边界

- 同一对象／SubShader／Pass，全局关键词、局部关键词、tier 完全一致；不按数组位置随机拼接。
- 代码为空时只沿元数据明确给出的 dependent blob index 取字节码，不猜来源。
- 核对 DXBC 真实阶段、引用边界和 VS→HS、HS→DS、HS／DS 补丁常量、DS→PS 签名；几何阶段走 VS→GS→PS（支持 OSG5 的 stream 0）。消费者只读取部分输出是合法的；PS 的 PrimitiveID、IsFrontFace、SampleIndex 可由光栅化阶段生成，不强求上游输出。
- 16 字节 SubProgram 尾部语义和三个额外程序槽的阶段名称仍未确定；对象尾部也保留未解析字节数，不宣称完整格式支持。
- 首轮单块：65 Shader、24,900 条阶段引用通过，2,974 组精确关键词与签名匹配（1,598 组去重字节码组合），涉及 16 HS＋180 DS。
- 本轮全量：2,414 块（含三处成功补扫）、1,857 Shader＋23 ComputeShader；104,202 份去重 DXBC 与先前全量清点完全一致。448,355 条图形阶段引用通过；15,502 组匹配、5,959 组去重完整链；去除 PS 后是 766 组预光栅化链（765 VS/HS/DS、1 VS/GS）。820 份特殊阶段全部覆盖，29 份不输出 SV_POSITION 的 VS 全部配入链，零未匹配项。
- 同一 Pass 可能同时有普通 VS/PS 变体与细分变体。没有 HS/DS/GS 的普通变体不应被报为缺少配对；本次有两条这样的阶段记录。
- 上述都是离线配对，不代表实际管线创建、驱动预热或游戏流畅度通过。

## 组合管线探针：本轮未整体通过

compile_pairs.c、dxvk-pair-compile.patch 与后续 dxvk-tess-metadata.patch 对应固定 DXVK 上游 829e377d2d5cf4b07455412fcabed66a1bf4390c，单独使用，不与上级的 @25 查询导出补丁叠加。补丁只加研究导出和拒绝诊断，不跳过管线合法性检查。研究版 DLL 只放独立工作目录，绝不能覆盖游戏 DLL。默认研究模式不创建窗口／交换链，不 Draw 或 Dispatch，只同步创建管线库并核对非空 Vulkan handle。后续新增 --stock-zero 模式，使用未修改的原装 DLL，提交全零参数的 DrawInstancedIndirect，并等待 EVENT query；无顶点／实例，不执行游戏 Shader。此模式用于触发真实管线创建与缓存查询，而不是把完成事件当作管线句柄证据。

首轮 766 组实测：几何 1 组成功；细分 765 组均因研究版 HS patchVertexCount 元数据为 0 被 DXVK 拒绝。几何组合新研究版进程读取 Mesa 只读库得到 4 hits／0 misses，文件只读且哈希不变；**原装 DXVK 的组合库重读尚未验证**。完整日志与资源采样保存在持久研究目录 pair-validation/。不能把此结果说成全部预热通过。

后续补上 IR SetTessControlPoints 的输入控制点数量到 patchVertexCount 的元数据传递（不改输出控制点数，不绕过检查），766 组研究版全部获得非空句柄，新研究版进程 1,819 hits／0 misses。但原装 pcos DXVK 读取研究版库时有 765 misses，证明不能把研究版库作为可直接交付的原装缓存。

改用原装 pcos DXVK 的 --stock-zero 路径生成库；主着色器库在新原装进程中 1,477 hits／0 misses，库文件 O_RDONLY 且哈希未变。另有 2 次辅助驱动内建着色器冷 miss，来自独立 radv_builtin_shaders 可写缓存；只预置这份辅助缓存、保持主可写缓存为空后，主库仍是 1,477 hits／0 misses，辅助缓存 5 hits／0 misses。不能省略这一差异或把辅助库预置描述成全部缓存从空开始。

验证产物：tess-validation/（修正研究版）、stock-pair-validation/（原装冷库与研究库兼容性反例）、stock-pair-self-read/（原装只读库＋空主可写库）、stock-pair-final-read/（额外预置内建辅助库）。这只验证阶段组合路径，不包括所有像素状态组合、优化完整 PSO 或实际游戏长帧改善。

run_pairs.sh 为本机 AMD／dwproton 研究 runner，需先在明确的独立研究目录准备 compile_pairs.exe、研究 DLL、dxbc/、列表及 Prefix；它不是通用安装器。watch_probe.py 仅停止传入的研究 service，监测每 0.5 秒的可用内存与 GPUActive，6 GiB 可用内存底线、GPUActive 较基线增加 2 GiB 时停止，不结束游戏。GPU 内核分配并不完全受 cgroup MemoryMax 约束，不能把限制当作绝对隔离。

## 计算对象布局审计（离线）

compute_metadata.py --layout <显式公开类型树JSON> <*.compute.raw ...>

按提供的扁平TypeTree节点(level/type/name/size/flags)完整读取对象并输出绑定和代码摘要，任何尾部/越界或DXBC容器损坏拒绝。布局不能由扫描器随意猜选，读取完整仍不证明绑定字段语义或D3D12根签名正确。当前仅在6个绝区零纯计算对象核对过。公开布局研究来源为UnityPy 1.25.4 wheel内resources/lzma.tpk（下载包保留MIT LICENSE），由tpk_ar 0.2.4读取，均留在独立研究目录，不作为程序运行依赖或随MIT发行包打包。使用前仍需核对数据包和依赖各自许可。没有把运行时附件参数/根签名缺项填成默认值。

计算审计现已区分DXBC-tokenized与DXIL；容器魔数同为DXBC，不能据此认为是传统着色器。dx_container.py依照本机LLVM公共格式头交叉核对ProgramHeader/PSV，校验资源范围、线程组并与Unity元数据匹配；不生成根签名，PSV余下签名表不冒充完整解析。原提取器已补DXIL分类，需新建归档重扫，勿覆盖旧验证输入。HOYO_COMPUTE_ONLY=1仅读取class72，配合HOYO_EXPORT_COMPUTE_RAW=1导出原始计算对象；它不会解析图形对象，也不能用于图形覆盖验收。

完成独立提取及补扫后，audit_containers.py <扫描目录> [补扫目录...] 逐文件核对文件名SHA-256和DXBC/DXIL结构，合并计数并保留程序来源。它只证明产物容器有效，不代表原始资源覆盖完整、完整PSO或缓存已验证；资源错误必须另外对照原扫描与补扫日志闭环。
