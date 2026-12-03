# 预下载 → 安装：缓存复用与支持边界

## 通用安装流程

- `hoyo-center-core/src/engine.rs` 在进程内执行确认后的安装计划，`hoyo-center-core/src/cache.rs` 读取 `~/.cache/hoyo_center/chunks/<code>/<version>/<region>/` 的资源包、散片及旧 `full/` 缓存。
- 引擎按计划里的 URL、压缩格式、压缩/解压大小、MD5 读取资源包或旧分片；逐分片及逐文件验证，之后仍通过完整目录清单验证才允许发布。
- 不先展开整包副本，不删除或修复来源缓存；无效缓存回退既有可续传下载，暂存文件回退到该分片开始位置。
- 只接受新建或空目录，先预览、确认后执行。失败保留本工具拥有的暂存目录；校验、发布和 games.json 路径登记全部成功后才报告安装完成。
- Rust 离线回归涵盖 raw/zstd、散片/资源包、零请求复用、损坏回退、版本及构建不匹配、来源缓存不变、旧断点与安装记录恢复；旧 Python／Go 后端与测试已移除。

## 星布谷地国服完整清单部署

安装支持范围由 `hoyo-center-core/src/engine.rs` 管理，当前星布谷地支持 CN main 1.0.0，官方快照 package tandcWuNpH、build MGbZdCUERe2N。预览核对版本、构建和本体加四种语音分类；未来新版本或其他区服需接入相应清单依据，不会悄悄换装另一版本。

官方元数据快照保存在 `hoyo-center-core/tests/fixtures/hyg-cn-1.0.0/`，不含游戏资源分片，分支密码已清空。下列统计来自迁移前的离线解析记录；保留快照用于核对，Rust 回归链路使用临时目录与本地 HTTP，不把旧 Go 测试视为当前执行结果：

- 本体 2244 文件，中文 14、英文 15、日文 20、韩文 17，共 2310 文件。
- 清单包含 PetitPlanet.exe、GameAssembly.dll、UnityPlayer.dll、PetitPlanet_Data/boot.config 与 globalgamemanagers，安装计划和执行阶段都检查这些关键路径。
- 网络/压缩缓存 17068372959 字节，安装内容加本工具注册描述文件 18368865218 字节；仍以实际预检的各文件系统空间为准。
- getGameConfigs 声明音频扫描文件 PetitPlanet_Data/Persistent/audio_lang，音频记录文件 PetitPlanet_Data/Persistent/AudioLangRecord.txt。它们未出现在已核对的官方完整清单中，但没有证据证明它们是游戏启动必需项。
- 对照其他游戏的开源启动器实现，只能说明同类记录可能参与启动器语音选择/管理，不能证明星布谷地的生成时机。

本实现只按完整官方清单部署，不猜测生成上述语音记录；额外写入的 config.ini 只含 [General] game_version，用于本工具版本识别和路径登记，不作为运行资源完整性的证据。完整校验仍精确比对清单，不放宽为忽略整个 Persistent 目录。

### 未实测范围

没有下载真实游戏资源、启动游戏或执行真实安装；游戏首次启动后的记录生成、游戏内热更新、登录/开服状态以及 Linux/Wine 启动兼容性均未验证。界面明确提示首次运行可能仍需游戏内更新，不能将安装成功等同于这些验证已通过。其他游戏的首次安装支持不在本次变更范围内。
