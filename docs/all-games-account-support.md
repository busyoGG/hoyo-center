# 五款游戏账号功能覆盖

## 范围

复用已有米游社登录、角色选择、缓存和共享界面。不启动游戏，不写账号、不改配装、不自动处理验证码。账号余额继续隐藏，不属于本次扩展。

| 功能 | 原神 | 星穹铁道 | 绝区零 | 崩坏3 | 星布谷地 |
|---|---|---|---|---|---|
| 账号概览 | 已接入，受验证限制 | 已接入，受验证限制 | 已接入，受验证限制 | **正式查询链实读通过** | **正式查询链实读通过** |
| 角色／居民列表及详情 | 已接入 | 已接入 | 已接入 | **女武神、武器、圣痕、服装** | **居民与好感等级** |
| 便笺 | 已接入 | 已接入 | 已接入 | **体力、每日使命、适用的周期挑战进度** | 未核实可用来源，不显示空便笺 |
| 战绩与配队 | 已接入，部分需验证 | 已接入，部分需验证 | 已接入，受返回范围限制 | **超弦空间、旧深渊、记忆战场、往世乐土** | 未核实适用的战斗记录 |
| 官方卡池／活动日历与奖励 | 已接入 | 已接入 | 已接入 | 未核实可用日历来源 | 未核实可用日历来源 |
| 抽卡记录／欧非评定 | 已接入 | 已接入 | 已接入 | 未核实可用记录及规则，不生成统计 | 未核实可用记录及规则，不生成统计 |
| 提醒中心 | 复用已有有效缓存 | 复用已有有效缓存 | 复用已有有效缓存 | **体力预计完成、便笺明确的挑战截止时间** | 无可靠到期数据时不生成提醒 |
| 启动设置、游玩记录、截图、着色器入口 | 原有支持保留 | 原有支持保留 | 原有支持保留，DX12禁用预热 | 原有支持保留 | 原有支持保留 |

这不是“五款所有功能均已齐备”。不把未核实接口等同于官方永远没有，也不把空页面当成适配完成。

## 新增数据源

直接核对官方网页脚本；第三方客户端仅用于定位线索，不拷贝代码。

### 崩坏3

- 官方网页：
  https://act.mihoyo.com/app/mihoyo-bh3-game-record/index.html
- 正式 API 根：
  https://act-api-takumi.mihoyo.com/game_record/appv2/honkai3rd/api/
- 参数：role_id、server。
- 概览：index → stats.active_day_number、achievement_number、armor_number，以及武器／圣痕／服装等实际存在字段。
- 女武神：characters → characters[].character.avatar；装备为 weapon、stigmatas，服装为 costumes。avatar.star 按官方数字显示“星级”，不擅自换算 S／SS／SSS。
- 便笺：note → current_stamina、max_stamina、stamina_recover_time、current_train_score、max_train_score；可用的 god_war／greedy_endless／battle_field 进度和 ultra_endless.challenge_score。
- 周期截止：上述便笺项目的 schedule_end。它是官方截止时间，不是体力恢复估算；提醒仍要求便笺新鲜度在15分钟内。
- 战绩：newAbyssReport、latestOldAbyssReport、battleFieldReport、godWar。根据 reports／records 的每个历史条目显示，非本期／上期单次开关；配队取 lineup、battle_infos、main_avatar、support_avatars，包含官方明确提供的人偶信息。
- tools 接口实读返回百科、签到福利、舰长手帐、推荐阵容；未发现可据此直接接入的日历／抽卡记录。没有访问签到或执行写操作。

### 星布谷地

- 官方网页：
  https://act.mihoyo.com/app/hyg-game-record/index.html
- 正式 API 根：
  https://api-takumi.mihoyo.com/event/game_record_hyg/api/hyg/
- 参数：uid、region，不能套用崩坏3的 role_id／server。
- role/basicInfo：cumulative_login_days、level、planet_tree_level、galaxy_name、main_land_name。
- index：achievement、codex；字段缺失时显示暂不支持。most_recent_score 不冒充总成就数量，页面明确写为“最近成就分数”。codex.list 显示各图鉴实际收集／总量。
- npc/basic：nap_list（官方字段名就是 nap_list，不是拼写推测），含 id、name_mi18n、icon、favor_level。
- 居民不是可配装战斗角色：不显示虚构等级、命座、武器、技能或装备；只显示官方明确给出的名称、图标和好感等级。

## 实际验收与限制

- 已用现有登录完成崩坏3与星布谷地的正式 FetchChronicle 查询→解析→隔离存储→读回；单个女武神／居民详情同样查询通过。测试存储位于独立临时目录，不覆盖用户快照。
- 本次核实的崩坏3角色返回女武神和便笺，但深渊／战场／乐土历史数组为空。只能证明战绩接口成功、空列表正常处理；真实历史配队的展示依靠结构核对和合成测试，不能宣称这个账号已返回配队记录。
- 验证隔离、旧请求回写拦截、失败保留旧缓存的测试增加 bh3／hyg；凭据清理与账号切换覆盖新游戏。
- 新游戏若以后触发官方验证，保留官方入口及旧数据；没有实测新游戏验证码流程，不能默认复制前三款的验证参数。
- 提醒测试覆盖崩坏3体力预计恢复、挑战截止、新鲜度及账号隔离；星布谷地没有来源时不虚构通知。
- 界面截图为演示数值＋官方公开图标，宽1060、窄620，概览／列表／详情各一张；明确标注演示数据。
- 无账号身份、凭据或真实账号响应写入本文件或测试样本。只读研究原始响应留在仓库外，不提交。

## 入口

游戏详情页直接显示账号概览；崩坏3额外显示舰长便笺。“女武神信息／居民信息”在账号概览右上角。崩坏3的“战绩·配队”与新游戏的“账号功能说明”位于详情快捷入口。未核实的日历与抽卡功能没有伪造入口。
