# 原生 Wiki 阅读器

## 来源与边界

五款游戏使用米游社各自的社区共建 Wiki，不将社区攻略称为官方游戏数据。公开分类、按需分类列表与关键词搜索不使用账号 Cookie，不登录、不执行网页脚本、不全站抓取。界面提供来源原文及源响应中的作者／编辑／更新时间（仅字段存在时显示），不声称获得内容转载许可；用户按需读取，不能据接口可访问推断站点授予再分发权。后续若来源明确禁止客户端读取，应停用对应适配。

| 游戏 | 来源 | 原生正文 |
| --- | --- | --- |
| 原神 | 观测枢 `ys_obc` | `hoyowiki/genshin/wapi/entry_page` |
| 星穹铁道 | 开拓者笔记 `sr_wiki` | blackboard `v1/content/info`，RPG 模板 |
| 绝区零 | 绳网情报站 `zzz_wiki` | `hoyowiki/zzz/wapi/entry_page` |
| 崩坏3 | 圣芙蕾雅档案馆 `bh3_wiki` | blackboard `v1/content/info`，HTML 模板 |
| 星布谷地 | 繁星档案馆 `hyg_wiki` | 正文请求返回 `-3005`，停止继续请求；原生目录／搜索可用，条目打开来源网页 |

分类来自 `common/blackboard/{app}/v1/home/map?app_sn={app}` 中图鉴分组；列表使用 `v1/home/content/list`，搜索使用 `v1/search/content`。名称、分类和图片地址动态读取，不内置游戏资料包。

## 本地行为

入口：游戏详情 → 游戏 Wiki；角色／装备详情和养成材料提供按名称搜索入口，不将名称搜索第一条结果直接当作唯一对应角色。

仅缓存访问到的公开数据，存于 `~/.cache/hoyo_center/wiki/`，按游戏隔离；24 小时后再次打开时检查更新，手动刷新保留。图片复用 `artwork/` 下载缓存，失败显示通用符号，不冒充已加载图片。失败保留旧正文和列表，不自动连续重试。恢复备份期间不发起 Wiki 读取，运行中的读取会阻止恢复。

原生正文展示可解析的文字、图片、材料与表格行；不承诺完整复现视频、互动图表、层级选择器、复杂模板和所有公式。页面始终显示部分内容提示与原文入口，未知正文不能被当作已完整加载。资料中的等级／突破目标不是账号当前等级或养成需求。

## 验证

`go test ./internal/wiki`：请求无账号凭据、访问受限只请求一次、异常 ID、图片地址白名单、HTML 脚本过滤、缓存游戏隔离。

`go test ./internal/desktop -run "TestWiki|TestGameSwitchReturnsToDetails"`：页面导航与保留列表。

可选实读响应回放：`HOYO_WIKI_REPLAY=/path/to/captured/public/responses go test ./internal/wiki -run TestCapturedWikiDocuments -v`；响应只保留在本机，不将整篇社区内容随程序分发。深浅色／宽窄窗预览使用公开 Wiki 样本，不使用账号数据。
