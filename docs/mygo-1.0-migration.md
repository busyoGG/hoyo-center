# MyGo 1.0 迁移调查与实施记录

核对日期：2026-12-08；本轮审计/验证日期：2026-12-09。当前依赖为 MyGo v1.0.0-beta.6。

## 依赖版本与本地补丁

- 根模块固定 github.com/egoist/mygo v1.0.0-beta.6，已移除 third_party/mygo 的 replace。选择该目标前已核对官方 release、迁移说明和上游 converter。
- 正式转换使用上游 internal/uimigrate 在隔离副本进行，再按页面手动处理状态、元素生命周期与事件。试迁移输入 109 个 Go 文件、机械改写 85 个，留下 501 条人工检查提示；这些提示不是缺陷数，也不能证明正式页面迁移完成。
- 项目超椭圆 n=3.5 几何位于 internal/desktop/superellipse.go，保留半径适配、圆形特例、横幅上角裁剪。未复制旧 GPU/EGL/GL 补丁。
- 主题展开通过 Linux GTK4 GtkWidgetPaintable/GSK 捕获旧窗口快照，以 MyGo Animated 和圆形 clip 揭示新主题；捕获失败时退回即时切换。快照在动画结束后释放。

## 本轮审核指出页面的状态核对

- Wiki 搜索、分类、词条/正文列表、异步读取和展开分页使用页面 revision 局部更新；Wiki 与备份页面的字面 TODO(mygo 1.0) 数量均为 0。主根视图通过 routeRevision 订阅路由，侧栏打开 Wiki、返回详情以及备份入口/返回均有既有控件回归。
- 备份页入口由 backupOpenSignal 控制，消息、导出警告、预览和恢复确认在滚动容器内局部刷新；异步结果更新 revision，保留滚动对象。
- 账户页异步登录状态只更新账户局部 revision；返回/刷新控件保持稳定，账号标签、授权入口和刷新状态各自绑定。角色、官方快照、消息和请求进度由每游戏 revision 更新；角色 Select 使用 signal-backed selection 与动态 options 函数，不重建选择器。
- 绝区零逐抽/官方统计切换由 pulls Signal 控制，只替换对应内容分支；角色选择和外层滚动状态不受整页 Dynamic 影响。提醒中心关闭路径统一经 closeReminderCenter 清理 show 并更新 routeRevision。

## 验证记录

- 本轮受影响账户、逐抽、Wiki/备份路由 regression 与 race 子集通过；go vet -mod=mod ./internal/desktop、./build.sh、git diff --check 通过。构建产物仅写入仓库 dist/hoyo-center，未安装或替换 ~/.local/bin/hoyo-center。
- 字面搜索 TODO(mygo 1.0) 当前为 267 条、分布 31 个生产 Go 文件；Wiki/备份为 0，账户页为 0。计数仅用于审计定位，本轮已逐项审完账户页；其余页面尚未逐项审完，因此迁移 TODO 审计未完成，不能以构建或计数视作页面验收。
- 既有 Xvfb/X11 原生窗口主题证据：切换动画期间截图像素变化、动画结束后 bitmap/显示 Signal 清除、最终 light/dark 截图不同；GTK 分配从 1200×1000 调整至 960×720 后可重新捕获。
- 既有 Xvfb/X11 原生输入证据：GTK 窗口 active，Tab 后 TextInput 收到 focus-check；滚动夹具 MaxY>0，xdotool 滚轮使 ScrollState.Y 增加；窗口从 520×420 调整至 760×560 后截图尺寸更新。
- 本轮尝试嵌套桌面验证未通过：Cage/Xwayland 下 GTK 可报告窗口 active，但 xdotool 键盘事件未到达 TextInput，且 Cage single-app compositor 未应用窗口 resize；labwc 启动在 75 秒后超时。未把这些尝试记为通过，也没有操作用户桌面现有窗口。

- 主机存在 Wayland socket，但当前 agent 命令环境没有可安全控制的隔离 compositor session。真实目标桌面的焦点/滚动、混合 DPI 缩放、输入法候选窗和系统托盘集成仍未验收。Xvfb 像素尺寸不作为 DPI 证据。
- 截图原生集成中的复制、保存、取消通过；移入回收站受 Xvfb /tmp 挂载不支持 trash 操作影响，在删除前中止，未永久删除测试文件。
- 没有执行真实账号/游戏请求、Prefix、启动脚本、密钥环、安装或替换操作。

## 尚未满足迁移完成条件

- 其余页面的 267 条迁移提示尚未逐项对照 Signals、事件、条件分支、列表、样式与生命周期复核；需按页面完成审计并只在实现证据确认后清理过期提示。
- 合同要求的隔离桌面窗口检查尚未完成。需要在可控制且不覆盖用户工作的独立 compositor/session 中核实主窗口、受影响页面、焦点、滚动、混合缩放、异步更新、输入法与托盘；当前 Xvfb 证据不能替代这一项。
- 主题展开已由 GTK4 快照实现；GTK4 capture 与 Xvfb renderer 路径通过，其他 Linux compositor/renderer 的捕获失败路径尚未在真实桌面验证。
- 未安装或替换当前用户程序；未覆盖已有未跟踪文件。
