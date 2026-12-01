---
title: "UI Conventions"
readMode: optional
priority: medium
category: ui
keywords:
  - ui
  - design
  - color
  - typography
  - layout
  - animation
  - component
---

# UI Conventions

## Color & Theme

- GPUI 以 `rgb` 内联颜色：主背景 `0x0c1220`、侧栏 `0x111b2b`、正文 `0xe5edf7`；正式更新强调色 `0x79e2cf`，预下载 `0xb6a0ff`（`gui/src/main.rs:461,561-562,592-593`）。
- 按钮非激活背景/文字为 `0x263243`/`0x8996a8`；卡片背景和边框按正式/预下载区分（`gui/src/main.rs:450-451,493-495`）。

## Typography

- 主视图指定 `Noto Sans CJK SC`；标题使用 `text_3xl`/`text_2xl` 与粗体，说明/辅助信息用 `text_sm`/`text_xs`，界面动作与状态文案为中文（`gui/src/main.rs:500-511,561,582-585`）。

## Layout & Spacing

- 布局为 220 px 侧栏与可纵向滚动的主内容；主区 `p_8`/`gap_5`，两张操作卡横排 `gap_4`，卡片 `p_6`/`gap_4`/`rounded_xl`（`gui/src/main.rs:488-499,562,581-585`）。
- 默认窗口 1120×800，最小 1000×740；这是源码尺寸，不是已验证的跨设备适配保证（`gui/src/main.rs:618-625`）。

## Motion & Animation

- 激活按钮提供指针和 hover 透明度 0.85；GUI 每 100 ms 读取后台最新进度并通知重绘，该轮询不是动画时长（`gui/src/main.rs:364-368,452`）。

## Component Patterns

- UI 通过 GPUI `div()` 链式构造；共用 `button` 与按 `pre` 参数区分的 `card`，点击用 `cx.listener`，条件区块用 `.when`/`.when_some`（`gui/src/main.rs:437-468,540-554,586-600`）。
- 检查后展示确认区，取消仅清除待确认状态；任务中可切换游戏，跨游戏写操作受 `can_start` 限制（`gui/src/main.rs:279-317,565-579,586-591`）。
- 进度条高 8 px、宽度来自 fraction；未知总量或非 bytes 时 fraction 为零，离开下载活动或超过 1 秒无新样本时速度归零（`gui/src/main.rs:140-155,594-600`）。

## Entries

