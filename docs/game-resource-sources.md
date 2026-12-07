# 游戏资源余额数据源核实

核实日期：2026-12-06。当前余额≠月度收入；离线界面缓存≠实时查询。

| 游戏 | 字段 | 数据源与可用性 |
|---|---|---|
| 绝区零（国服） | 菲林、加密母带、原装母带、邦布券、复色菲林 | 米游社官方 `/event/game_record_zzz/api/zzz/cur_gacha_detail` 的 `tickets[].ticket_type / ticket_cnt`；已用现有登录只读验证五类字段均存在。请求仅发官方域名，使用角色 UID、region 和已有 Web Cookie。|
| 绝区零（国服） | 丁尼 | 上述接口不返回；尚未找到可用余额来源。不读取体力便笺中其他活动货币冒充丁尼。|
| 原神 | 原石、纠缠之缘、相遇之缘、摩拉 | 本轮在现有接入及公开客户端源码中未找到可用的当前余额接口；旅行札记返回收入而非余额，不能替代。核心余额适配暂停，待用户确认替代范围或提供来源。|
| 星穹铁道（国服） | 信用点 | 官方养成工具 /event/rpgcultivate/calc/compute 的 user_owns_materials[coin_id]；现有授权实测成功，已接入。|
| 星穹铁道（国服） | 星琼、星轨专票、星轨通票 | 尚未找到可用余额来源；不是信用点接口支持的字段。|

## 依据及边界

- genshin.py（2026-12-06 所见提交 d397d51），客户端 get_zzz_gacha_info 明确请求 cur_gacha_detail，模型 ZZZGachaInfo 列出五类票券。只读参考协议，未复制其实现代码。
- Starward 的旅行札记、开拓月历是收入统计；Widget 的 resource/list 是背景资源，不是账号背包。不能凭名字将它们作为余额来源。
- 真实只读探测 `HOYO_RESOURCE_PROBE=1 GOFLAGS=-mod=mod go test ./internal/account -run ^TestProbeResourceSource$ -v -count=1`：返回键 gacha_info_list、record_show_gachas、tickets，五类 ticket 均含计数；测试只输出类型及存在性，不输出账号、Cookie 或真实余额。
- 时间为客户端成功获取时间，官方未给出余额生成时间；不得标成游戏实时推送。旧缓存必须明确标注，刷新失败不覆盖旧缓存。
- 原神、星铁的当前结论是“本轮未找到可用来源”，不是证明官方永久不支持；不通过猜测路径批量探测，不绕过风控。

## 本轮交付与验证

- 绝区零详情页新增账号资源卡片，复用已有 Web 登录与国服角色，手动刷新五项已支持余额；不扩大账号权限、不生成新授权、不启动游戏。
- 原神和星铁详情页仅显示“余额数据源尚未接入”，不是余额功能已经实现；不显示假零值。这两款核心查询保持暂停，整个三款目标尚未完成。
- 缓存路径：`~/.cache/hoyo_center/state/accounts/<aid>/resources/zzz/<region>-<uid>.json`，按账号、区服、UID 隔离，仅保存归一化字段，权限 0600；刷新失败不替换旧缓存。超过五分钟的记录显示“过期缓存”，该时限是界面缓存策略，不是官方时效保证。
- `HOYO_RESOURCE_PROBE=1 GOFLAGS=-mod=mod go test ./internal/account -run ^TestProbeResourceSource$ -v -count=1`：正式 FetchZZZResources 路径查询五类余额成功，并在临时目录验证缓存保存／读取，未输出真实账号和余额。
- `GOFLAGS=-mod=mod go test ./internal/account ./internal/desktop` 及 `GOFLAGS=-mod=mod go test ./...` 通过。覆盖整数精度、缺失值／零值、负数拒绝、角色所有权、账号／区服隔离、失败保留缓存、过期标记、退出清理、旧请求不回灌新角色、窄窗口与详情页接入。
- `./build.sh` 通过，新版输出 `dist/hoyo-center`；未替换已安装版本，未提交推送。
- 界面截图：`/tmp/hoyo-resources-preview.png`、`/tmp/hoyo-resource-details-dark.png`、`/tmp/hoyo-resource-details-light.png`，全部为演示账号及余额，不用于证明真实余额数值。未实测真实窗口中点击刷新；真实接口验证与界面交互验证分别进行。

## 继续专项调查：官方页面代码核实

本轮不只看第三方封装，还下载了官方公开页面的实际静态脚本，仅做协议核实，未复制实现代码进应用，也未发账号凭据给第三方。

1. 星铁官方跃迁统计页 `https://act.mihoyo.com/sr/event/gt-aio/gacha-records/index.html`：入口 `index.f7b21773.js` 与实际引用的 `452.6fa4fcce.js`、`476.6a355dcc.js`。可见请求为 `/index`、`/brief`、`/pool_stat` 等统计路径；本轮检查未发现当前星琼／票券余额字段或相应调用，不能将统计总抽数当余额。此结论仅限检查到的页面，不能推导整个官方系统永久不支持。
2. 原神官方养成计算器 `https://webstatic.mihoyo.com/ys/event/e20200923adopt_calculator/index.html`：`bundle_2ea1a756c5670f1c4550.js` 与 `33_f67be55d1d0a1a3ee9c8.js`。发现 `available_material` 和名为 bag 的组件，但 bag 本身只绘制传入列表，不能当作通用背包接口。计算器结果可能反映已同步的养成材料，仍未验证它能提供原石、纠缠之缘或相遇之缘，也未将其中字段接成当前摩拉。
3. genshin.py 的原神 Transaction API 是 `GetPrimogemLog` 等增减流水，模型字段是 `add_num`，未声明当前余额；没有初始余额和完整流水不能累计还原余额。
4. 搜索服务遭遇 CDP 不可达及公共代码搜索 429，本轮改用官方公开静态页面直接核实；没有绕过限制。

原始公开脚本及 SHA256 摘要保存在 `~/.cache/hoyo_center/state/resource-research/official-source-audit.json`；只含公开文件摘要，不含账号或凭据。核心余额缺口仍未解决，因此原神／星铁功能未完成，三款目标不申请完成。继续推进需要新数据源，或用户调整范围；不以占位面板替代功能。


## 补充核实（以下结果更新上文旧结论）

### 星铁信用点：已验证并接入

- 官方页面：https://act.mihoyo.com/sr/event/cultivation-tool/index.html 。公开脚本 commons_969f8f63e569d3f4244b.js 明确使用 user_owns_materials[coin_id] 作为持有数量。
- Web Cookie 单独访问返回 -100；使用现成 starCookie 授权链（App 会话换临时 Web Token、官方角色 badge 登录）成功，未增加权限、未保存临时 Token、未绕过限制。计算为只读 POST，不执行养成或保存计划。
- 同角色分别计算 1→2 级和 1→80 级，coin_id 为 2，库存对应值相同；星琼及票券对应公开物品 ID 未在返回中出现，不视作零。
- 实测：HOYO_SR_HOLDINGS_PROBE=1 GOFLAGS=-mod=mod go test ./internal/account -run ^TestProbeStarRailCultivationHoldings$ -v -count=1 。仅输出字段、公共物品 ID 和布尔判据，不输出真实账号、余额、凭据。生产解析器对真实响应通过；完整生产请求另有本地模拟 HTTP 验证。
- 星铁详情页支持角色选择、信用点、手动刷新、官方来源、获取时间；失败保留并标注缓存。存储路径：~/.cache/hoyo_center/state/accounts/<aid>/resources/starrail/<region>-<uid>.json 。

### 原神计算器：摩拉完整余额未能验证

- /v1/sync/avatar/detail 仅读取已同步角色，不触发同步，返回角色、武器、技能，无余额。
- /v3/batch_compute 采用官方 x-rpc-cal_type: 0 等请求头后返回部分 available_material；先前空数组结论不能扩大到所有条件。
- 第三方养成笔记采用 num - lack_num + available_material.num 还原材料，本机对不同计算需求所得摩拉不一致；摩拉行没有 cnt，不能将升级需求当余额。
- 只读参考 https://github.com/chika3742/genshin_material ，提交 c2274ba1c87aada118b2544a6fed729775bbfdf7；未复制其源码、未将凭据发给第三方。

### 从游戏代码提取链接：找到调度入口，不等于找到余额接口

- 静态扫描本机程序、元数据、小型配置，未运行游戏、未解密或修改受保护元数据。原神 YuanShen.exe 命中 https://dispatchcnglobal.yuanshen.com 。
- 星铁 StarRail_Data/StreamingAssets/ClientConfig.bytes 命中 https://globaldp-prod-cn01.bhsr.com/query_dispatch 与 cn02 同类入口。均为调度入口，不能当余额 API；本轮未向其发送请求。
- 两款 global-metadata.dat 均以 MHY 开头，不是可直接枚举的标准 IL2CPP 元数据。本轮明文扫描未找到可直接使用的余额 HTTP 接口，不断言一定不存在。
- 社区协议实现中原神使用 PlayerStoreNotify / PlayerPropNotify，星铁使用 GetBagScRsp；这是游戏会话数据包线索，不是当前正式服协议已核实。参考：https://github.com/Grasscutters/Grasscutter/blob/development/src/main/java/emu/grasscutter/server/packet/send/PacketPlayerStoreNotify.java ；https://github.com/Melledy/LunarCore/blob/master/src/main/java/emu/lunarcore/server/packet/send/PacketGetBagScRsp.java 。
- 实现游戏协议需要额外游戏会话及风险评估，超出既有米游社只读查询范围；本轮未获取、重放游戏会话。扫描摘要：~/.cache/hoyo_center/state/resource-research/offline-game-network-scan.json 。

### 此轮交付

- 账号和界面定向测试通过，./build.sh 通过，产物 dist/hoyo-center；未替换已安装版本，未提交。
- 截图 /tmp/hoyo-resources-star.png 和 /tmp/hoyo-resources-zzz.png 均为明确标注的演示账号和余额，不是实账号截图或真实窗口点击验收。
- 整体未完成：原神核心余额仍无可用来源，星铁仅支持信用点，不能将占位说明计为原神余额功能完成。


## 网上方案补查（本轮，无新增已支持余额）

- 搜索范围：原神原石／票券／摩拉、星铁星琼／票券、绝区零丁尼。浏览器搜索工具因本地 CDP 不可达失败；公共搜索页结果多不相关，GitHub 搜索后出现 403 限流，已停止该入口，不把搜索失败当“不存在方案”的证据。原始公开结果保存在 state/resource-research/resource-gh-targeted-round3.json、resource-gh-round4.json 等文件。
- [Gacha Hub](https://github.com/adam-riffi/gacha-hub)，只读核对提交 c4ef80de57a0c5f4a8ee96f338d22884693d0095：docs/adr/0005-account-linking-and-imports.md 及 apps/server/src/lib/hoyolabSync.ts 仅把体力及储备体力由便笺同步到 currencies，并非原石／星琼余额；手动 currency entry 不符合本任务。
- [Hoyo Buddy](https://github.com/seriaati/hoyo-buddy)，只读核对提交 3a36183485364e7f113d13d2c4d3a8ca9542ecc0：本轮核对的 ui/hoyo/diary.py 处理月份收入，不是账号持有量；未在已核对路径发现可复用的缺失余额接口，不能推导整个项目绝无此功能。
- [BetterGI 每日检查脚本 PR 3778](https://github.com/babalae/bettergi-scripts-list/pull/3778) 声明原石识别与账号缓存，属于游戏画面识别后留存，不满足“不启动游戏即可获取新余额”的目标。只读查看 PR 描述，未执行其脚本。
- 新线索：[genshin.py 的绝区零养成工具接口](https://github.com/seriaati/genshin.py/blob/d397d5194f8fe02d8ffe12472a702da359fd6fca/genshin/client/components/chronicle/zzz.py) 声明官方 /event/nap_cultivate_tool/user/avatar_basic_list 和 user/batch_avatar_detail_v2。其模型主要是角色装备与养成推荐，未证明返回丁尼库存。Starward 的同工具 user/item_list 模型是角色、音擎和邦布图鉴，不能视为物品持有清单。
- 只读探测 HOYO_NAP_GUIDE_PROBE=1 GOFLAGS=-mod=mod go test ./internal/account -run ^TestProbeZZZGuideHoldings$ -v -count=1 ：现有 Web Cookie 请求返回 -100；官方 badge 授权成功后，角色列表请求仍被服务以 10035 拒绝。本轮没有收到养成详情或任何丁尼余额，停止该实账号路径；不猜测错误含义、不绕过限制。测试 PASS 仅代表探测程序运行结束，不代表接口或余额验证成功。
- 新增探测代码仅在显式环境开关下运行；不保存临时 badge Cookie、不输出身份、真实余额和响应正文。未改生产余额支持范围、未改界面、未启动游戏。
- 当前仍缺原神全部目标余额、星铁星琼／两类票券、绝区零丁尼；不交付部分成果冒充目标完成。下一条可继续的无凭据工作是查绝区零官方养成页面的公开静态脚本，明确是否真的存在库存字段与请求条件。


### 公开养成页面入口追查（本轮续查）

- 按承诺只查无凭据公开页面／脚本，未再次请求实账号养成接口。米游社绝区零首页及其实际引用的四份静态 JS 可读，保存 nap-public-0.html、community-*.js 与 community-public-js-audit.json。
- 首页及已引用脚本未找到养成工具页面地址；四个候选公开工具页面均 404，不能作为官方功能不存在的证据。停止继续猜页面路径。
- 从米游社实际脚本定位到 misc/wapi/getUniversalNavigators：它是 POST 读取接口；无账号调用返回 retcode=0 但 list=[]，没有获得养成入口。apihub/wapi/getGameList 返回公开游戏清单，无库存字段。这些公开调用未发送任何凭据。
- genshin.py 现有 ZZZAgentUpgradeGuide 模型逐字段核对为角色、装备、推荐计划与用户资料，没有声明丁尼库存；该模型不完备的可能性仍在，不能据此证明官方没有库存接口。
- 当前关键未证实假设是“绝区零养成工具类似星铁计算器，会返回完整货币库存”；公开源码和本账号响应均未证实它。没有可继续验证的官方库存请求，不再用猜路径或重复失败请求推进。
- 此轮未改界面或生产余额逻辑，显式探测测试默认跳过真实请求。保留已有绝区零五项、星铁信用点实现；整体未完成、无新余额可交付。


## 游戏代码静态追踪结果（不只是链接搜索）

- 输入：本机 YuanShen.exe、GameAssembly.dll、两款 global-metadata.dat；输入 SHA256、范围与局限保存在 state/resource-research/static-currency-investigation-summary.json，八份复现脚本在同目录 static-tools/。只读检查磁盘文件，未启动游戏、读进程内存或向游戏服务器登录。
- 星铁确实保留 RPG.Client.InventoryModule、InventoryModuleExtensions、GetItemDataByItemDisplayData 字符串。进一步扫描 RIP 相对 MOV/LEA 并反汇编，引用落在 RVA 0xc9a827—0xc9a86f 一段重复构造名称、签名和参数描述记录的代码。它提供物品显示绑定线索，不是已定位的货币接收函数，更不是可直接读余额的接口。
- 两款元数据都是 MHY 头；ASCII／UTF-16LE 搜索未命中公开社区命名的背包／玩家余额通知。游戏安装目录没有散装 .proto、.pdb、.lua、.luac、.cs 可供直接恢复调用链。未做完整元数据恢复或完整控制流分析，不能声称已证明静态恢复不可能。
- 对已配置 Prefix 下本地文件做文件名盘点；原神 BeyondLocal 存在 104 B 的局部玩家存档，仅枚举文件，未解码，不声称它含账号资源。已检查原神／星铁现有顶层日志，未命中选定背包／货币关键字。这里只是没有找到可用落盘余额，不是证明没有任何隐藏或二进制缓存。
- 当前结论：代码能提供数据结构与处理逻辑线索，但本轮没有取得余额字段映射、可用的独立只读协议或可信本地余额快照。InventoryModule 存在不等于能在没有有效游戏会话时读到服务器账号状态。
- 缺口不变：原神全部目标余额、星铁星琼及票券、绝区零丁尼。现有绝区零五项与星铁信用点实现未改；本轮没有界面修改、无需新增演示截图，不将整体标完成。


### 进一步静态核对：GetHCoinCount 不是已找到的星琼余额入口

- 扩大本机 GameAssembly.dll 字符串检索后，确实发现 GetHCoinCount（文件偏移 0x59b253c），不能继续笼统说没有货币相关命名。
- 追到唯一已识别的 RIP 相对引用 RVA 0xc9a201，解码同一描述记录的全部字符串：所属类 RPG.Client.ActivityRewardCountDataExt，参数 RPG.Client.ActivityRewardCountData|rewardCount|0，返回描述 RPG.Client.ActivityRewardCountItemData。
- 因此这条可见记录描述的是活动奖励计数辅助方法，不是已验证的账号星琼余额读取方法；不能仅凭 HCoin 命名将活动奖励当持有量。方法实现与完整调用链仍未恢复，不对其实际语义做超出签名的结论。
- 同样已解码物品扩展记录：RPG.Client.InventoryModuleExtensions.GetItemDataByItemDisplayData 参数为 InventoryModule 与 ItemDisplayData、返回 ItemData；只提供游戏内物品模块访问线索，不提供外部余额 API 或未运行时的账号数据。
- 明确当前待验证而非成立的假设：“发现客户端货币/背包 getter，就存在无需游戏会话可访问的余额数据源”。本轮没有支持该假设的证据；继续搜索同类名字不能解决数据来源缺口。
- 证据：sr-hcoin-reference-audit.json、sr-hcoin-ref-disassembly.json、sr-hcoin-descriptor-decoded.json、sr-inventory-descriptor-decoded.json、sr-balance-descriptor-candidates.json，均在 ~/.cache/hoyo_center/state/resource-research/；只包含本地代码字符串、偏移和反汇编，不含账号凭据或余额。
- 没有新增余额支持、没有改生产逻辑或界面。原神当前余额、星铁星琼／票券及绝区零丁尼仍未实现。

## 材料库存补充研究

后续按用户要求继续核实：星铁已确认信用点之外11种材料的显式库存字段；原神available_material本轮可非空，但仍未证明可直接恢复摩拉或完整库存。详见 [当前余额与材料库存补充核实](resource-inventory-research.md)。账号资源入口保持隐藏。


## 交付范围调整：仅绝区零

按用户最新要求，仅绝区零详情页开放账号资源卡片：菲林、复色菲林、加密母带、原装母带、邦布券。复用现有官方只读查询与账号/角色隔离缓存，支持手动刷新；获取时间不等于服务器库存同步时间，缺失字段显示“未返回”，不伪装为零。丁尼、材料库存不放占位项。原神、星铁及其他游戏资源卡片继续隐藏，原有底层代码与缓存不删除；不换算抽数，不把历史收入当余额。
