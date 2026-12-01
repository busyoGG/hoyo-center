---
title: "Coding Conventions"
readMode: required
priority: high
category: coding
keywords:
  - style
  - naming
  - import
  - pattern
  - convention
  - formatting
---

# Coding Conventions

## Formatting

- 已观察：Python、Rust 使用 4 空格块缩进；Go 使用制表符。Rust/Go 语句与 Python 的分号用法不同，不作跨语言统一（`update.py:29-31`；`gui/src/main.rs:62-72`；`HoyoDown/cmd/hoyodown/progress.go:31-40`）。
- Rust 多行字段、导入保留尾逗号；Python 同时存在单行与续行表达式，未据此指定行宽（`gui/src/main.rs:1-4,22-28`；`update.py:99-111`）。

## Naming

- Python 函数/局部变量为 snake_case，模块配置常量为 UPPER_SNAKE_CASE；Rust 类型/枚举为 PascalCase，方法/字段为 snake_case（`update.py:25-44,69-96`；`gui/src/main.rs:22-72`）。
- Go 函数/字段可见 mixedCaps/PascalCase；已读源文件使用 snake_case 文件名，如 `network_progress_test.go`、`task_state_tests.rs`、`gui_bridge.py`（`HoyoDown/cmd/hoyodown/progress.go:12-31`；`gui/src/main.rs:6-11`；`test_gui_bridge.py:9`）。

## Imports

- Python 使用 `__future__.annotations`、标准库及本地 `update` 导入；标准库普通导入与 from 导入混排，不推定强制排序（`update.py:8-23`；`gui_bridge.py:3-11`）。
- Rust 使用分组 `use`、`gpui::prelude::*`，测试子模块使用 `super::*`；Go 使用分组 import（`gui/src/main.rs:1-20`；`gui/src/task_state_tests.rs:1`；`HoyoDown/cmd/hoyodown/progress.go:3-10`）。

## Patterns

- Python 路径使用 `pathlib.Path`，文本读写显式指定 UTF-8；函数签名可见类型注解（`update.py:23-31,139-144,201-210`）。
- 桥接事件使用 snake_case JSON 字段；Rust 通过 Serde 映射 `type` 到 `kind`，Go 使用 JSON struct tags（`gui/src/main.rs:36-51`；`HoyoDown/cmd/hoyodown/progress.go:13-20`）。

## Entries

