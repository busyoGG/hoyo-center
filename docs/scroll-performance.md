# 滚动卡顿修复

## 原因和改动

共享超椭圆将背景和边框作为“矩形 + alpha 裁剪”绘制。卡片位于外层超椭圆内容面板内时，GPU 构建器不得不在 CPU 上逐帧合成多层遮罩；滚动改变位置后再次合成，成为主线程瓶颈。

- ui/superellipse.go：普通 sRGB 实色背景／边框直接绘制着色覆盖纹理，避免增加嵌套裁剪。渐变、宽色域、虚线等继续使用原路径。
- ui/mask.go：覆盖纹理存为预乘白色 RGBA，可同时用于 alpha 裁剪和着色绘制，避免黑块。
- internal/gpu/transform.go：已有单张遮罩配合整数硬裁剪直接交给 GPU 采样；多层、渐变、分数边缘及非平移变换仍走通用合成。
- 圆角指数、尺寸、布局、命中区域不变。

## 验证（本机，2026-12-06）

2 倍缩放、外层超椭圆面板、30 张配队卡片、90 次滚动：GPU 构建总耗时由 9.214 秒降至约 23.4 毫秒（平均 102.4 → 0.26 毫秒／帧）。这是裁剪／GPU 指令准备的比较，不是显示 FPS。

OpenGL 离屏测试：45 次滚动，累计 Render 调用约 43–47 毫秒；在首／中／末帧与软件渲染逐像素对照通过。补充实色中心、边框颜色和 1/2 倍缩放测试，防止 alpha-only 纹理被画成黑色。

真实 MyGo 窗口、自动滚动演示（无账号请求、不启动游戏）：排除前 4 个启动帧，467 个有变化 GPU 帧，主线程单帧中位 2.8 毫秒、P95 4.8 毫秒、最大 9.5 毫秒。启动首帧另有 54.2 毫秒，不掩盖冷启动开销；不含完整 GPU 执行和显示呈现延迟，不宣称稳定满帧。

临时证据：/tmp/hoyo-scroll-native.log；最新演示页面截图 /tmp/hoyo-scroll-fixed/battle.png（非真实账号战绩）。

运行显式 GPU 检查：

    cd third_party/mygo
    HOYO_SCROLL_GPU=1 go test ./ui ./internal/gpu -run 'TestSuperellipse|TestScrollGPUCoverage|TestDirectClipMask' -v -count=1

产物：dist/hoyo-center，未替换已安装版本。
