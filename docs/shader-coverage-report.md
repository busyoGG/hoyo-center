# 五款游戏着色器预热覆盖清单（当前状态）

状态口径：`ready` = 冷编译零失败 + 新进程命中复验 0 未命中 + 只读库哈希一致；**未启用**表示尚未接入游戏启动。
所有数字取自 `~/.local/state/hoyo-center/shader-research/delivery-audit.json`。

| 游戏 | 后端 | 任务数 | 批数 | 命中 | 未命中 | 状态 | 覆盖范围 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 原神 hk4e | DXVK / D3D11 | 104,119 | 26 | 424,321 | 0 | ready（未启用） | 探针归档全集 |
| 星铁 hkrpg | DXVK / D3D11 | 28,642 | 896 | 125,539 | 0 | ready（未启用） | 修订程序库存全集 |
| 崩坏3 bh3 | DXVK / D3D11 | 15,790 | 494 | 70,740 | 0 | ready（未启用） | 探针归档全集 |
| 星布谷地 hyg | DXVK / D3D11 | 9,992 | 3 | 39,891 | 0 | ready（未启用） | 候选归档全集 |
| 绝区零 nap（计算） | VKD3D / D3D12 | 354 | 1 | 808 | 0 | ready（未启用，部分覆盖） | 全部计算程序；其中 48 份经游戏自身缓存核实键一致 |
| 绝区零 nap（图形） | d3d12-graphics-v1 | 24 | 1 | 24 | 0 | ready（未启用；键已与游戏自身缓存核实一致，0 新增写入） | 仅覆盖本次抓取到的管线（标题／登录界面），战斗与场景管线未覆盖 |

## 已知未覆盖项（如实记录，不虚构）
1. 星铁：21,948 份 PS 已按引擎关键词键（全局 0–383／局部 384–447）＋候选评分＋接口签名完成配对，归档 28,642 项任务全部命中。剩余缺口是 11 个无 position 输出的 VS 未纳入任务（冗余，哈希保留），以及 selection_scope 限制——只证明这些程序会被显式请求选中，不代表全部材质／管线状态。旧结论「12,056 份 PS 未配对」是精确关键词口径，已被候选模型取代；详见 `sr-final-coverage.json`。
2. 绝区零图形：当前覆盖 24 条真实抓取管线（标题／登录界面阶段）。这 24 条由 D3D12 代理在 PSO 创建时连同真实根签名一起抓下，归档→原装 vkd3d-proton 冷编译 24/24→新进程复验 24/24；以游戏自身 vkd3d-proton.cache 与 .cache.write 重新播种后复跑，缓存写入文件大小不变（0 新增写入），说明键与游戏一致、这些条目游戏能读到。旧 23 条无根签名关联的库已作废。缺口：战斗／场景管线尚未抓取，覆盖率随抓取范围扩大。
3. 全部五款：真实游戏读库与长帧改善**未验收**（需用户授权启动游戏）。

## 生命周期验证（已测）
- 失败不发布：`state=failed`，无 `ready.json`，缓存根只留任务自己的目录。
- 取消不发布：`state=canceled`，同上。
- 身份失效：归档、游戏版本、探针／DLL 哈希、GPU／驱动任一变化即产生新键与新库目录。
- 启动环境：`MESA_DISK_CACHE_READ_ONLY_FOZ_DBS=hoyo_<key>` 指向只读库；手动禁用缓存、外来 `MESA_SHADER_CACHE_DIR`、游戏版本变化三种情况均被拒。

## 证据位置
- 汇总审计：`~/.local/state/hoyo-center/shader-research/delivery-audit.json`
- 绝区零图形审计：`.../nap-runtime-capture/nap-graphics-audit.json`
- 逐款最终审计：`bh3-full-graphics-final-audit.json`、`sr-real-graphics-final-audit.json` 等
- 进程记录：`docs/shader-all-games-progress.md`
