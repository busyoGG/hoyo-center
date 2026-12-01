---
title: "Architecture Constraints"
readMode: required
priority: high
category: arch
keywords:
  - architecture
  - module
  - layer
  - boundary
  - dependency
  - structure
---

# Architecture Constraints

## Module Structure

- 现有布局包含根目录 Python 编排 `update.py`/桥接 `gui_bridge.py`、独立 Cargo 包 `gui/`、Go 模块 `HoyoDown/`，不是单一语言包（`gui_bridge.py:11,88-95`；`gui/Cargo.toml:1-12`；`HoyoDown/go.mod:1-5`）。
- 配置与游戏列表由 `update.py` 从本地 JSON 加载；日志、缓存、暂存路径从配置派生（`update.py:25-44`）。

## Layer Boundaries

- 调用方向为 GPUI → `python3 -u gui_bridge.py` → `update` → `hoyodown` 子进程；GUI 以项目根为 cwd，读取 stdout JSON Lines（`gui/src/main.rs:219-266`；`gui_bridge.py:88-103`；`update.py:99-127`）。
- 桥接用原 stdout 输出并刷新 JSON，普通处理输出重定向到 stderr，`finally` 恢复进度 callback；Python 只转发通过校验的进度字段（`gui_bridge.py:18-19,88-95`；`update.py:69-96`）。

## Dependency Rules

- 页面状态按游戏代码存储；后台任务捕获 owner 并通过 `with_page` 更新原页面。单个 GUI 进程跨游戏阻止并行 apply/predownload，但不是跨进程文件锁（`gui/src/main.rs:74-101,269-307,318-375`）。
- apply/predownload 需匹配确认状态；预下载委托 `--branch predownload --cache-only`，不走正式更新成功后的版本写入/清理路径（`gui/src/main.rs:309-317`；`update.py:227-253,286-294`）。
- Go 进度 reporter 通过 context 共享，用 mutex 保护输出；仅在 `HOYODOWN_PROGRESS=1` 时创建（`HoyoDown/cmd/hoyodown/progress.go:22-65`）。

## Technology Constraints

- 清单声明 Rust edition 2024、GPUI `=0.2.2`、Serde/serde_json 主版本 1、libc `=0.2.186`；libc 固定原因见原清单注释，未做构建复现（`gui/Cargo.toml:1-12`）。
- Go 模块声明 Go 1.25、`klauspost/compress v1.18.0`；GUI 调用 `python3`，该启动处未限定 Python 小版本（`HoyoDown/go.mod:1-5`；`gui/src/main.rs:225-228`）。

## Entries

