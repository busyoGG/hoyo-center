# Project: hoyo-updater

## What This Is

面向本机米哈游游戏玩家的更新与预下载工具，提供桌面 GUI 和 CLI。现有代码库增量接入工作流，保留已有文件。

## Core Value

安全地更新游戏或缓存预下载资源，同时清晰展示任务状态且不阻塞界面浏览。

## Requirements

### Validated

- 已实现正式更新与缓存预下载分离。
- 已实现字节进度、网速、缓存复用和分游戏任务状态；自动测试已通过，非本次初始化的重新验证。

### Active

- [x] 完成工作流初始化设置确认与必需产物校验。

### Out of Scope

- 本次不修改源码、游戏文件、缓存或桌面配置。
- 不在初始化阶段决定路线图或实施范围。

## Context

已有 Python 调度与桥接、Go 下载后端和 Rust GPUI 界面。maestro CLI 已恢复。规范骨架、现有代码研究与规范填充已完成；领域扫描没有候选，空术语文件校验通过。研究是静态代码分析，不是新增运行测试。

## Constraints

- **数据安全**: 保留现有 .workflow 内容，不静默覆盖。
- **输出边界**: 本次所有写入仅在 .workflow/。

## Tech Stack

- **Language**: Python / Go / Rust（用户确认）
- **Framework**: GPUI 0.2.2（用户确认）
- **Database**: 尚未检测到数据库；现有 JSON 配置。

## Key Decisions

| Decision | Rationale | Outcome |
|----------|-----------|---------|
| 已有代码库增量初始化 | 用户选择保留现有 .workflow，仅补齐缺失文件 | 已确认 |

## Initialization Decisions

| # | Decision | Choice | Source | Confidence |
|---|----------|--------|--------|------------|
| 1 | 接入方式 | 已有代码库增量初始化，保留现有内容 | user | high |
| 2 | 技术栈 | Python + Go + Rust / GPUI 0.2.2，不调整架构 | user | high |
| 3 | 目录与映射 | 保留现有源码目录，跳过额外代码图谱映射 | user | high |
| 4 | 工作流配置 | 采用模板默认值：研究、反思、文档 Git 跟踪与执行后同步开启 | user | high |
| 5 | 规范与 Wiki | 按现有代码检测规范类别并初始化术语，不建立 Wiki | user | high |

## Stakeholders

- 本机项目使用者与维护者。

---
*初始化完成：保留已有内容，仅增补 .workflow/；未创建路线图、未启动 Workflow Session。*
