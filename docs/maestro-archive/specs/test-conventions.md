---
title: "Test Conventions"
readMode: required
priority: high
category: test
keywords:
  - test
  - coverage
  - mock
  - fixture
  - assertion
  - framework
---

# Test Conventions

## Framework

- Python 使用标准库 `unittest`/`unittest.mock`；测试文件含 `unittest.main()` 入口，可直接执行，例如 `python3 test_progress.py`（仅由入口推导，未运行）（`test_progress.py:7-8,15,79-80`）。
- Rust 使用 `#[cfg(test)]` 子模块与 `#[test]`；Go 使用 `testing` 和 `func Test…(t *testing.T)`。对应常规入口为 `cargo test --manifest-path gui/Cargo.toml`、在 `HoyoDown/` 下 `go test ./cmd/hoyodown`，本次均未执行，不表示通过（`gui/src/main.rs:6-11`；`gui/src/task_state_tests.rs:30-31`；`HoyoDown/cmd/hoyodown/network_progress_test.go:11,15`）。

## Directory Structure

- Python 测试位于根目录；Rust 测试与 `main.rs` 同在 `gui/src/`，通过 `use super::*` 访问内部类型；Go 测试与实现同在 `HoyoDown/cmd/hoyodown/`、使用 `package main`（`test_progress.py:10-15`；`gui/src/main.rs:6-11`；`gui/src/task_state_tests.rs:1-2`；`HoyoDown/cmd/hoyodown/network_progress_test.go:1-15`）。

## Naming Conventions

- Python 文件 `test_*.py`、类 `*Tests(unittest.TestCase)`、方法 `test_*`；Rust 文件 `*_tests.rs`、函数描述 snake_case；Go 文件 `*_test.go`、函数 `Test…`（`test_gui_bridge.py:12-13,38`；`gui/src/task_state_tests.rs:30-31`；`HoyoDown/cmd/hoyodown/network_progress_test.go:15,65`）。

## Patterns

- Python 用 `patch.object` 隔离配置/下载调用，`StringIO` 捕获并逐行解析协议；`subTest` 覆盖输入组合，临时目录和本地脚本验证真实子进程的即时进度（`test_gui_bridge.py:13-35`；`test_progress.py:23-55`）。
- Rust 构造纯状态 fixture、反序列化 JSON 事件并用 `assert!`/`assert_eq!` 检查后台页面归属、写操作互斥及进度语义（`gui/src/task_state_tests.rs:1-86`；`gui/src/progress_tests.rs:1-43`）。
- Go 使用 `t.Setenv`/`t.TempDir`、`httptest.NewServer` 和内存 Buffer 模拟下载与进度，错误用 `t.Fatal`/`t.Fatalf`；本地 HTTP fixture 不等于访问真实下载站（`HoyoDown/cmd/hoyodown/network_progress_test.go:15-63`）。

## Entries

