# 米游社：卡池、活动、周期战绩

## 范围与入口

原神、星铁、绝区零详情页 → **卡池 · 活动 · 战绩**。

- 卡池：官方返回的角色／武器／光锥／音擎池、UP 项目、起止时间，不预测未公布内容。
- 活动：官方活动与周期日历、时间筛选、通过域名校验的官方详情链接。
- 周期战斗：玩法、本期／上期或官方返回的多周期、成绩及实际出战配队；不是推荐阵容，也不是无限历史档案。
- 只读展示，不启动游戏、不签到领奖、不自行修改公开设置。不宣称完整移植米游社。
- 余额目标保持暂停，本功能不依赖余额数据源。

## 官方国服接口

主机 api-takumi-record.mihoyo.com；复用已有授权、先校验角色归属。App SToken 经现有官方 exchange 换取临时 Cookie Token，不保存新凭据。

| 游戏 | 日历 | 周期战绩 |
| --- | --- | --- |
| 原神 | /game_record/app/genshin/api/act_calendar（POST） | spiralAbyss、role_combat、hard_challenge |
| 星铁 | /game_record/app/hkrpg/api/get_act_calender | challenge、challenge_story、challenge_boss、challenge_peak |
| 绝区零 | /event/game_record_zzz/api/zzz/activity_calendar、gacha_calendar | hadal_info_v2（v1/v2）、hadal_mem_detail_v2 |

深渊、混沌回忆／虚构叙事／末日幻影、式舆／危局用 schedule_type=1/2；剧诗、幽境直接返回多周期；异相仲裁用 schedule_type=3 返回近期记录。

角色名册只补全名称和缺少的头像，不用当前名册的等级、命座覆盖历史战绩。名称无法补全则显示官方角色 ID；式舆 v2 保留官方字段拼写 fitfh_layer_detail。

## 缓存与失败

快照：~/.cache/hoyo_center/state/accounts/<aid>/chronicle/<game_biz>/<region>-<uid>/<section>-<previous>.json

按账号、游戏、角色、玩法、周期隔离，0600 原子写入。只存类型化展示字段，不存原始鉴权响应。刷新失败保留旧快照和时间，切换身份拒绝迟到结果；刷新由用户点击，不自动重试验证失败请求。

验证码／风险验证（1034、10035 等）提示先在米游社 App 完成验证，不绕过。公开设置不足时提示用户检查，不自行修改。

## 本机只读核实

- 三款日历：原神 12 项、星铁 19 项、绝区零 10 项，仅代表本次返回条目。
- 原神剧诗：2 周期、12 关、48 个配队成员；幽境：2 周期、3 关、12 个成员，名称已返回或补全。
- 星铁异相仲裁：3 周期、4 关、16 个成员；名称未补全，保留角色 ID。
- 绝区零式舆、危局可读，但所选角色本次未返回关卡配队详情，不算完整配队实机验收。
- 深渊返回 1034；星铁混沌／虚构／末日返回 10035。已停止这些受验证限制的请求，不记为实机读通。

无值字段结构证据：本机 state/chronicle-research/chronicle-schema.json。正式只读验收已写入正常缓存，未启动游戏。

## 测试与交付

解析、签名、缓存隔离与权限、角色切换、迟到结果、失败保留旧数据、导航及筛选有定向测试。真实网络测试需显式设置 HOYO_CHRONICLE_PROBE 或 HOYO_CHRONICLE_LIVE_ROOT，默认测试不访问账号。

演示截图：/tmp/hoyo-chronicle-preview/banner.png、event.png、battle.png；已标注非真实账号、卡池及战绩。

产物 dist/hoyo-center。本轮代码连同滚动修复与脚本 WINE 环境变量一并提交；构建产物不入库。

## 活动卡片与抽卡图标更新

- 卡池与活动按结束时间升序排列，未知结束时间放最后；红色 ≤24 小时、橙色 ≤3 天、青色 >3 天，未开始紫色、已结束灰色，并显示文字倒计时。
- 官方日历保留角色／装备／奖励图标与名称；星铁光锥图片字段是 item_url。图片缺失保留文字占位，不拼造图片。
- 原神抽卡图标从官方公开养成图鉴 avatar/list、weapon/list 更新，150 个角色、253 件武器。保留旧映射作为补充，兼容记录缺 item_id 时按名称匹配；官方返回有同名项，名称键不是项目计数依据。
- 图片加载失败 30 秒后可重试，不再在当前进程内永久缓存失败。
- 本地祈愿记录涉及 17 种五星物品，17/17 图片下载和解码成功；演示预览只使用虚构抽数，不展示真实 UID 或抽卡结果。

预览通过显式环境变量生成，默认测试不依赖研究目录：HOYO_CALENDAR_PREVIEW 与 HOYO_GENSHIN_ART_PREVIEW。
