# 原神官方祈愿统计入口核实

## 范围

先检查公开的国服米游社网页、前端代码及不带凭据的接口响应；随后经用户明确允许，复用系统密钥环中已有 App SToken，在内存交换网页登录 Cookie，只读查询原神战绩工具列表。未输出或持久化临时凭据，未读取真实祈愿记录，未启动游戏。结论不覆盖未发现的入口、灰度功能和国际服。

## 发现

1. 米游社官方「旅行工具」页面：<https://webstatic.mihoyo.com/bbs/event/e20200511toolbox/index.html?game_biz=ys_cn>。页面脚本调用 `GET https://api-takumi.mihoyo.com/event/bbs_toolbox/getInfo?game_biz=ys_cn`，本次返回 retcode=0，列表包含原神战绩、旅行者札记、养成计算器、阵容广场、归忆星旅等，未列出祈愿统计入口。
2. 这一列表不能证明功能不存在：同一来源的绝区零工具列表也未直接列出已经确认存在的调频统计页面。因此不以“工具箱没列”断言“没有”。
3. 原神官方战绩页面：<https://webstatic.mihoyo.com/app/community-game-records/?game_id=2>。当前页面引用 `bundle_028bbc9a1dc69fb80a46.js`。已读取的主脚本中没有找到 `gacha`，但有「活动祈愿」，对应日历的 `renderWishList` / `selected_avatar_card_pool_list` / `selected_mixed_card_pool_list`，不是个人祈愿历史或出货统计。未据此枚举和验证全部动态子模块。
4. 战绩页常用工具通过 `/genshin/api/tool` 动态获取。公开请求 `https://api-takumi-record.mihoyo.com/game_record/app/genshin/api/tool` 返回 `retcode=10001`、`Please login`。初次未使用账号凭据。后续经用户允许，已有 App SToken 交换网页登录凭据返回 0，登录后查询返回 0，`data.tools` 列出旅行者札记、养成计算器、阵容广场、大地图、观测枢、卡牌广场、原神攻略、摹本交流页，共八项，没有祈愿统计。临时 Cookie 仅保留在探测进程内存中。
5. Hoyo Center 当前采用的原神逐抽接口没有已确认的可靠历史 `is_up` 字段；本轮未发现可代替历史卡池匹配的原神官方统计接口。不能把其他游戏的接口规则直接套给原神，也不能靠角色名称或是否限定来猜 UP。

## 社区实现与官方卡池资料的进一步核实

- 按发现星铁接口时的思路检索社区 PR 与实现，而非仅查工具菜单。`miao-plugin` PR #1274 明确说明原神历史卡池来自 `resources/meta-gs/info/pool.js`；实际 `apps/gacha/GachaData.js` 在 `analyse` 中按记录时间取得 `currVersion`，以 `char5` / `weapon5` 是否包含物品名称计算 `isUp`，不是读取官方个人统计响应。核对时 master 提交为 `7eb13927ec6cc9b3d55516a61adfcd5de353656f`。
- `seriaati/genshin.py` 提交 `6e233df80f342b9a451f5ed6191c7ca7dde8091d` 的 `components/gacha.py` 使用 authkey / getGachaLog；同项目单独的 `components/hsr_warp_records.py` 才调用 pool_stat / five_star_list。GitHub 代码搜索中 `genshin_gacha_record` 的候选经核对是数据库表名，不是米哈游接口；其他 five_star_list 候选实际为星铁实现。检索无结果不作为“不存在”的证明。
- **找到并实际读取官方卡池 UP 资料**：<https://webstatic.mihoyo.com/hk4e/gacha_info/cn_gf01/gacha/list.json> 返回 retcode=0；其中角色活动池 ID `58776b704143c91eafe5f8f732a84821bd4be7e3` 的详情 <https://webstatic.mihoyo.com/hk4e/gacha_info/cn_gf01/58776b704143c91eafe5f8f732a84821bd4be7e3/zh-cn.json> 返回 `r5_prob_list[].is_up` 和 `r5_up_items`，具体标出林尼 is_up=1，迪卢克等 is_up=0。这是真实官方 UP 信息，但归属于指定卡池，不是个人抽卡记录的 is_up。无需账号访问。
- **覆盖范围限制**：上述公开 list.json 本次返回的活动池日期为 2023-08-16 至 2023-09-05，是旧静态清单，不能当成当前卡池或完整历史索引。虽然拿到已知池 ID 可查资料，但完整历史 ID、时间区间与区服映射仍需可靠索引补齐，不能声称已覆盖全部记录。

## 结论

已确认原神官方祈愿历史可供当前应用同步；本次公开资料核查仍未找到与星铁、绝区零同类且可用的原神官方个人祈愿统计接口。登录后的当前账号工具列表也已核实，仍未找到祈愿统计入口；这不证明其他入口、灰度或未来版本不存在。当前实现不能依赖一个尚未找到的官方统计接口生成 UP 标记。若要补原神历史 UP 判断，仍需另行核实历史卡池名单、区服时区与双池规则，并保留无法匹配时的未知状态。
