# 游戏截图预览

入口：游戏详情页 → 游戏截图。核心快捷入口仍保持游玩记录 / 抽卡 / 着色器预热一行，活动与截图放在第二行。

## 目录与显示

- 在游戏安装目录中识别已存在的 ScreenShot / ScreenShots / Screenshots 等常用截图文件夹，不创建猜测路径。本机只读确认原神、星铁、绝区零与崩坏3的标准文件夹；星布谷地尚无确认的导出目录，使用手动选择。
- 手动目录按游戏独立保存到 ~/.cache/hoyo_center/config/screenshots.json；“自动识别”清除该游戏的手动覆盖。
- 列出目录直接包含的 PNG、JPEG、WebP、BMP、GIF 图片，按修改时间从新到旧排序。跳过符号链接，不递归相册子目录；有子目录时选择具体存图文件夹。
- 每页 30 张，后台生成最长边 400 像素缩略图，仅缓存当前页。点击缩略图或“查看图片”打开独立窗口；错误和空目录不冒充有数据。

## 查看与操作

滚轮/触控板缩放、拖动平移；加减按钮缩放，“适应窗口”居中重置。缩放值相对于适应窗口尺寸，范围 10%–2000%。GIF 显示静态首帧，不提供动画或编辑。

“复制图片”提供 PNG 图片数据，不是仅复制文件路径。“另存为”保留原文件字节与格式，未指定扩展名时补原扩展名；覆盖前确认，不能覆盖源截图。删除必须确认，仅移入系统回收站，失败不回退到永久删除；成功后关闭查看器并刷新列表。

## 验证

- internal/screenshots/screenshots_test.go：目录识别、手动配置隔离、空目录/缺失/权限错误、过滤排序、剪贴板 PNG 编码、保存/覆盖与源文件保护。
- internal/desktop/screenshots_ui_test.go：通过真实 UI 输入事件验证滚轮缩放、拖动、重置、缩放上限及页面路由；提供演示图片预览，1000px 与 650px 查看器均检查。
- internal/desktop/screenshot_actions_test.go：保存覆盖确认/取消；删除取消和回收站失败时保持原文件。
- 原生隔离验收：HOYO_SCREENSHOTS_NATIVE=1 GDK_BACKEND=x11 xvfb-run -a go test -mod=mod ./internal/desktop -run '^TestScreenshotsNativeIntegration$' -count=1 -v -timeout 45s。使用临时 HOME 和测试图片，xclip 独立接收到 1200×720 PNG，另存文件字节一致，取消删除保留文件，确认后回收站中图片字节一致、列表刷新为零。不更改桌面剪贴板、不删除个人截图、不启动游戏。
- 全套：go test -mod=mod ./...。

预览生成：HOYO_SCREENSHOTS_PREVIEW=/tmp/hoyo-screenshots-preview go test -mod=mod ./internal/desktop -run '^TestScreenshotPreviews$' -count=1。图中图片与列表信息是演示数据，不是游戏截图。
