# Go + MyGo 桌面迁移

## 范围

- 统一 Go 实现与 MyGo 原生 `ui` 工具包，不采用 WebView，不通过 Rust/Python 后端桥接。
- 当前只做 Linux 桌面；Android/iOS 不纳入本轮。Wine/Proton、umu、systemd、Secret Service 等仍是相应功能的外部运行依赖。
- 旧 Rust 源码与旧可执行文件迁移期保留作行为对照；Go 程序不读取或执行 Rust 源码。

## 模块

| 路径 | 职责 |
| --- | --- |
| `main.go` | 无界面快捷方式及内部后台会话先分流，再初始化原生 GUI |
| `internal/updater/` | 官方版本/清单、分片/资源包与续传、更新/预下载/首次安装/修复 |
| `internal/launch/` | 启动方案、工具检测、Lutris 导入、快捷方式、systemd 会话、日志/时长 |
| `internal/account/` | 官方扫码、凭据密钥环、角色、调频/跃迁官方统计及原神逐抽访问验证 |
| `internal/desktop/` | MyGo 主窗口、启动编辑器、日志、月历、账号和统计页面、托盘/通知 |

## 数据不重置

- 配置继续使用已有 `config.json`/`games.json`；没有游戏配置时生成五游戏的空安装路径，不猜测路径，不清空已有值。
- `~/.cache/hoyo_center/` 分游戏/版本缓存、旧资源包索引、散片、旧断点及安装私有 spool 保持兼容。打包校验完成前不删散片。
- `~/.config/hoyo-center/launch.json` 和 `~/.local/state/hoyo-center/` 启动会话/时长继续兼容。脚本与 Prefix 保存操作不执行脚本、不创建 Prefix。
- 账号凭据只存系统密钥环，不写入日志、配置或导出文件；取消或过期的扫码不会保存凭据。
- 原神逐抽访问验证与绝区零官方统计为不同授权；星铁使用已经核实的 App SToken → 网页 Cookie → 活动 Cookie 官方汇总/五星历史路线，不声称拿到了完整三星/四星明细。

## 构建与验证

```sh
./build.sh
go test -mod=mod ./...
go vet -mod=mod ./...
./dist/hoyo-center --version
```

`-mod=mod` 是因为迁移期 `vendor/` 保存旧 Rust GPUI，并非 Go vendor 依赖；不得运行 `go mod vendor` 覆盖它。

只使用临时目录、本地 HTTP、可控替代进程和隔离图形会话验证；不运行真实游戏、现有 Prefix/启动脚本，不读取真实密钥环作测试。部署状态与验收结果需另行记录，编译成功不代表真实账号与游戏已实测。
