# 抽卡统计展示素材

游戏官方素材不适用本项目 MIT 授权，权利归各自权利人所有。

| 游戏 | 本地素材 | 官方来源 |
| --- | --- | --- |
| 绝区零 | `internal/desktop/assets/gacha/nap-up.png` | [官方调频统计](https://act.mihoyo.com/zzz/event/gacha-record/index.html) 的 `index_583ec1fce6528ae1b85a.js`，模块 `81961` 内嵌 PNG；`styles_01b7a1c388bcf4065c97.js` 的 `upBadge` 引用该模块 |
| 崩坏：星穹铁道 | `internal/desktop/assets/gacha/hkrpg-up.png` | [官方跃迁统计](https://act.mihoyo.com/sr/event/gt-aio/gacha-records/index.html) 的 `452.6fa4fcce.js` 中 `BadgeUp` 组件引用 [up.a2f6c878.svg](https://act.mihoyo.com/sr/event/gt-aio/gacha-records/up.a2f6c878.svg)；仅栅格化，不改形状或配色 |

2026-12-04 核对。两款游戏分别使用自己的 UP 素材，只根据官方记录的 UP 字段显示，不根据角色名称猜测。原神暂未确认可用于此处的官方标记，按用户选择沿用星铁 UP 图标，不宣称它是原神官方素材。

各游戏统计页只展示当前游戏，不提供跨游戏统计切换；统一账号与授权仍在账号管理中保留。

原神角色头像映射：EnkaNetwork/API-docs 的 store/characters.json、store/loc.json（2026-12-04）。使用 enka.network/ui 的公开图片，无账号参数；详见 [原神记录](genshin-records.md)。
