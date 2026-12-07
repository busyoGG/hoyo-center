# 星铁跃迁记录获取与 MHYWarp 对照

## 最新结论：免启动官方统计已验证，完整逐抽仍未打通

**后续研究找到并实测通过另一条路线：已有 SToken → 网页 Cookie Token → 星铁活动授权 Cookie → 官方跃迁统计与五星记录。无需启动游戏、无需重新扫码，也不使用 authkey。** 六类池的统计和五星列表请求均返回成功，限定角色池还验证了翻页。这是独立的官方统计接口，不等于完整逐抽 API；目前仅研究脚本验证，尚未集成 Hoyo Center 界面。具体链路与范围见本文末节。

下面保留此前 authkey 路线的失败证据，不能据此推断“所有免启动方式都不行”。

本次真实账号只读验证：统一扫码得到的 SToken 可以列出星铁角色，`genAuthKey` 也返回成功，但生成的密钥在星铁跃迁服务返回 `-100 / authkey error`。相同账号、相同授权链路的原神限定角色池返回 20 条记录且 UID 匹配。**不能把“扫码或申请密钥成功”当成星铁可读取，也不能把这个错误归因于 SToken 失效。**

MHYWarp 的来源是游戏内跃迁页面链接／网页缓存，不负责通过 SToken 申请 authkey。它证明了如何构造查询与分页，不能证明免启动申请星铁密钥有效。最初验证没有读取游戏缓存；随后经用户确认，只读提取了历史网页缓存并在内存验证（见下文），没有启动游戏或修改现有 Prefix。目前仍无有效游戏内链接可供成功对照，不能声称本机星铁逐抽读取已打通，也不能声称所有账号或未来协议都不支持免启动方式。

## 对照来源

- 本机 `/home/busyo/Dev/MHYWarp`，远端 [busyoGG/MHYWarp](https://github.com/busyoGG/MHYWarp)，检视提交 `bc7cde23f5645c741cf11ff59dbfab123e222d7f`。
- [`src/getGacha.js`](https://github.com/busyoGG/MHYWarp/blob/bc7cde23f5645c741cf11ff59dbfab123e222d7f/src/getGacha.js)：`urlMatch` 从缓存匹配原链接，`fixAuthkey` 处理裸 Base64，`getQuerystring` 用 URLSearchParams 解码并保留授权参数，`getGachaLogUrl` 路由池类型。
- [`src/utils.js`](https://github.com/busyoGG/MHYWarp/blob/bc7cde23f5645c741cf11ff59dbfab123e222d7f/src/utils.js)：`getGachaLogs` 和 `getGachaLog` 控制分页、`end_id` 与约 300 ms 间隔。
- [UIGF 旧版 Token 文档](https://github.com/UIGF-org/mihoyo-api-collect/blob/main/hoyolab/user/token.md)：记载游戏 authkey 申请接口和游戏归属参数，但旧文档不是当前可用性保证。`/account/auth/api/genAuthKey` 则是社区账号 Auth Key A，不能当作同一个游戏记录密钥接口。
- [xinghan-gacha-plugin PR #4](https://github.com/xialuo0511/xinghan-gacha-plugin/pull/4) 的公开补丁也报告社区 genAuthKey 密钥被星铁拒绝，转向游戏内 URL 导入。这里只作为独立现象佐证，不当作官方限制或失败根因的证明。

## MHYWarp 的实际链接构造

国服普通池：`https://public-operation-hkrpg.mihoyo.com/common/gacha_record/api/getGachaLog`。国际服使用 `public-operation-hkrpg-sg.hoyoverse.com`；本次账号验证仅涵盖国服。

| 卡池 | gacha_type | 路径 |
| --- | --- | --- |
| 常驻／新手 | 1 / 2 | `/common/gacha_record/api/getGachaLog` |
| 限定角色／光锥 | 11 / 12 | `/common/gacha_record/api/getGachaLog` |
| 联动角色／光锥 | 21 / 22 | `/common/gacha_record/api/getLdGachaLog` |

保留原游戏链接的授权／区服参数：`authkey_ver`、`sign_type`、`auth_appid=webview_gacha`、`authkey`、`game_biz`、`region`、`lang` 等，不删掉不认识的原参数。只替换分页参数 `gacha_type`、`page`、`size`、`end_id`。首次 `page=1, size=20, end_id=0`；后续 `end_id` 取前页最后一条记录的字符串 ID，直到空页或达到本地已保存记录。记录 ID 不能用浮点数保存；跨池统计必须尊重官方池类型和联动独立路由。本项目当前仍只验证限定角色池首页，没有实现这里描述的全量分页同步。

编码规则：先正确取得 authkey 原值，再由 URL 编码器编码一次。原值的 `+` 应编码为 `%2B`，`/` 为 `%2F`，`=` 为 `%3D`。不能先把裸 `+` 当表单空格解析，也不能把已有 `%2B` 重复编码为 `%252B`。本次实际密钥没有百分号编码、含 `+`、不含空格；构造后解析回来的 authkey 与原值相同。用合成的含 `+ / =` 的密钥直接执行 MHYWarp 模块，确认保留参数与六类池路径。未输出或保存真实密钥／完整授权 URL。

注意：Starward 当前源码使用 `/common/hkrpg_gacha_record/api/getGachaLog`，并非 MHYWarp 的路径。此前直接称其为唯一“修正路径”不准确；本次同一个刚申请的星铁密钥在两个路径均被拒绝，路径差异本身解释不了本次失败。Hoyo Center 的探测路径现与 MHYWarp 保持一致。

## 实测矩阵

2026-12-04，已有显式授权账号，凭据从系统密钥环读取，仅在请求内存中使用；记录正文、UID、SToken、authkey、完整请求 URL 均未写入研究文件或探测输出。

| 验证 | 结果 | 可证明的边界 |
| --- | --- | --- |
| SToken 角色查询 | 成功 | 本次会话有效，能读绑定角色 |
| 原神 genAuthKey → 限定角色首页 | 0 → 0，20 条，UID 一致 | 相同扫码授权下原神可读 |
| 星铁当前 App 签名 → MHYWarp 路径 | 0 → -100 | 本次返回的密钥被拒绝 |
| 星铁旧 App 签名组合 → MHYWarp 路径 | 0 → -100 | 换该公开客户端组合未解决 |
| 星铁文档 LK2/client_type=5 组合 → MHYWarp 路径 | 0 → -100 | 按旧文档签名仍未解决 |
| 星铁当前密钥 → Starward 路径 | -100 | 不是只改为该路径就能解决 |

先前还测试了补齐授权／区服参数、标准百分号编码、去掉 sign_type，仍返回 -100；省掉 game_biz 返回 -111，因此不能把缺少它视作解决方案。网络超时不算官方拒绝，矩阵只记录实际收到 JSON 的请求。

## 本次落地与使用边界

实际调用本次修改后的 Rust `Client::roles` 与 `Client::verify_access` 再验：角色获取成功，原神返回 20 条，星铁返回带专用说明的 -100；不是仅用独立 Python 脚本得出的结论。56 项 workspace 测试、Clippy、release 构建通过。

Hoyo Center：请求路径与 MHYWarp 对齐，明确发送 `auth_appid` 与 `region`；星铁拒绝密钥时提示该免启动路径尚未打通、可使用游戏内链接工具，不再要求重复扫码。回归用本地 HTTP 检查实际生产路径、授权参数、Base64 编码、UID 一致性及密钥不泄漏。

对于包含每次低稀有结果的完整逐抽数据，本次核对的现成工具路径仍是用户在星铁内打开跃迁记录后，使用 MHYWarp 读取链接／缓存，再分页读取；后续发现的官方统计路线则无需启动游戏，但数据范围不同。Hoyo Center 当前没有游戏链接导入或全量星铁记录同步功能，不能以原神成功或本地模拟通过冒充这些功能已交付。若继续实现星铁原生同步，需要独立增加“游戏内链接导入 → 六类池分页 → 去重与持久保存”，用用户自愿提供的有效链接验证，不能伪造 authkey、绕过官方授权或自动启动用户游戏。

## 后续：现有缓存免启动验证

经用户确认，只读扫描本机星铁安装目录的 StarRail_Data/webCaches/*/Cache/Cache_Data/data_2，不启动游戏、不写入缓存、不读取浏览器 Cookie。共 9 个版本缓存，最新修改于 2026-12-01 20:39:29；按 authkey 去重得到 112 个历史授权。只针对最新缓存文件中的 12 个候选进行国服限定角色池首页探测，均返回 -101，未下载到记录；复核其中 3 个的返回 message 均明确为 authkey timeout。没有测试全部 112 个旧授权，不能声称全部均已验证过期。

这证明从既有缓存提取链接的路径可以工作，但本次测试的缓存密钥已经超时，不能靠重新拼接 URL 续期；它与扫码 genAuthKey 得到的 -100 错误是不同情况。本次没有保存真实授权 URL、密钥、记录正文或 UID，临时脚本只保存提取逻辑；不把这次结果当作已经实现星铁免启动同步。

## 追加核查：最早历史范围

经用户允许，复用已有授权对当前绑定角色的六类官方统计分页请求到 `has_more=false`，未启动游戏、未保存新凭据或原始响应：限定角色 2 页 / 11 个五星、限定光锥 1 页 / 5 个五星、联动角色 1 页 / 1 个五星、联动光锥 0 个、新手 0 个、常驻 1 页 / 3 个五星，共 20 个五星节点。

本次 `/pool_stat` 返回的有数据卡片版本：限定角色为 4.7.0、4.6.0、4.5.0，限定光锥为 4.7.0、4.6.0，常驻为 4.5.0。但 `/five_star_list` 节点只含 item/is_up/got_item/gacha_count/uuid/id，无准确时间或版本归属，因此**不能把汇总卡片的最早版本 4.5.0 当成全部五星历史的起点**，也不能从角色名字反推出抽到日期。分页结束只表明本次接口没有更多节点，不证明账号全部历史均已覆盖。此次仍不能确认官方五星统计的最早保留日期或固定保留期限。

## 后续突破：免启动的官方跃迁统计链路

### 来源核实

不是仅凭开源项目宣称：先从 [miao-plugin PR #1337](https://github.com/yoimiya-kokomi/miao-plugin/pull/1337) 找到官方统计候选，再直接下载 [星铁官方跃迁统计页面](https://act.mihoyo.com/sr/event/gt-aio/gacha-records/index.html) 的公开前端，核对实际请求。

官方页面当前使用：

- 主脚本 index.f7b21773.js 声明基址 https://act-api-takumi.mihoyo.com/event/rpg_gacha_record。
- 页面模块 452.6fa4fcce.js 声明 /index、/brief、/pool_stat、/five_star_list；列表分页使用 version_id、next_max_id/请求 max_id、has_more。
- 页面账号请求公共配置注入 game_biz、uid、region、badge_uid、badge_region。
- 不存在由这些响应还原每次三星／四星结果的证据；不能把五星结果间的 gacha_count 拆成虚构的逐抽数据。

主脚本 SHA-256：aa03ecc1a5b3c0f11774ad0a27c1af24fef3d9aca953874b5e0a2ebc548f424a；列表模块 SHA-256：7848be85f5c51735c6623a7254afc9da262558f63da9e114a0bc041096b619b7。此处只记录公开脚本版本与校验，不复制其源码进项目。

### 实际通过的授权链路

1. 从已获用户授权的系统密钥环读取 SToken；不重新扫码，不读取浏览器 Cookie。
2. POST https://passport-api.mihoyo.com/account/ma-cn-session/app/exchange，把 src_token.token_type=1 换为 dst_token_type=4，提供对应 mid、App 标识、已授权设备 ID 和公开 App 协议 DS2 签名。本次返回 retcode=0、token_type=4。新凭据仅在内存使用，未写回密钥环或文件。
3. 将返回值组成账号网页 Cookie。POST https://api-takumi.mihoyo.com/common/badge/v1/login/account，JSON 包含星铁国服的游戏归属标识、lang=zh-cn、角色 region 和 uid。返回 retcode=0，并通过 Set-Cookie 下发 e_hkrpg_token。本次明确检查了该 Cookie 存在，不把只返回 0 当作授权完成。
4. 携带原网页 Cookie 与新活动 Cookie 请求官方 rpg_gacha_record 基址，发送角色身份参数，Origin/Referer 对应官方星铁活动页面。不把 Cookie 带到游戏静态资源或其他域。

旧的 getCookieAccountInfoBySToken 路线本次返回 -464；没有绕过该返回，而是核对公开实现后使用上面的 ma-cn-session 交换接口，后者实际成功。未测试挑战绕过、账号设备伪装或读取其他账号。

### 真实账号只读结果

/index、/brief、/pool_stat、/five_star_list 全部 retcode=0。其中 brief 返回 15 个物品汇总节点；限定角色 pool_stat 返回 3 张卡池统计卡片。

| 池类型 | pool_stat 状态 / 卡片数 | five_star_list 状态 / 首屏有物品节点数 |
| --- | --- | --- |
| GachaType_AvatarUp | 0 / 3 | 0 / 10，has_more=true |
| GachaType_EquipmentUp | 0 / 2 | 0 / 5 |
| GachaType_CollabAvatarUp | 0 / 0 | 0 / 1 |
| GachaType_CollabEquipmentUp | 0 / 0 | 0 / 0 |
| GachaType_Newbie | 0 / 0 | 0 / 0 |
| GachaType_Standard | 0 / 1 | 0 / 3 |

限定角色首屏共 11 个节点，10 个带 item；使用服务端返回的 version_id 与 next_max_id 请求第二页，返回 0、1 个节点，带物品记录的标识与首屏不重叠。这验证了分页参数可用，但没有声称完成全量历史同步。

五星列表节点字段：item、is_up、got_item、gacha_count、uuid、id。item 包含物品 ID、名称、图标、类型、稀有度。卡池卡片包含 gacha_id、version、pool_name、total_count、up_count、up_item。没有物品的节点不能当成实际出货；结合官方 UI 可按官方给出的 gacha_count 显示进度信息，但不能冒充服务端保底承诺、完整会话时间或单抽明细。

### 交付边界与后续集成

已证明：这个已有授权的国服账号可以在不启动星铁、不重新扫码的情况下读取官方卡池统计、五星记录与翻页。尚未证明：完整三星／四星逐抽列表、国际服、历史无限保留或精确出货时间。仍不能解决 genAuthKey 对本账号星铁普通逐抽服务的 -100；新路线是绕开对 authkey 的依赖，非修复原接口。

本轮是研究和只读验证，没有给 Hoyo Center 添加按钮或同步实现，也没有替换可执行文件。后续若采用，应明确命名为“跃迁统计／五星记录”，复用统一账号，按账号／UID 隔离快照，凭据只在内存或系统密钥环保存，导出不带 Cookie。将既有 -100 错误提示也调整为可用官方统计，而不是让用户启动游戏。

本次探测只输出状态码、字段名、节点数量、翻页标识是否重叠；Cookie、SToken、活动 Token、角色 UID、记录正文、完整授权链接均不输出或落盘。没有启动游戏、Wine、Proton 或用户脚本，没有写入 Prefix 和游戏目录。

## 本轮：版本名称与时间来源专项核查

- 版本标题接入共享元数据目录：原神 54 个、星铁 32 个、绝区零 21 个。原神/星铁名称核对 BWIKI 的版本历史/更新专题，绝区零名称来自官方新闻公告 getContentList（273/279 频道）及官网当前版本标题；未收录名称只保留版本号，不虚构标题。
- 星铁完整逐抽 getGachaLog / getLdGachaLog 返回 time，统计 five_star_list 不提供时间；官方前端把 version_id 当分页状态传递，不能直接当展示版本号。
- 只读检查最新本机游戏网页缓存：没有 JSON time/five_star_list 响应，存在授权链接。仅测试 1 个现有授权，返回 -101，未取得逐抽列表，不修改游戏、不重新登录、不继续试失效授权。此前 genAuthKey 的 -100 失败不变，本轮不重复同一申请。
- 统计记录 ID 高位呈现日期编码特征，但无独立逐抽 time 对照，只是线索，不作为时间来源，更不能以此宣称已恢复真实时间。
- 已接通可验证来源的使用路径：当前账号/角色保存的 UIGF 逐抽记录 -> 同池抽卡 ID + 物品 ID 严格匹配 -> 展示记录自带 time 与来源 -> 按国服版本日历归组。没有匹配仍显示“版本未确认”。不按名字、数量或顺序切分。导入不会冒充官方新同步时间。
- 当前机器尚未有可验证的星铁逐抽时间数据。自动获取真实时间仍需要有效游戏内记录链接，或用户已有的 UIGF 导出；本轮没有启动游戏，不能把界面与合成数据测试当成真实账号时间已恢复。

公开来源：
- https://wiki.biligame.com/ys/版本
- https://wiki.biligame.com/sr/版本更新
- https://api-takumi-static.mihoyo.com/content_v2_user/app/706fd13a87294881/getContentList
- https://zenless.hoyoverse.com/zh-cn/
- https://github.com/busyoGG/FetchData/tree/main/data/gacha/hsr （国服卡池日期；版本区间在下一版本开始前截止，最新版本不越过已公布结束时间）


## 官方统计前端整链复核（不依赖 UIGF）

用户明确要求研究应用自身的跃迁统计同步，不把导入文件当作解决办法。

- 重新下载官方 gacha-records/index.html、index.f7b21773.js 与 452.6fa4fcce.js。当前统计模块请求 /index、/brief、/pool_stat、/five_star_list；五星后续请求仅传 gacha_type、version_id、max_id，未发现点击记录后另取日期的逻辑。
- 官方 FiveStarRecordItem 接收 gachaType、uuid、gachaCount、gotItem、isUp、item，渲染物品、UP、抽数与进度条，不接收或渲染抽卡日期；没有把 ID 解码为时间的代码。官方版本分组属于卡池汇总 PoolStatCard，不是五星明细按时间分组。
- 用现有授权对限定角色池做一次只读复核：pool_stat 卡片字段为 gacha_id/pool_name/total_count/up_count/up_item/version；five_star_list 两页共 12 条节点，字段为 gacha_count/got_item/id/is_up/item/uuid。两页显式时间字段、记录版本字段、gacha_id 关联字段均为 0。日志只输出字段名/数量，不输出 UID、Cookie、抽卡正文。
- 结论只覆盖本次核实的统计网页与接口：当前链没有可直接接入的出货时间来源，重新同步不能补时间；不能扩张为所有官方服务都不可能提供日期。
- 精确日期与五星记录版本归属的自动获取仍未完成。不按角色名、UP 名单、汇总数量或分页游标猜测，不声称修好。本次没有修改程序、启动游戏、重放已过期 authkey 或绕过验证。


## 现有授权能否换取有效逐抽凭证：新增公开实现核对

范围：国服星铁，复用系统钥匙环现有授权，不启动游戏，不使用导入文件，不建立游戏登录会话。

- 重新核对 UIGF 文档：国服 SToken -> binding/api/genAuthKey，要求的 LK2/client_type=5 组合在此前矩阵已经测过（申请成功、逐抽服务 -100）。因此本轮不再提交同样的失败账号请求。
- 当前 genshin.py 的 fetch_authkey 已限定 Region.OVERSEAS；其 cookie_token_v2 -> genAuthKeyByCookieToken 指向 api-account-os.hoyoverse.com。它不是国服现有授权的已验证替代路线，不能把国际服实现拿来宣称国服已打通，也不向该入口发送国服凭证。
- xinghan-gacha-plugin PR #4 同样记录社区生成密钥被星铁逐抽服务拒绝，改为游戏记录 URL。它仅为独立现象佐证，不证明服务拒绝的具体根因。
- 另有 SToken -> GameToken 文档，但 GameToken 不等于逐抽 authkey；未发现可信、已验证、无需建立游戏会话即可从 GameToken 换到星铁逐抽凭证的实现。未将该线索包装成已经可用，未请求 GameToken 或重放游戏登录协议。
- 结论：目前没有找到能用本机现有国服授权、且不启动游戏的有效逐抽凭证获取路径。不是证明理论上不可能；现有统计授权可用，与逐抽密钥可用是两个不同判据。
- 本轮仅下载公开源码/文档，未再申请已知无效密钥，未发新的账号请求、未改程序。浏览器 CDP 搜索入口不可用；GitHub API 与 raw 源码部分可访问，个别请求连接失败，不声称穷尽全部网络方案。

公开实现：
- https://github.com/thesadru/genshin.py/blob/master/genshin/client/components/gacha.py （fetch_authkey 区域限制）
- https://github.com/thesadru/genshin.py/blob/master/genshin/client/routes.py （GEN_AUTHKEY_URL）
- https://github.com/UIGF-org/mihoyo-api-collect/blob/main/hoyolab/user/token.md
- https://github.com/xialuo0511/xinghan-gacha-plugin/pull/4


## ID 时间范围：独立公开对照与未解决边界

本轮仅查公开资料和代码，不请求账号接口，不启动游戏，不恢复暂停的账号概览验收目标。

发现独立来源 reliquary-archiver PR #198（截至本轮页面仍为 OPEN；不是官方协议规范），固定检查提交 0835b2dfa85a3d28e95526a686d693cd98ddfb1b：

- src/warps/mod.rs 说明游戏逐抽 19 位 ID 的前缀为所在 UTC 小时起点加 600 秒，后接序列及 UID 后两位。因此首 10 位直转时间会出现 HH:10:00，不是实际出货时刻。
- src/warps/api.rs 的公开单元样例同时给出 ID 1777245000000166586、服务器时间 2026-04-26 18:27:09，按该样例美服 UTC-5 转换为 23:27:09 UTC。ID 前缀为 23:10:00 UTC，相差 1029 秒（17 分 9 秒）；若按作者模型，候选小时为 [23:00:00, 次日 00:00:00)。此处仅使用公开样例，不是本机账号数据，也未调用游戏逐抽服务验证其真实性。
- 这支持“ID 不是精确抽卡时间”的判断，但单个公开测试样例不足以证明该公式适用于全部历史、全部服务器，尤其不能直接证明本项目国服统计 five_star_list 的另一套 ID 也具有同样保证。
- xhh-TL 模块 2.1.4 同时存在“小时级误差”“10 分钟批次对齐”“通常差几十秒”等不同表述，未附独立成对数据来约束误差上限。其同物品+时间桶兜底匹配也不能作为严格身份关联依据：同一时间段可能抽到重复物品。
- 若将来在统计 ID 上取得可靠验证，应保留时间区间及来源，不写入真实 time 字段；只有整个区间完全落在一个已知版本窗口内时，才有讨论标注“推定版本”的基础。跨版本边界、规则不符或区间上限不确定时保持版本未确认。
- 当前结论：找到游戏逐抽 ID 的小时范围线索和一个独立公开对照，但没有取得本机国服“统计 ID—真实逐抽时间”的可靠对照，尚不满足自动版本归属标准。未修改正式解析、界面或安装程序，也未伪造逐抽记录。

来源：
- https://github.com/IceDynamix/reliquary-archiver/pull/198
- https://github.com/IceDynamix/reliquary-archiver/blob/0835b2dfa85a3d28e95526a686d693cd98ddfb1b/src/warps/mod.rs
- https://github.com/IceDynamix/reliquary-archiver/blob/0835b2dfa85a3d28e95526a686d693cd98ddfb1b/src/warps/api.rs
- https://github.com/cchanlan/xhh-TL-modules （sr_gacha 2.1.4 发布源码，仅阅读参考，未引入代码）


### 成对样本专项续查：仍缺统计 ID 的独立证据

仅查公开资料，未请求账号接口、未读取个人新记录，也未推进暂停的账号概览目标。

- 检查 xhh-TL-modules 公开 tests/ 下的 sr-gacha-auth.test.mjs：内容针对换票、失败处理及身份验证，未提供 five_star_list 统计节点与同一笔 getGachaLog 时间的成对样本；不能把授权测试通过当成 ID 时间规则验证通过。
- 检查 miao-plugin PR #1337 的正文、公开讨论与补丁：该实现明确区分免链接五星统计和需游戏链接的完整逐抽，讨论也提醒统计接口没有四星。未找到用于验证统计 ID 时间误差或跨版本归属的独立成对样本。移植代码与上游注释不能算第二份独立数据证据。
- GitHub 公开检索 five_star_list + timestamp、GachaType_AvatarUp 没有命中；较宽泛的“星铁+时间戳”结果多数与抽卡无关。这只代表本次检索未找到，不证明公开网络不存在样本。grep.app 返回非 JSON 页面，部分网络请求失败，没有把这些失败算作无结果。
- 目前最弱假设仍是：游戏逐抽 ID 的小时规则也适用于国服统计 ID，并具有明确误差上限。缺少对照时，无法用再多纯格式检查证明该假设，不为排查而重复请求本机账号或扩大收集他人的账号数据。
- 本轮停止同类关键词探测；正式版继续保留“版本未确认”，不接入未经证实的推算时间/版本。继续推进需新增独立证据，而不是重复已有搜索或接口请求。


### 提交历史溯源：ID 推算并非后续实测补出的正式时间

专项追溯 xhh-TL 从原始 apps/srGachaLog.js 到模块发布的公开提交；本轮只下载公开源码和提交页，没有账号请求。

- 首次实现 a90c2b9b90a2acace172eb8cedeb2e4100a484f3 已包含 idToTime：直接将 ID 前十位转成时间，注释原文为“卡池批次时间，不是精确抽卡时刻，误差在小时级”。README 同时明确只有五星与垫抽，没有完整逐抽。公开补丁没有附上统计节点与真实逐抽时间成对样本。
- 后续 b25a033896afda1fcc7e0a0a430b4ae49cf35d2b 增加“物品+10分钟桶”兜底是为修复 Excel 伪 ID 合并重复，不是新取得官方 time 字段，也没有提供统计时间的误差上限验证。不能据此把十分钟当成已证明的误差范围。
- ffc53c159e1249a5b388afc33504c258b1093622 修正了占位记录污染统计时间范围：当前垫抽占位的时间来自写入时刻，必须排除。进一步说明第三方图表上的日期可能混合真实时间、ID 推算和占位生成时间，不能用截图“看起来有日期”反证其读到了官方精确时间。
- 当前模块保留首次实现的小时误差注释；未发现从官方新接口获得时间的演进。以上结论仅覆盖检查过的公开提交，不推断作者没有私下对照，也不证明规则错误。
- 现阶段证据可支持“第三方可显示推算时间”，不能支持“我们已经取得官方真实时间或可靠版本”。不修改正式版的 time/版本归属，不写假逐抽记录。

可复核提交：
- https://github.com/cchanlan/xhh-TL/commit/a90c2b9b90a2acace172eb8cedeb2e4100a484f3
- https://github.com/cchanlan/xhh-TL/commit/b25a033896afda1fcc7e0a0a430b4ae49cf35d2b
- https://github.com/cchanlan/xhh-TL/commit/ffc53c159e1249a5b388afc33504c258b1093622


## 用户确认采用估算后的展示实现

用户明确接受将 ID 规则用于约略时间和推定版本后，增加独立的展示派生字段 estimated_time / estimated_version / estimated_time_source；不写入或覆盖官方 time，不改五星出货抽数，不造三星/四星逐抽。

- 只处理国服、19 位十进制且前缀符合 HH:10 水位的已拥有物品记录，拒绝未来时间和开服前时间。不适用的 ID 保留未确认。
- 时间显示“约 YYYY-MM-DD HH 时 · ID 推算”，有真实时间时不生成估算。版本区块单独标注含推定记录，并显示估算不确定性。
- 用候选小时前后各一小时作为 UI 安全留白，仅在整个窗口位于已知同一版本时分组；这不是已证明的最大误差，不承诺推定版本准确。靠近版本边界仍未确认。
- 直接由已有快照计算，因此现有记录无需重新请求账号接口即可显示。账号原快照不变；定向检查覆盖真实时间优先、边界、不适用 ID、来源不被修改及深浅窄窗预览。
