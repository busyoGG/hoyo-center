# 星布谷地 CN 1.0.0 官方元数据快照

仅包含官方分支、构建与完整清单，不含游戏资源分片。JSON 的 password 已清空。

- 来源：getGameBranches（hyg_cn main）、Sophon getBuild（package tandcWuNpH / build MGbZdCUERe2N）。
- game：2244 文件，清单 MD5 fbfee859631ee96e79e2a9cb00668561。
- zh-cn：14 文件，清单 MD5 726c3bd3c442530dcd8bed8797d90d25。
- en-us：15 文件，清单 MD5 6971f0c288bd792f69144780c0d9fbd3。
- ja-jp：20 文件，清单 MD5 ab12e15e6ae11c8276d23e393137df68。
- ko-kr：17 文件，清单 MD5 05e5d27f5066f3bb6dccfa6071d8139d。

此快照从旧 Go 后端测试资料迁移保留。迁移前曾通过离线 Transport 执行旧生产解析器的清单 checksum、文件/分片规则和空间统计验证；旧后端与测试已删除，这段记录不代表当前 Rust 已自动执行同一快照测试。Rust 的离线链路测试位于 `hoyo-center-core/tests/`。不以合成资源测试冒充真实游戏启动验证，首次启动／游戏内热更新仍未实测。
