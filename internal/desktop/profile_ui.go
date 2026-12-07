package desktop

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/ui"
)

type profileUI struct {
	gridViewportWidth         float32
	showMore                  bool
	action                    accountAction
	identity                  string
	cache                     map[string]*account.Chronicle
	messages                  map[string]string
	selected, verificationKey string
	verification              *account.VerificationRequired
	verificationBusy          bool
}

func (a *App) resetProfile(code string) {
	v := &a.accountState().game(code).profile
	v.action.stop()
	*v = profileUI{action: v.action}
}
func (a *App) selectProfileRole(code string) {
	s := a.accountState()
	g := s.game(code)
	v := &g.profile
	r, ok := g.role()
	aid := chronicleAccountID(s, code)
	identity := ""
	if ok && aid != "" {
		identity = aid + "/" + r.GameBiz + "/" + r.Region + "/" + r.GameUID
	}
	if sync := a.accountSync[code]; sync != nil && sync.verifiedIdentity != "" && sync.verifiedIdentity != accountSyncIdentity(s, g, code) {
		sync.verified, sync.verifiedIdentity = nil, ""
	}
	if v.identity == identity && v.cache != nil {
		return
	}
	a.resetProfile(code)
	v = &g.profile
	v.identity = identity
	v.cache = map[string]*account.Chronicle{}
	v.messages = map[string]string{}
}
func (a *App) loadProfileSection(code, section string) {
	a.selectProfileRole(code)
	s := a.accountState()
	g := s.game(code)
	v := &g.profile
	if v.identity == "" {
		return
	}
	if _, ok := v.cache[section]; ok {
		return
	}
	v.cache[section] = nil
	r, _ := g.role()
	snap, err := a.chronicleStore().Load(chronicleAccountID(s, code), r, section, false)
	if err == nil {
		a.rememberGameArtwork(code, snap)
		v.cache[section] = snap
	} else if !errors.Is(err, account.ErrNotFound) {
		v.messages[section] = "本机缓存无法读取，请手动刷新。"
	}
}
func (a *App) refreshProfile(code, section string) {
	a.refreshProfileWithContext(code, section, a.accountContext())
}
func (a *App) refreshProfileWithContext(code, section string, parent context.Context) {
	a.loadProfileSection(code, section)
	s := a.accountState()
	g := s.game(code)
	v := &g.profile
	r, ok := g.role()
	client, available := s.client.(chronicleClient)
	if !ok || !available || v.identity == "" || v.action.busy || s.authBlocked() || v.verificationBusy {
		return
	}
	identity, aid := v.identity, chronicleAccountID(s, code)
	web, session := s.web, s.session
	ctx, gen := v.action.begin(parent)
	v.messages[section] = "正在读取米游社官方数据…"
	go func() {
		snap, err := client.FetchChronicle(ctx, web, session, r, section, false)
		a.Update(func() { a.acceptProfile(code, section, identity, aid, r, gen, snap, err) })
	}()
}
func (a *App) acceptProfile(code, section, identity, aid string, r account.Role, gen uint64, snap *account.Chronicle, err error) {
	s := a.accountState()
	g := s.game(code)
	v := &g.profile
	if !v.action.accepts(gen) {
		return
	}
	v.action.stop()
	defer a.continueAccountSync(code)
	current, ok := g.role()
	if !ok || v.identity != identity || chronicleAccountID(s, code) != aid || current.GameBiz != r.GameBiz || current.GameUID != r.GameUID || current.Region != r.Region {
		return
	}
	v.verification = nil
	v.verificationBusy = false
	if err != nil {
		errors.As(err, &v.verification)
		v.verificationKey = section
		a.detailRefreshResult(code, section, err)
		v.messages[section] = noteError(err) + " 已有缓存保留；不会自动重试。"
		return
	}
	if snap == nil || snap.Section != section || snap.Previous || snap.AccountID != aid || snap.Role.GameBiz != r.GameBiz || snap.Role.GameUID != r.GameUID || snap.Role.Region != r.Region {
		v.messages[section] = "返回角色与所选角色不符，未更新数据。"
		return
	}
	a.rememberGameArtwork(code, snap)
	v.cache[section] = snap
	v.messages[section] = "已更新官方数据。"
	if err := a.chronicleStore().Save(snap); err != nil {
		v.messages[section] = "已更新，但本机缓存保存失败。"
	}
}
func (a *App) openCharacters(code string) {
	a.openAccount(code)
	s := a.accountState()
	s.profile = true
	s.manageAuth = false
	a.selectProfileRole(code)
	s.game(code).profile.selected = ""
	a.loadProfileSection(code, "characters")
}
func (a *App) profileControls(c *ui.Context, code, section, label string) bool {
	s := a.accountState()
	g := s.game(code)
	v := &g.profile
	if s.loading {
		ui.Text(c, "正在读取登录状态…").FontSize(12)
		return false
	}
	if chronicleAccountID(s, code) == "" {
		ui.Text(c, "登录米游社后查看账号概览与已拥有角色。").FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
		if featureButton(c, "登录米游社").Clicked() {
			a.openAccount(code)
		}
		return false
	}
	switched := false
	labels := []string{}
	for _, r := range g.roles {
		labels = append(labels, accountRoleLabel(r))
	}
	if len(labels) == 0 {
		ui.Text(c, "尚未加载该游戏账号角色。").FontSize(12)
		if featureButton(c, "加载账号角色").Disabled(s.authBlocked() || g.action.busy).Clicked() {
			a.loadAccountRoles(code)
		}
		return false
	}
	ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		if ui.Select(c.Key("profile-account-role/"+code), &g.selected, labels).Disabled(v.action.busy || v.verificationBusy).Changed() {
			a.selectProfileRole(code)
			switched = true
			if section == "overview" {
				a.loadProfileSection(code, section)
			} else {
				a.loadProfileSection(code, "characters")
			}
		}
		ui.Spacer(c)
		if featureButton(c, label).Padding(8, 14).Radius(12).TextColor(c.Theme().Accent).Background(c.Theme().Accent.Alpha(.10)).Disabled(v.action.busy || v.verificationBusy || s.authBlocked()).Clicked() {
			a.refreshProfile(code, section)
		}
	})
	return !switched
}
func (a *App) renderProfileStatus(c *ui.Context, code, section string) {
	v := &a.accountState().game(code).profile
	combinedSource := false
	if snap := v.cache[section]; snap != nil {
		label := "更新于 " + time.Unix(snap.Updated, 0).Local().Format("01-02 15:04")
		if time.Since(time.Unix(snap.Updated, 0)) > 15*time.Minute {
			label += " · 已超过15分钟，请刷新"
		}
		if section == "overview" {
			label += " · 米游社官方数据 · 只读快照"
			combinedSource = true
		}
		ui.Text(c, label).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
	}
	if v.messages[section] != "" {
		ui.Text(c, v.messages[section]).FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
	}
	if v.verification != nil && v.verificationKey == section {
		a.renderProfileVerification(c, code)
	}
	if !combinedSource {
		ui.Text(c, "米游社官方数据 · 只读快照").FontSize(10).TextColor(c.Theme().TextMuted)
	}
}
func profileStats(c *ui.Context, stats []account.ProfileStat) {
	ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
		for i, st := range stats {
			color := c.Theme().Accent
			if i%3 == 1 {
				color = ui.Hex("#b5a5ee")
			} else if i%3 == 2 {
				color = ui.Hex("#d9bb7a")
			}
			ui.Column(c).MinWidth(136).Grow(1).Gap(8).Padding(14, 16).Radius(15).Background(color.Alpha(.07)).Children(func() {
				ui.Text(c, st.Value).FontSize(23).Bold().TextColor(color)
				ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
					featureIcon(c, featureKind(st.Label), 16, c.Theme().Accent)
					ui.Text(c, st.Label).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
				})
			})
		}
	})
}
func (a *App) renderOverview(c *ui.Context, code string) {
	if !accountSupported(code) {
		return
	}
	a.loadProfileSection(code, "overview")
	v := &a.accountState().game(code).profile
	ui.Column(c.Key("game-overview/"+code)).FillWidth().Gap(13).Padding(20, 22).Radius(20).Background(c.Theme().Surface).Children(func() {
		ui.Row(c).FillWidth().Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
				featureIcon(c, "overview", 21, c.Theme().Accent)
				ui.Text(c, "账号概览").FontSize(18).Bold()
			})
			ui.Spacer(c)
			if featureButton(c, characterListLabel(code)+" ›").FontSize(12).Clicked() {
				a.openCharacters(code)
			}
		})
		if !a.profileControls(c, code, "overview", "刷新概览") {
			return
		}
		if snap := v.cache["overview"]; snap != nil {
			stats := snap.Overview
			profileStats(c, stats[:min(3, len(stats))])
			if len(stats) > 3 {
				label := "展开探索与收集统计"
				if v.showMore {
					label = "收起更多统计"
				}
				if featureButton(c, label).FontSize(11).TextColor(c.Theme().TextMuted).Clicked() {
					v.showMore = !v.showMore
				}
				if v.showMore {
					profileStats(c, stats[3:])
				}
			}
		} else if v.messages["overview"] == "" {
			message := "点击刷新查看活跃天数、成就与角色收集；未查询的数据不显示为0。"
			if code == "hyg" {
				message = "点击刷新查看累计登录天数、等级、星球树与图鉴统计。"
			}
			ui.Text(c, message).FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
		}
		a.renderProfileStatus(c, code, "overview")
	})
}
func (a *App) profileArtwork(c *ui.Context, url, name string, size float32) {
	if image := a.gachaIcon(url); image != nil {
		img := ui.Image(c, image).Label(name+" · 图片").Size(size, size).Radius(12).Fit(ui.Contain)
		if strings.HasPrefix(name, "行迹 #") {
			img.Background(ui.Hex("#52647b"))
		}
	} else {
		if officialArtURL(url) && a.running {
			c.After(30 * time.Second)
		}
		ui.Box(c).Label(name+" · 图片").Size(size, size).Radius(12).Background(c.Theme().Accent.Alpha(.08)).Center().Children(func() { featureIcon(c, featureKind(name), size*.6, c.Theme().Accent) })
	}
}
func firstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return "◇"
}
func characterRankLabel(code string) string {
	return map[string]string{"hk4e": "命座", "hkrpg": "星魂", "nap": "影画", "bh3": "星级", "hyg": "好感等级"}[code]
}
func characterWeaponLabel(code string) string {
	return map[string]string{"hk4e": "武器", "hkrpg": "光锥", "nap": "音擎", "bh3": "武器"}[code]
}
func characterGearLabel(code string) string {
	return map[string]string{"hk4e": "圣遗物", "hkrpg": "遗器", "nap": "驱动盘", "bh3": "圣痕"}[code]
}
func profileValue(v string) string {
	if v == "" {
		return "暂不支持"
	}
	return v
}
func (a *App) renderCharacters(c *ui.Context, code string) {
	a.loadProfileSection(code, "characters")
	g := a.accountState().game(code)
	v := &g.profile
	section := "characters"
	if v.selected != "" {
		section = "character-" + v.selected
		a.loadProfileSection(code, section)
	}
	ui.Column(c).FillWidth().Gap(16).Children(func() {
		ui.Row(c).FillWidth().Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
			featureIcon(c, "person", 25, c.Theme().Accent)
			ui.Text(c, characterListLabel(code)).FontSize(24).Bold()
			ui.Spacer(c)
			if v.selected != "" && featureButton(c, characterBackLabel(code)).Clicked() {
				v.selected = ""
				section = "characters"
			}
		})
		refreshLabel := "刷新角色数据"
		if code == "hyg" {
			refreshLabel = "刷新居民数据"
		}
		if !a.profileControls(c, code, section, refreshLabel) {
			return
		}
		if v.selected == "" {
			snap := v.cache["characters"]
			if snap == nil {
				ui.Text(c, "点击刷新读取已拥有角色，未获取的数据不会用演示角色替代。").FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
			} else {
				noun := "角色"
				if code == "hyg" {
					noun = "居民"
				}
				ui.Text(c, fmt.Sprintf("已获取 %d 位%s", len(snap.Characters), noun)).FontSize(12).TextColor(c.Theme().TextMuted)
				if len(snap.Characters) == 0 {
					ui.Text(c, "官方返回的角色列表为空。").FontSize(13)
				}
				characterGrid(c, &v.gridViewportWidth).Children(func() {
					for _, ch := range snap.Characters {
						ui.Column(c.Key("owned-character/" + ch.ID)).Label(ch.Name + " · 角色卡片").FillWidth().Gap(5).Padding(10).Radius(15).Background(c.Theme().Surface).Children(func() {
							ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
								a.profileArtwork(c, ch.Icon, ch.Name, 54)
								ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
									ui.Text(c, ch.Name).FontSize(14).Bold().Wrap()
									if code != "hyg" {
										ui.Text(c, "Lv. "+profileValue(ch.Level)).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
									}
									if ch.Element != "" {
										ui.Text(c, ch.Element).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
									}
									characterRankTag(c, code, ch.Rank)
								})
							})
							if featureButton(c, characterViewLabel(code)).FillWidth().FontSize(11).Padding(3, 8).Height(24).Clicked() {
								v.selected = ch.ID
								a.loadProfileSection(code, "character-"+ch.ID)
								if v.cache["character-"+ch.ID] == nil && !v.action.busy && !v.verificationBusy {
									a.refreshProfile(code, "character-"+ch.ID)
								}
							}
						})
					}
				})
			}
		} else {
			snap := v.cache[section]
			if snap != nil && len(snap.Characters) > 0 {
				a.renderCharacterDetail(c, code, snap.Characters[0])
			} else {
				ui.Text(c, "尚未取得该角色详情，请刷新或完成官方验证。").FontSize(13).TextColor(c.Theme().TextMuted).Wrap()
			}
		}
		a.renderProfileStatus(c, code, section)
	})
}
func (a *App) renderCharacterDetail(c *ui.Context, code string, ch account.CharacterItem) {
	if featureButton(c, "查看角色 Wiki ›").Clicked() {
		a.openWiki(code, ch.Name)
	}
	if code == "hyg" {
		a.renderResidentDetail(c, ch)
		return
	}
	ui.Row(c).FillWidth().Wrap().Gap(18).Padding(20).Radius(20).Background(c.Theme().Surface).AlignItems(ui.Center).Children(func() {
		a.profileArtwork(c, ch.Icon, ch.Name, 100)
		characterRankBadge(c, code, ch.Rank, 16)
		ui.Column(c).Grow(1).MinWidth(140).Gap(9).Children(func() {
			ui.Text(c, ch.Name).FontSize(25).Bold().Wrap().MarginRight(72)
			ui.Text(c, "Lv. "+profileValue(ch.Level)).FontSize(15).TextColor(c.Theme().Accent)
			if ch.Element != "" {
				ui.Text(c, ch.Element).FontSize(12).TextColor(c.Theme().TextMuted)
			}
			if ch.Rarity != "" {
				ui.Text(c, "稀有度 "+ch.Rarity).FontSize(11).TextColor(c.Theme().TextMuted)
			}
		})
	})
	if account.CultivationSupported(account.Game(code).Biz) {
		if featureButton(c, "制定养成计划 ›").Disabled(a.accountState().game(code).cultivation.action.busy).Clicked() {
			a.openCultivation(code, ch.ID)
		}
	}
	ui.Text(c, characterWeaponLabel(code)).FontSize(18).Bold()
	if ch.Weapon == nil {
		ui.Text(c, "未装备，或官方未提供"+characterWeaponLabel(code)+"信息。").FontSize(12).TextColor(c.Theme().TextMuted)
	} else {
		a.renderCharacterGear(c, code, *ch.Weapon, map[string]string{"hk4e": "精炼", "hkrpg": "叠影", "nap": "星级"}[code])
	}
	ui.Text(c, characterGearLabel(code)).FontSize(18).Bold()
	if len(ch.Gear) == 0 {
		ui.Text(c, "未装备，或官方未提供"+characterGearLabel(code)+"详情。").FontSize(12).TextColor(c.Theme().TextMuted)
	}
	for _, gear := range ch.Gear {
		a.renderCharacterGear(c, code, gear, "")
	}
	ui.Text(c, "技能").FontSize(18).Bold()
	if len(ch.Skills) == 0 {
		ui.Text(c, "官方未提供技能详情，暂不支持。").FontSize(12).TextColor(c.Theme().TextMuted)
	} else {
		renderProfilePairs(c, ch.Skills)
	}
	if len(ch.Properties) > 0 {
		ui.Text(c, "角色属性").FontSize(18).Bold()
		renderProfilePairs(c, ch.Properties)
	}
}
func renderProfilePairs(c *ui.Context, pairs []account.ProfileStat) {
	ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
		for _, st := range pairs {
			ui.Row(c).Gap(12).Padding(10, 12).Radius(12).Background(c.Theme().Surface).Children(func() {
				ui.Text(c, st.Label).FontSize(12).TextColor(c.Theme().TextMuted)
				ui.Text(c, st.Value).FontSize(12).Bold()
			})
		}
	})
}
func (a *App) renderCharacterGear(c *ui.Context, code string, g account.CharacterGear, rankLabel string) {
	ui.Column(c).FillWidth().Gap(10).Padding(15).Radius(16).Background(c.Theme().Surface).Children(func() {
		ui.Row(c).FillWidth().Wrap().Gap(12).AlignItems(ui.Center).Children(func() {
			a.profileArtwork(c, g.Icon, g.Name, 54)
			ui.Column(c).Grow(1).MinWidth(100).Gap(5).Children(func() {
				ui.Text(c, g.Name).FontSize(15).Bold().Wrap()
				if featureButton(c, "查阅 Wiki ›").FontSize(11).Clicked() {
					a.openWiki(code, g.Name)
				}
				parts := []string{"Lv. " + profileValue(g.Level)}
				if g.Rank != "" && rankLabel != "" {
					parts = append(parts, rankLabel+" "+g.Rank)
				}
				if g.Slot != "" {
					parts = append(parts, "部位 "+g.Slot)
				}
				ui.Text(c, strings.Join(parts, " · ")).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
			})
		})
		if len(g.Properties) > 0 {
			renderProfilePairs(c, g.Properties)
		}
	})
}

// Use each game's own constellation term in both list tags and detail badges.
func characterRankTag(c *ui.Context, code, rank string) ui.Element {
	if rank == "" {
		rank = "未知"
	}
	return ui.Text(c, characterRankLabel(code)+" "+rank).FontSize(11).Bold().Padding(5, 8).Radius(9).Background(c.Theme().Accent.Alpha(.14)).TextColor(c.Theme().Accent)
}
func characterRankBadge(c *ui.Context, code, rank string, inset float32) {
	characterRankTag(c, code, rank).Absolute().Top(inset).Right(inset)
}
