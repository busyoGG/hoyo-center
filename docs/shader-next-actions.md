# 待用户发话的两件事（可复制命令）

## 1. 扩大绝区零图形覆盖（约 2 分钟）
1. 在终端运行：

```
~/.local/state/hoyo-center/shader-research/nap-d3d12-proxy/run-capture.sh
```

2. 登录进游戏，在大厅／场景待 1–2 分钟，然后**菜单正常退出**（不要 kill，kill 会让游戏自己的缓存不刷盘）。
3. 回来告诉我一句「好了」，我执行合并（库身份不变）：

```
cd /home/busyo/Dev/hoyo-center
python3 tools/shader-probe/stages/build_graphics_archive_from_proxy.py \
  --log ~/.local/state/hoyo-center/shader-research/nap-d3d12-proxy/rs-live.jsonl \
  --dumps ~/.local/state/hoyo-center/shader-research/nap-d3d12-proxy/psodump \
  --out /tmp/nap-graphics-merged --merge <现有归档>
./dist/hoyo-center --shader-prewarm --game nap --archive /tmp/nap-graphics-merged \
  --probe ~/.local/state/hoyo-center/shader-research/nap-runtime-capture/compile_graphics.exe \
  --game-version 1.0
```

## 2. 五款库启用后真实读库验收（每款一次启动）
1. 先在界面里对某款库点「启用」（只对已 ready 的库可用）。
2. 记录基线并抓只读打开轨迹：

```
python3 tools/shader-probe/stages/verify_enabled_read.py --prepare \
  --game <hk4e|hkrpg|bh3|hyg|nap> --out /tmp/read-<game>.json
strace -f -e trace=openat -o /tmp/game-trace-<game>.txt <游戏启动命令>
python3 tools/shader-probe/stages/verify_enabled_read.py \
  --state /tmp/read-<game>.json --trace /tmp/game-trace-<game>.txt
```

判定要求三条同时成立：有只读打开、无写／创建打开、库文件哈希不变。

## 3. 当前已核实／未核实一览
- 绝区零（计算 d3d12-compute-v1）：21 条，用游戏自身缓存对账 0 新增写入＝键命中。
- 绝区零（图形 d3d12-graphics-v1）：23 条（标题界面），同样对账 0 新增写入＝键命中。
- 原神／星铁／崩坏3／星布谷地：库 ready，命中数为探针自身缓存复用计数，**尚未用游戏自身缓存核实**。

更正记录：354 条静态推算计算库（命中 64／未命中 290）、173 条与 24 条旧图形库（173/173 未命中）均已判为不可用。
