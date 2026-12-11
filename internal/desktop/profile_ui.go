package desktop

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type profileUI struct {
	gridViewportWidth         float32
	revision                  *ui.Signal[int]
	showMore                  bool
	showMoreSignal            *ui.Signal[bool]
	action                    accountAction
	identity                  string
	cache                     map[string]*account.Chronicle
	messages                  map[string]string
	selected, verificationKey string
	verification              *account.VerificationRequired
	verificationBusy          bool
}

func (v *profileUI) revisionSignal() *ui.Signal[int] {
	if v.revision == nil {
		v.revision = ui.NewSignal(0)
	}
	return v.revision
}
func (v *profileUI) bumpRevision() {
	revision := v.revisionSignal()
	revision.Set(revision.Peek() + 1)
}

func (a *App) resetProfile(code string) {
	v := &a.accountState().game(code).profile
	v.action.stop()
	revision, showMore := v.revision, v.showMoreSignal
	*v = profileUI{action: v.action, revision: revision, showMoreSignal: showMore}
	if showMore != nil {
		showMore.Set(false)
	}
	if revision != nil {
		revision.Set(revision.Peek() + 1)
	}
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
	defer v.bumpRevision()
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
	v.bumpRevision()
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
	defer v.bumpRevision()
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
func (a *App) profileControls(code, section, label string, selected *ui.Signal[string]) {
	s := a.accountState()
	g := s.game(code)
	v := &g.profile
	accountRevision := s.revisionSignal()
	rolesAvailable := g.rolesAvailable()
	ui.Show(func() bool { _ = accountRevision.Get(); return s.loading }, func() {
		ui.Text("正在读取登录状态…").Style(style.FontSize(12))
	})
	ui.Show(func() bool { _ = accountRevision.Get(); return !s.loading && chronicleAccountID(s, code) == "" }, func() {
		ui.Text("登录米游社后查看账号概览与已拥有角色。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		featureButton("登录米游社").OnClick(func() { a.openAccount(code) })
	})
	ui.Show(func() bool {
		_ = accountRevision.Get()
		return !s.loading && chronicleAccountID(s, code) != "" && !rolesAvailable.Get()
	}, func() {
		ui.Text("尚未加载该游戏账号角色。").Style(style.FontSize(12))
		featureButton("加载账号角色").Disabled(func() bool {
			_ = accountRevision.Get()
			_ = g.revisionSignal().Get()
			_ = v.revisionSignal().Get()
			return s.authBlocked() || g.action.busy
		}).OnClick(func() { a.loadAccountRoles(code) })
	})
	ui.Show(func() bool {
		_ = accountRevision.Get()
		return !s.loading && chronicleAccountID(s, code) != "" && rolesAvailable.Get()
	}, func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Select(g.roleSelection(), func() []string {
				labels := make([]string, 0, len(g.roles))
				for _, role := range g.roles {
					labels = append(labels, accountRoleLabel(role))
				}
				return labels
			}).Key("profile-account-role/" + code).Disabled(func() bool {
				_ = accountRevision.Get()
				_ = g.revisionSignal().Get()
				_ = v.revisionSignal().Get()
				return v.action.busy || v.verificationBusy
			}).OnChange(func() {
				g.acceptRoleSelection()
				a.selectProfileRole(code)
				if selected != nil {
					selected.Set("")
				}
				a.loadProfileSection(code, section)
			})
			ui.Spacer()
			featureButton(label).Style(style.Padding(8, 14), style.Radius(12), style.TextColor(style.Palette.Accent), style.Background(style.Palette.Accent.Alpha(.10))).Disabled(func() bool {
				_ = accountRevision.Get()
				_ = g.revisionSignal().Get()
				_ = v.revisionSignal().Get()
				return v.action.busy || v.verificationBusy || s.authBlocked()
			}).OnClick(func() {
				refreshSection := section
				if section == "characters" && v.selected != "" {
					refreshSection = "character-" + v.selected
				}
				a.refreshProfile(code, refreshSection)
			})
		})
	})
}

func (a *App) renderProfileStatus(code, section string) {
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
		ui.Text(label).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
	}
	if v.messages[section] != "" {
		ui.Text(v.messages[section]).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	}
	if v.verification != nil && v.verificationKey == section {
		a.renderProfileVerification(code)
	}
	if !combinedSource {
		ui.Text("米游社官方数据 · 只读快照").Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
	}
}
func (a *App) profileStats(stats []account.ProfileStat) {
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10)).Children(func() {
		for i, st := range stats {
			color := func() style.Color {
				_ = a.appearanceRevision.Get()
				if i%3 == 1 {
					if a.appearanceDark() {
						return style.Hex("#b5a5ee")
					}
					return style.Hex("#6943b4")
				}
				if i%3 == 2 {
					if a.appearanceDark() {
						return style.Hex("#d9bb7a")
					}
					return style.Hex("#8a5d0a")
				}
				return a.swatchColor(0x79e2cf)
			}
			ui.Column().Style(style.MinWidth(136), style.Grow(1), style.Gap(8), style.Padding(14, 16), style.Radius(15), style.Background(func() style.Color { return color().Alpha(.07) })).Children(func() {
				ui.Text(st.Value).Style(style.FontSize(23), style.FontWeight(style.Bold), style.TextColor(color))
				ui.Row().Style(style.Gap(7), style.Align(style.Center)).Children(func() {
					featureIcon(featureKind(st.Label), 16, style.Palette.Accent)
					ui.Text(st.Label).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})
			})
		}
	})
}
func (a *App) renderOverview(code string) {
	if a.appearanceRevision == nil {
		a.appearanceRevision = ui.NewSignal(0)
	}
	if !accountSupported(code) {
		return
	}
	a.loadProfileSection(code, "overview")
	v := &a.accountState().game(code).profile
	revision := v.revisionSignal()
	if v.showMoreSignal == nil {
		v.showMoreSignal = ui.NewSignal(v.showMore)
	}
	showMore := v.showMoreSignal
	ui.Column().Key("game-overview/"+code).Style(style.Width(style.Fill), style.Gap(13), style.Padding(20, 22), style.Radius(20), style.Background(style.Palette.Surface)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Row().Style(style.Gap(9), style.Align(style.Center)).Children(func() {
				featureIcon("overview", 21, style.Palette.Accent)
				ui.Text("账号概览").Style(style.FontSize(18), style.FontWeight(style.Bold))
			})
			ui.Spacer()
			featureButton(characterListLabel(code) + " ›").Style(style.FontSize(12)).OnClick(func() {
				a.openCharacters(code)
			})
		})
		a.profileControls(code, "overview", "刷新概览", nil)
		ui.Dynamic(func() {
			_ = revision.Get()
			if snap := v.cache["overview"]; snap != nil {
				stats := snap.Overview
				a.profileStats(stats[:min(3, len(stats))])
				if len(stats) > 3 {
					ui.Show(func() bool { return !showMore.Get() }, func() {
						featureButton("展开探索与收集统计").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted)).OnClick(func() { v.showMore = true; showMore.Set(true); revision.Set(revision.Peek() + 1) })
					})
					ui.Show(func() bool { return showMore.Get() }, func() {
						featureButton("收起更多统计").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted)).OnClick(func() { v.showMore = false; showMore.Set(false); revision.Set(revision.Peek() + 1) })
						a.profileStats(stats[3:])
					})
				}
			} else if v.messages["overview"] == "" {
				message := "点击刷新查看活跃天数、成就与角色收集；未查询的数据不显示为0。"
				if code == "hyg" {
					message = "点击刷新查看累计登录天数、等级、星球树与图鉴统计。"
				}
				ui.Text(message).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			}
			a.renderProfileStatus(code, "overview")
		})
	})
}
func (a *App) profileArtwork(url, name string, size float32) {
	image := a.artworkSignal(url)
	ui.DynamicOn(image.Get, func(bitmap *ui.Bitmap) {
		if bitmap != nil {
			img := ui.Image(bitmap).Fit(ui.Contain).Label(name+" · 图片").Style(style.Width(size), style.Height(size), style.Radius(12))
			if strings.HasPrefix(name, "行迹 #") {
				img.Style(style.Background(style.Hex("#52647b")))
			}
			return
		}
		ui.Box().Label(name+" · 图片").Style(style.Width(size), style.Height(size), style.Radius(12), style.Background(style.Palette.Accent.Alpha(.08)), style.Align(style.Center), style.Justify(style.Center)).Children(func() { featureIcon(featureKind(name), size*.6, style.Palette.Accent) })
	})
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
func (a *App) renderCharacters(code string) {
	if a.appearanceRevision == nil {
		a.appearanceRevision = ui.NewSignal(0)
	}
	a.loadProfileSection(code, "characters")
	g := a.accountState().game(code)
	v := &g.profile
	selected := ui.NewSignal(v.selected)
	revision := v.revisionSignal()
	section := "characters"
	if v.selected != "" {
		section = "character-" + v.selected
		a.loadProfileSection(code, section)
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10), style.Align(style.Center)).Children(func() {
			featureIcon("person", 25, style.Palette.Accent)
			ui.Text(characterListLabel(code)).Style(style.FontSize(24), style.FontWeight(style.Bold))
			ui.Spacer()
			ui.Dynamic(func() {
				_ = selected.Get()
				if selected.Peek() != "" {
					featureButton(characterBackLabel(code)).OnClick(func() { v.selected = ""; selected.Set("") })
				}
			})
		})
		refreshLabel := "刷新角色数据"
		if code == "hyg" {
			refreshLabel = "刷新居民数据"
		}
		a.profileControls(code, "characters", refreshLabel, selected)
		ui.Dynamic(func() {
			_ = revision.Get()
			id := selected.Get()
			section := "characters"
			if id != "" {
				section = "character-" + id
			}
			if id == "" {
				snap := v.cache["characters"]
				if snap == nil {
					ui.Text("点击刷新读取已拥有角色，未获取的数据不会用演示角色替代。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				} else {
					noun := "角色"
					if code == "hyg" {
						noun = "居民"
					}
					ui.Textf("已获取 %d 位%s", len(snap.Characters), noun).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					if len(snap.Characters) == 0 {
						ui.Text("官方返回的角色列表为空。").Style(style.FontSize(13))
					}
					characterGrid(&v.gridViewportWidth).Children(func() {
						for _, ch := range snap.Characters {
							ui.Column().Key("owned-character/"+ch.ID).Label(ch.Name+" · 角色卡片").Style(style.Width(style.Fill), style.Gap(5), style.Padding(10), style.Radius(15), style.Background(style.Palette.Surface)).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
									a.profileArtwork(ch.Icon, ch.Name, 54)
									ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
										ui.Text(ch.Name).Style(style.FontSize(14), style.FontWeight(style.Bold))
										if code != "hyg" {
											ui.Text("Lv. "+profileValue(ch.Level)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
										}
										if ch.Element != "" {
											ui.Text(ch.Element).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
										}
										a.characterRankTag(code, ch.Rank)
									})
								})
								featureButton(characterViewLabel(code)).Style(style.Width(style.Fill), style.FontSize(11), style.Padding(3, 8), style.Height(24)).OnClick(func() {
									v.selected = ch.ID
									a.loadProfileSection(code, "character-"+ch.ID)
									if v.cache["character-"+ch.ID] == nil && !v.action.busy && !v.verificationBusy {
										a.refreshProfile(code, "character-"+ch.ID)
									}
									selected.Set(ch.ID)
								})
							})
						}
					})
				}
			} else {
				snap := v.cache[section]
				if snap != nil && len(snap.Characters) > 0 {
					a.renderCharacterDetail(code, snap.Characters[0])
				} else {
					ui.Text("尚未取得该角色详情，请刷新或完成官方验证。").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
				}
			}
			a.renderProfileStatus(code, section)
		})
	})
}
func (a *App) renderCharacterDetail(code string, ch account.CharacterItem) {
	featureButton("查看角色 Wiki ›").OnClick(func() {
		a.openWiki(code, ch.Name)
	})
	if code == "hyg" {
		a.renderResidentDetail(ch)
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(18), style.Padding(20), style.Radius(20), style.Background(style.Palette.Surface), style.Align(style.Center)).Children(func() {
		a.profileArtwork(ch.Icon, ch.Name, 100)
		a.characterRankBadge(code, ch.Rank, 16)
		ui.Column().Style(style.Grow(1), style.MinWidth(140), style.Gap(9)).Children(func() {
			ui.Text(ch.Name).Style(style.FontSize(25), style.FontWeight(style.Bold), style.Margin(0, 72, 0, 0))
			ui.Text("Lv. "+profileValue(ch.Level)).Style(style.FontSize(15), style.TextColor(style.Palette.Accent))
			if ch.Element != "" {
				ui.Text(ch.Element).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			}
			if ch.Rarity != "" {
				ui.Text("稀有度 "+ch.Rarity).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			}
		})
	})
	if account.CultivationSupported(account.Game(code).Biz) {
		featureButton("制定养成计划 ›").Disabled(func() bool {
			g := a.accountState().game(code)
			_ = g.cultivation.revisionSignal().Get()
			return g.cultivation.action.busy
		}).OnClick(func() {
			a.openCultivation(code, ch.ID)
		})
	}
	ui.Text(characterWeaponLabel(code)).Style(style.FontSize(18), style.FontWeight(style.Bold))
	if ch.Weapon == nil {
		ui.Text("未装备，或官方未提供"+characterWeaponLabel(code)+"信息。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	} else {
		a.renderCharacterGear(code, *ch.Weapon, map[string]string{"hk4e": "精炼", "hkrpg": "叠影", "nap": "星级"}[code])
	}
	ui.Text(characterGearLabel(code)).Style(style.FontSize(18), style.FontWeight(style.Bold))
	if len(ch.Gear) == 0 {
		ui.Text("未装备，或官方未提供"+characterGearLabel(code)+"详情。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	}
	for _, gear := range ch.Gear {
		a.renderCharacterGear(code, gear, "")
	}
	ui.Text("技能").Style(style.FontSize(18), style.FontWeight(style.Bold))
	if len(ch.Skills) == 0 {
		ui.Text("官方未提供技能详情，暂不支持。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	} else {
		renderProfilePairs(ch.Skills)
	}
	if len(ch.Properties) > 0 {
		ui.Text("角色属性").Style(style.FontSize(18), style.FontWeight(style.Bold))
		renderProfilePairs(ch.Properties)
	}
}
func renderProfilePairs(pairs []account.ProfileStat) {
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8)).Children(func() {
		for _, st := range pairs {
			ui.Row().Style(style.Gap(12), style.Padding(10, 12), style.Radius(12), style.Background(style.Palette.Surface)).Children(func() {
				ui.Text(st.Label).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.Text(st.Value).Style(style.FontSize(12), style.FontWeight(style.Bold))
			})
		}
	})
}
func (a *App) renderCharacterGear(code string, g account.CharacterGear, rankLabel string) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(10), style.Padding(15), style.Radius(16), style.Background(style.Palette.Surface)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(12), style.Align(style.Center)).Children(func() {
			a.profileArtwork(g.Icon, g.Name, 54)
			ui.Column().Style(style.Grow(1), style.MinWidth(100), style.Gap(5)).Children(func() {
				ui.Text(g.Name).Style(style.FontSize(15), style.FontWeight(style.Bold))
				featureButton("查阅 Wiki ›").Style(style.FontSize(11)).OnClick(func() {
					a.openWiki(code, g.Name)
				})
				parts := []string{"Lv. " + profileValue(g.Level)}
				if g.Rank != "" && rankLabel != "" {
					parts = append(parts, rankLabel+" "+g.Rank)
				}
				if g.Slot != "" {
					parts = append(parts, "部位 "+g.Slot)
				}
				ui.Text(strings.Join(parts, " · ")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			})
		})
		if len(g.Properties) > 0 {
			renderProfilePairs(g.Properties)
		}
	})
}

// Use each game's own constellation term in both list tags and detail badges.
func (a *App) characterRankTag(code, rank string) ui.Element {
	if rank == "" {
		rank = "未知"
	}
	return ui.Text(characterRankLabel(code)+" "+rank).Style(style.FontSize(11), style.FontWeight(style.Bold), style.Padding(5, 8), style.Radius(9), style.Background(func() style.Color { _ = a.appearanceRevision.Get(); return a.swatchColor(0x79e2cf).Alpha(.14) }), style.TextColor(func() style.Color { _ = a.appearanceRevision.Get(); return a.swatchColor(0x79e2cf) }))
}
func (a *App) characterRankBadge(code, rank string, inset float32) {
	a.characterRankTag(code, rank).Style(style.Position(style.Absolute), style.Top(inset), style.Right(inset))
}
