# 账号概览与角色信息数据源

范围：原神、星铁、绝区零；只读，复用米游社现有授权，不启动游戏，不修改隐私设置。不涉及暂停的余额功能。

## 官方入口与实测（2026-12-07）

主机 https://api-takumi-record.mihoyo.com 。按已有 recordQuery 的签名与角色校验请求。

| 游戏 | 根路径 | 概览 | 角色列表 | 角色详情 | 本机读数状态 |
|---|---|---|---|---|---|
| 原神 | /game_record/app/genshin/api/ | GET index | POST character/list | POST character/detail，character_ids 整数数组 | 概览及列表均 1034，需手动官方验证；未继续请求详情 |
| 星铁 | /game_record/app/hkrpg/api/ | GET index | GET avatar/basic | GET avatar/info，need_wiki=true，返回角色详情后本地按 ID 选择 | 概览及角色查询 10035，需手动官方验证；未继续请求详情 |
| 绝区零 | /event/game_record_zzz/api/zzz/ | GET index | GET avatar/basic | GET avatar/info，id_list[]=ID | 概览及列表均 10035；官方 V4 挑战创建已实测成功（app_key=game_record_zzz），内置验证按钮已开放；未继续请求详情 |

只读探查证据：/tmp/hoyo-profile-probe.log（只含游戏、端点及状态，不含 UID/Cookie）。这些错误不证明字段不存在；**本轮没有读到真实账号概览或角色装备**，不能把合成测试与演示截图当实读成功。没有循环重试、未自动解验证码。

## 字段依据

使用已取得的官方网页脚本核对（只读参考，不引入其实现）：原神官方战绩页面的 getCharacterList/getCharacterDetail 与角色面板；星铁官方战绩页面的 getHomeProfile/getRolesList/getRoleDetail；绝区零官方页面 getAllRolesPageData/getRoleDetailInfo 及首页统计组件。官方脚本本地调查副本在 /tmp/hoyo-record-bundle.js、/tmp/hoyo-sr-record-ui.js、/tmp/hoyo-sr-main.js、/tmp/hoyo-zzz-chunk-{0,3,20}.js 。公开 genshin.py 模型只作字段交叉参考，未拷贝代码；模型不算当前账号返回证据。

- 原神 stats：active_day_number、achievement_number、avatar_number、way_point_number、domain_number、full_fetter_avatar_num、各类神瞳和宝箱；world_explorations 的 exploration_percentage 为千分值（除以10显示百分比）。角色详情含 base、weapon、relics、constellations、skills（兼容 active_skills/proud_skills）、属性。
- 星铁 stats：active_days、achievement_num、avatar_num、chest_num、pet_num；角色等级与 rank 星魂，equip 光锥、relics/ornaments 遗器、skills、properties。未返回技能名称时保留官方技能/节点 ID，不自造名称。
- 绝区零 stats：active_days、achievement_count、avatar_num、buddy_num、world_level_name；角色 name_mi18n、role_square_url、level/rank，weapon 音擎、equip 驱动盘、skills、properties。
- 主项缺失展示“暂不支持”，不猜为 0；装备或技能详情未提供则明确提示“官方未提供/暂不支持”。零值仅在字段明确存在时显示。

验证成功后只重试原查询一次；概览、列表、单角色详情各为独立查询与快照，避免多请求中途验证造成前一条反复请求。错误保留已有快照并显示时间/过期提示；账号或游戏角色切换取消旧请求，禁止旧响应回写。


## 展示与本地验证

- 概览在游戏详情页：活跃天数、成就、角色数为默认三项，探索/收集统计可展开；角色信息从概览卡片进入。
- 列表和角色详情中的命座/星魂/影画统一为右上角角标，等级单独显示；缺失等级和角标明确显示未知/暂不支持，不猜为 0。
- 原神装备属性按官方 property_map 解析名称，圣遗物副词条包含 sub_property_list；公开模型只用于交叉核对数据结构。
- 定向测试覆盖字段解析（含真实零值与缺失）、角色与账号隔离、旧 generation 拒绝、失败保留缓存、官方验证提示与端点/请求体绑定、角标位置及宽窄窗口。
- 所有预览使用演示账号与数值，官方公开素材只用作图标；不等于当前账号请求成功。真实数据仍待用户手动完成官方验证；绝区零内置验证按钮已开放（V4 挑战创建实测成功），端到端解除限制仍待验收。
