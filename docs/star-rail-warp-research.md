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
