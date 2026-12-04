# 国服逐抽授权验证（实验入口）

此入口用于验证「不启动游戏，通过账号授权申请原神／星铁抽卡 authkey」的可用性；**不是全量抽卡同步功能**。绝区零官方统计登录保持独立。

## 用户流程

账号页面 →「授权逐抽记录…」→ 阅读账号级权限 →「我了解权限，生成二维码」→ 米游社 App 扫码确认 → 保存 SToken 到系统密钥环 → 选择原神／星铁国服角色 →「验证逐抽访问」。二维码使用米游社 App 授权（token_types=1），不再使用游戏 SDK 登录二维码；不启动本机游戏。已登录绝区零统计账号时，新扫码须为同一账号。

扫码、角色获取成功均不代表逐抽权限可用；必须同时取得 authkey、读取限定角色池首页成功。空页仅表示该池暂无可返回记录，不代表全账号无历史。取消／过期不覆盖已有授权。

SToken 不是抽卡专用只读凭据。不再申请 Game Token；SToken、账号标识、设备 ID 仅序列化到系统密钥环 https://hoyo-center.local/accounts/gacha-cn 。authkey 仅用于本次请求，不显示、不导出、不落盘。网络错误不附带请求 URL 或官方原始响应，验证数据不写日志、配置或快照。

删除本机逐抽凭据仅删除此密钥环项，不影响绝区零 Cookie，不意味着服务端吊销。撤销其他客户端登录需在官方账号安全中心操作。

## 星铁后续发现：另有免启动官方统计路线

已有 SToken 经官方 ma-cn-session 交换网页 Cookie Token，再由 badge 登录取得星铁活动 Cookie，可读取官方卡池统计与五星记录。本账号已实测六类池及限定角色池翻页成功，不启动游戏、不重新扫码。此路线不使用 authkey，不等于完整逐抽数据；目前仅研究验证，尚未接入界面。详见 [研究文档的后续突破](star-rail-warp-research.md#后续突破免启动的官方跃迁统计链路)。

## 协议来源与验证边界

- [UIGF Game Token 扫码文档](https://github.com/UIGF-org/mihoyo-api-collect/blob/main/hoyolab/login/qrcode_hk4e.md)、[令牌交换与 genAuthKey](https://github.com/UIGF-org/mihoyo-api-collect/blob/main/hoyolab/user/token.md)：旧仓库标记过时，不能视为当前账号已验证。最初使用 SDK 登录二维码的实测在手机确认后返回 -3503，未取得凭据；已改用 /account/ma-cn-passport/app/createQRLogin 与 queryQRLoginStatus，创建响应明确要求 token_types=1。扫码成功仍须验证返回的 SToken 和逐抽接口，不将通知邮件当作凭据交付。
- [新版 UIGF SDK](https://github.com/UIGF-org/mihoyo-api-sdk/blob/main/src/game-account.tsp) 仍定义交换和 genAuthKey。
- [Starward PassportClient](https://github.com/Scighost/Starward/blob/main/src/Starward.Core/Passport/PassportClient.cs)、同目录 DynamicSecret.cs：参考国服 SToken 角色查询、App DS1/client_type=2 组合，版本 2.119.2 与公开 AppSalt1_CN 协议常量。未复制源码。
- [nonebot-plugin-gachalogs](https://github.com/monsterxcn/nonebot-plugin-gachalogs/blob/main/nonebot_plugin_gachalogs/data_source.py) 也有 App DS1/client_type=2 的 genAuthKey 实现。本实现用较新 App 协议组合，不混搭旧网页签名。

官方二维码创建、未扫描轮询已做无账号网络验证。离线验证覆盖确认后交换、角色筛选、两游戏的 authkey 申请与首页读取、凭据不跨服务泄漏及错误不含密钥。**真实账号实测：App 扫码 → SToken → 角色列表 → 原神 authkey → 限定角色池首页 20 条读取成功，未启动游戏。星铁 genAuthKey 返回成功，但逐抽接口返回 -100（authkey error），MHYWarp 的 /common/gacha_record/api/getGachaLog 与 Starward 的 /common/hkrpg_gacha_record/api/getGachaLog 均拒绝本次密钥，尚未打通；这不等于账号登录失效。请求现与 MHYWarp 路径对齐，详见 [星铁研究与实测](star-rail-warp-research.md)。**不绕过风控、验证码或身份验证，不读取浏览器 Cookie，不操作用户游戏、Prefix 或已有脚本。
