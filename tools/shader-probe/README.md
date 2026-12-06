# 原神 D3D11 预热研究工具（不是应用功能）

验证「本机原神资源 → 真实 DXBC → 同款 DXVK → Mesa 只读预热库 → 新进程读取」。仅适用于本次已验证的 GI 7.2、AMD RX 7900 XT / RADV。结果和限制见 [研究记录](../../docs/shader-prewarm-research.md)。

Hoyo Center 仍是 Go / MyGo；这里的 C# 只用于临时调用 AnimeStudio 验证资源格式，不被应用编译或调用。没有内嵌第三方二进制或游戏字节码。

## 1. 在临时目录构建提取器

需要 .NET 9 SDK、CMake、C++ 编译器、Git。以下从项目根目录运行：

```bash
repo="$PWD"
work="$HOME/.local/state/hoyo-center/shader-research"
mkdir -p "$work"
git clone https://github.com/Escartem/AnimeStudio.git "$work/AnimeStudio"
git -C "$work/AnimeStudio" checkout 76234e9f6f5a839504f41f9612719529fe2309a5
cmake -S "$work/AnimeStudio/AnimeStudio.Ooz" -B "$work/ooz" -DCMAKE_BUILD_TYPE=Release -DOOZ_BUILD_BUN=OFF -DOOZ_BUILD_EXE=OFF
cmake --build "$work/ooz" --target libooz -j4
mkdir "$work/extractor" "$work/output"
cp "$repo"/tools/shader-probe/Extract.{cs,csproj} "$work/extractor/"
dotnet build "$work/extractor/Extract.csproj" -p:AnimeStudioDir="$work/AnimeStudio" -p:TargetFrameworks=net9.0 -p:RuntimeIdentifier=linux-x64
cp "$work/ooz/liblibooz.so" "$work/extractor/bin/Debug/net9.0/linux-x64/AnimeStudio.Ooz.dll.so"
```

依赖和研究产物留在上述独立持久目录，避免 `/tmp` 清理造成样本与日志丢失。AnimeStudio 的 NuGet 依赖在本次构建有已知漏洞警告，不将其打包进主应用。AnimeStudio 主许可证是 MIT，Ooz 解压组件的文件头另有 GPL-3.0-or-later；正式集成前必须单独处理依赖与许可证，不把根目录 MIT 当成全部组件的授权。

## 2. 只读提取明确选定的资源块

```bash
cd "$work/output"
dotnet "$work/extractor/bin/Debug/net9.0/linux-x64/Extract.dll" "/你的原神目录/YuanShen_Data/StreamingAssets/AssetBundles/blocks/00/03111883.blk" > samples.jsonl 2> extract.log
```

该块是本机 7.2 的样本，不保证其他安装或版本同名。提取器接受一个或多个明确文件路径，不自动扫描全部游戏。关闭 AnimeStudio 的 split 合并和依赖追踪，逐 bundle 释放内存。只在当前临时工作目录写入 `dxbc/` 和调用方指定日志。DXBC 由 SHA-256 去重，检查容器长度、chunk 偏移和 Shader 阶段；是否可用再由 D3D11 创建验证。

也可显式扫描本地基础和热更新的全部 .blk：

```bash
dotnet "$work/extractor/bin/Debug/net9.0/linux-x64/Extract.dll" --scan "/你的原神目录/YuanShen_Data" > all-samples.jsonl 2> scan.log
```

输出 `inputs.json` 与 `summary.json` 记录扫描范围、文件数、对象数、唯一 DXBC 和读取错误。输出目录应新建；超过一个游戏版本不要混用输出目录。

这不是通用 Unity Shader 导出器：只扫描当前 GI Shader / ComputeShader 对象中的未压缩 DXBC。扫描了所有 .blk 也不等于已覆盖其他存储形式或所有 ShaderVariantCollection 引用。

## 3. 冷缓存与只读预热库比较

需要 MinGW-w64、Xvfb / xvfb-run、strace 和本机可运行的 Proton。脚本会创建新的测试 Prefix、缓存根及 DXVK 副本，不使用真实游戏 Prefix。游戏字节码只用于创建 Shader，不 Draw / Dispatch。

```bash
bash "$repo/tools/shader-probe/check-cache.sh" /usr/share/steam/compatibilitytools.d/dwproton/files "$work/output/dxbc" "$work/cache-check"
```

脚本硬件筛选为本次验证的 AMD RX 7900 XT。重复验证要传入不同的新目录，不覆盖已有输出。程序保留 3000 ms 等待 DXVK 后台编译，这是**研究样本参数，不是任务完成判据**；成功还必须有冷缓存未命中、暖缓存零未命中、只读打开记录及文件哈希未变。输出路径内 `cold.log` / `warm.log` / `warm-open.log` 可复查。记录时间含固定等待，暖缓存还含 strace，不作性能比较。

## 4. 用实际编译任务计数排空（研究版 DLL）

新增 dxvk-compiler-query.patch，仅适用于上游提交 829e377d2d5cf4b07455412fcabed66a1bf4390c。它导出 HoyoQueryCompilerTasks，读取内部 PipeTasksDone / PipeTasksTotal，不修改 Shader 编译或缓存键。不能把这个函数名套到未经补丁的第三方 DLL，也不对用户 DLL 做二进制打补丁。

正式完成判据是：提交完本批所有 Shader 后记录固定的总任务数，轮询直到已完成数等于它，才释放设备。查询失败、总数异常变化、无任务或超过 120 秒都返回非零，不发布为成功。120 秒是失败上限，不是完成条件。队列排空只代表任务结束，不保证每个 Shader 都能独立形成 Vulkan 驱动管线，仍需检查失败日志与缓存效果。

构建步骤见下方示例；需要 Meson、Ninja、MinGW-w64、glslangValidator 和 Python（上游构建工具），不成为主应用运行依赖。

```bash
git clone https://github.com/doitsujin/dxvk.git "$work/dxvk"
git -C "$work/dxvk" checkout 829e377d2d5cf4b07455412fcabed66a1bf4390c
git -C "$work/dxvk" submodule update --init --recursive --depth 1
git -C "$work/dxvk" apply "$repo/tools/shader-probe/dxvk-compiler-query.patch"
meson setup "$work/dxvk-build" "$work/dxvk" --cross-file "$work/dxvk/build-win64.txt" --buildtype release -Denable_d3d8=false -Denable_d3d9=false -Denable_d3d10=false
ninja -C "$work/dxvk-build" -j6
mkdir "$work/query-dll"
cp "$work/dxvk-build/src/d3d11/d3d11.dll" "$work/dxvk-build/src/dxgi/dxgi.dll" "$work/query-dll/"
bash "$repo/tools/shader-probe/check-cache.sh" /usr/share/steam/compatibilitytools.d/dwproton/files "$work/output/dxbc" "$work/query-check" "$work/query-dll"
```

把研究版 d3d11.dll / dxgi.dll 放在单独目录，再把该目录作为 check-cache.sh 的第四个参数，脚本将改用 prewarm.exe --query，不再固定等待。研究 DLL 永远留在临时目录，不部署到用户 Prefix。

仍未完成：几何／细分阶段的正确配对、游戏实际选项与完整管线状态验证、实际游戏长帧对照、GUI 接入。不要将生成库部署进真实游戏缓存或改启动方案后宣称已验证。
