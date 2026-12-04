# 绝区零免启动逐抽记录研究

## 结论：真实账号只读验证成功

绝区零存在区别于官方调频统计的完整逐抽接口：已有米游社 App SToken → genAuthKey（game_biz=nap_cn）→ getGachaLog。无需启动游戏、提取游戏网页缓存或重新扫码。

这里的「完整逐抽」指接口返回每抽物品，包括 S／A／B 级，不代表已经取得账号全部历史。仅验证了各池首屏和独家频道第二页，尚未翻到末页，也未核实官方保留期限。

## 依据与请求结构

社区实现线索：

- [Lotus-Yunzai zzz-gacha-auth.ts](https://github.com/MOPELotus/Lotus-Yunzai/blob/main/packages/hoyo-client/zzz-gacha-auth.ts)：明确构造 nap_cn 的 genAuthKey 请求和带 real_gacha_type 的逐抽链接。
- [zzz-signal-search-export getData.js](https://github.com/earthjasonlin/zzz-signal-search-export/blob/main/src/main/getData.js)：从游戏缓存提取授权链接并分页读取逐抽，本研究不使用其游戏缓存授权方式，仅对照记录请求。

实测使用 Hoyo Center 现有 App DS1 签名协议（client_type=2、app_version=2.119.2），无需切换社区实现的 client_type=5 组合：

1. GET https://api-takumi.miyoushe.com/binding/api/getUserGameRolesByStoken，选出 nap_cn 角色并核对归属。注意现有 Go AppRoles 解析器只保留原神／星铁，正式接入前需要扩展，不能把「被本地过滤」当「服务端没有角色」。
2. POST https://api-takumi.miyoushe.com/binding/api/genAuthKey，body 包含 auth_appid=webview_gacha、game_biz=nap_cn、数字 game_uid 与 region；带既有 SToken 与 App 签名。
3. GET https://public-operation-nap.mihoyo.com/common/gacha_record/api/getGachaLog，参数 authkey、authkey_ver=1、sign_type=2、auth_appid=webview_gacha、game_biz=nap_cn、region、lang=zh-cn、real_gacha_type、size=20、page、end_id。使用 URL 编码保留 authkey 的加号。

卡池：real_gacha_type=2 独家频道、3 音擎频道、1 常驻频道、5 邦布频道。逐抽返回的 gacha_type 是 UIGF 卡池枚举，不是页面 init_log_gacha_type。

## 实测结果

- 角色查询、genAuthKey 均 retcode=0，返回有效 authkey。
- 独家频道首屏 20 条，包含 rank_type=2／3／4（B／A／S）。第二页 20 条、与首屏 ID 交集为 0。
- 音擎、常驻、邦布首屏各 20 条，全部 retcode=0，逐条 UID 与当前角色一致。
- 返回字段：count、gacha_id、gacha_type、id、item_id、item_type、lang、name、rank_type、time、uid。响应另给出 region_time_zone。
- 取独家频道真实首屏，在内存中白名单转换为 UIGF v4.2，使用 UIGF-Org 官方 JSON Schema 校验通过。未将真实逐抽或转换后的 JSON 写入磁盘。

## 与现有功能的关系

现有 /event/nap_gacha_record 官方调频统计仍只提供汇总与出 S 节点，不能直接转换成 UIGF。新链路具有真实逐抽所需信息，所以绝区零能够实现「账号免启动同步逐抽 → 按 ID 保存去重 → 导出 UIGF」。不需要伪造 A／B 级记录或时间。

后续已接入 Go／MyGo 的二级「逐抽记录与 UIGF」页面：四池翻页、进度、按 ID 合并保存、S／A／B 查看、频道筛选、分页与 UIGF 导出。默认仍用官方统计和官方 UP 标，两者不混加。模拟接口验证同步保留旧 UIGF 历史和官方汇总，失败不部分保存；尚未执行真实账号全量同步。现有网页登录 Cookie 不是 SToken；若用户只授权网页登录，使用新链路仍需明确授权 App SToken。已有 App SToken 的用户可复用，不必再次扫码。

所有账号凭据和 authkey 仅在内存使用；未修改系统密钥环、游戏文件、Prefix 或现有本地记录。
