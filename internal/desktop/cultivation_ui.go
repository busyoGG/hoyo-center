package desktop

import (
	"context"
	"errors"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/ui"
	"strconv"
	"time"
)

type cultivationUI struct {
	action            accountAction
	identity, message string
	book              *account.CultivationBook
	source            *account.CultivationSource
	target            account.CultivationTarget
	result            *account.CultivationPlan
	confirmClear      bool
}
type cultivationClient interface {
	FetchCultivationSource(context.Context, *account.Credential, *account.Session, account.Role, string) (*account.CultivationSource, error)
	ComputeCultivation(context.Context, *account.Credential, *account.Session, account.Role, string, account.CultivationTarget) (*account.CultivationPlan, error)
}

func (a *App) cultivationStore() account.CultivationStore {
	if s := a.accountState(); s.store != nil {
		return s.store.Cultivations()
	}
	return account.CultivationStore{Root: accountStateDir()}
}
func (a *App) resetCultivation(code string) {
	v := &a.accountState().game(code).cultivation
	v.action.stop()
	*v = cultivationUI{action: v.action}
}
func (a *App) selectCultivationRole(code string) {
	s := a.accountState()
	g := s.game(code)
	r, ok := g.role()
	aid := chronicleAccountID(s, code)
	identity := ""
	if ok && aid != "" {
		identity = aid + "/" + r.GameBiz + "/" + r.Region + "/" + r.GameUID
	}
	v := &g.cultivation
	if v.identity == identity {
		return
	}
	a.resetCultivation(code)
	v.identity = identity
	if identity == "" {
		return
	}
	b, e := a.cultivationStore().Load(aid, r)
	if errors.Is(e, account.ErrNotFound) {
		b = &account.CultivationBook{Version: 1, AccountID: aid, Role: r}
	} else if e != nil {
		v.message = "本机养成计划无法读取；为避免覆盖，请先检查备份。"
	}
	v.book = b
}
func (a *App) openCultivation(code, id string) {
	if !account.CultivationSupported(account.Game(code).Biz) {
		return
	}
	a.openAccount(code)
	s := a.accountState()
	s.cultivation = true
	s.manageAuth = false
	a.selectCultivationRole(code)
	if id != "" {
		a.fetchCultivation(code, id, false)
	}
}
func cloneCultivationTarget(t account.CultivationTarget) account.CultivationTarget {
	out := t
	out.Skills = map[string]int{}
	for k, v := range t.Skills {
		out.Skills[k] = v
	}
	return out
}
func (a *App) fetchCultivation(code, id string, compute bool) {
	a.selectCultivationRole(code)
	s := a.accountState()
	g := s.game(code)
	v := &g.cultivation
	client, ok := s.client.(cultivationClient)
	r, roleOK := g.role()
	if !ok || !roleOK || v.identity == "" || v.action.busy || s.authBlocked() {
		return
	}
	if compute && (v.source == nil || v.source.CharacterID != id) {
		return
	}
	identity, aid := v.identity, chronicleAccountID(s, code)
	web, session := s.web, s.session
	target := cloneCultivationTarget(v.target)
	ctx, gen := v.action.begin(a.accountContext())
	v.message = "正在读取官方养成数据…"
	go func() {
		var source *account.CultivationSource
		var result *account.CultivationPlan
		var err error
		if compute {
			result, err = client.ComputeCultivation(ctx, web, session, r, id, target)
		} else {
			source, err = client.FetchCultivationSource(ctx, web, session, r, id)
		}
		a.Update(func() { a.acceptCultivation(code, identity, aid, r, gen, source, result, err) })
	}()
}
func (a *App) acceptCultivation(code, identity, aid string, r account.Role, gen uint64, source *account.CultivationSource, result *account.CultivationPlan, err error) {
	s := a.accountState()
	g := s.game(code)
	v := &g.cultivation
	if !v.action.accepts(gen) {
		return
	}
	v.action.stop()
	current, ok := g.role()
	if !ok || v.identity != identity || chronicleAccountID(s, code) != aid || current.GameBiz != r.GameBiz || current.Region != r.Region || current.GameUID != r.GameUID {
		return
	}
	if err != nil {
		v.message = noteError(err) + " 已有计划和结果保留；不会自动重试。"
		return
	}
	if result != nil {
		if v.source == nil || result.Source.CharacterID != v.source.CharacterID {
			v.message = "返回角色不一致，未更新。"
			return
		}
		a.rememberGameArtwork(code, result)
		v.result = result
		v.source = &result.Source
		v.target = cloneCultivationTarget(result.Target)
		v.message = "官方计算完成。点击「保存计划」后加入本地材料汇总。"
	} else if source != nil {
		a.rememberGameArtwork(code, source)
		v.source = source
		v.target = account.CultivationDefaults(*source)
		v.result = nil
		v.message = "已取得官方等级与可升级项目，请选择目标。"
	} else {
		v.message = "官方响应缺少养成数据。"
	}
}
func (a *App) saveCultivation(code string) {
	a.selectCultivationRole(code)
	v := &a.accountState().game(code).cultivation
	if v.book == nil || v.result == nil || v.action.busy {
		return
	}
	book := *v.book
	book.Plans = append([]account.CultivationPlan{}, book.Plans...)
	found := false
	for i, p := range book.Plans {
		if p.Source.CharacterID == v.result.Source.CharacterID {
			book.Plans[i] = *v.result
			found = true
			break
		}
	}
	if !found {
		book.Plans = append(book.Plans, *v.result)
	}
	if e := a.cultivationStore().Save(&book); e != nil {
		v.message = "保存失败，原计划保留。"
		return
	}
	v.book = &book
	v.message = "已保存到本机养成计划。"
}
func (a *App) cultivationLevelPicker(c *ui.Context, label string, n account.CultivationNode, value *int, disabled bool) bool {
	options := []string{}
	for i := n.Current; i <= n.Max; i++ {
		options = append(options, strconv.Itoa(i))
	}
	selected := strconv.Itoa(*value)
	changed := false
	ui.Row(c.Key("target/" + n.ID + "/" + label)).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		a.profileArtwork(c, n.Icon, label, 32)
		ui.Column(c).Grow(1).MinWidth(100).Gap(3).Children(func() {
			ui.Text(c, label).FontSize(13).Wrap()
			ui.Text(c, fmt.Sprintf("官方等级 %d → 目标", n.Current)).FontSize(11).TextColor(c.Theme().TextMuted)
		})
		if ui.Select(c, &selected, options).Disabled(disabled).Changed() {
			*value, _ = strconv.Atoi(selected)
			changed = true
		}
	})
	return changed
}
func (a *App) renderCultivationMaterials(c *ui.Context, materials []account.CultivationMaterial, showInventory bool) {
	if len(materials) == 0 {
		ui.Text(c, "官方返回无材料需求。").FontSize(12).TextColor(c.Theme().TextMuted)
		return
	}
	for _, m := range materials {
		ui.Row(c.Key("cultivation-material/"+m.ID)).FillWidth().Gap(12).Padding(10, 12).Radius(14).Background(c.Theme().Background).AlignItems(ui.Center).Children(func() {
			a.profileArtwork(c, m.Icon, m.Name, 34)
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, m.Name).FontSize(13).Wrap()
				if featureButton(c, "材料 Wiki ›").FontSize(11).Clicked() {
					a.openWiki(a.SelectedCode, m.Name)
				}
			})
			ui.Spacer(c)
			ui.Column(c).Gap(3).AlignItems(ui.End).Children(func() {
				ui.Text(c, fmt.Sprintf("需求 %d", m.Required)).FontSize(14).Bold()
				if showInventory {
					label := "库存未返回"
					if m.Owned != nil {
						label = fmt.Sprintf("官方库存 %d", *m.Owned)
					}
					ui.Text(c, label).FontSize(11).TextColor(c.Theme().TextMuted)
				}
			})
		})
	}
}
func (a *App) renderCultivation(c *ui.Context, code string) {
	a.selectCultivationRole(code)
	s := a.accountState()
	g := s.game(code)
	v := &g.cultivation
	busy := v.action.busy || s.authBlocked()
	featureHeading(c, "角色养成计划", "官方需求计算 · 计划仅保存在本机，不执行游戏养成")
	if chronicleAccountID(s, code) == "" {
		ui.Text(c, "请先登录米游社并选择角色。").Wrap()
		return
	}
	labels := []string{}
	for _, r := range g.roles {
		labels = append(labels, accountRoleLabel(r))
	}
	if len(labels) == 0 {
		if featureButton(c, "加载账号角色").Disabled(busy || g.action.busy).Clicked() {
			a.loadAccountRoles(code)
		}
		return
	}
	ui.Row(c).FillWidth().Gap(10).Wrap().Children(func() {
		if ui.Select(c.Key("cultivation-role/"+code), &g.selected, labels).Disabled(busy).Changed() {
			a.selectCultivationRole(code)
		}
		ui.Spacer(c)
		if featureButton(c, "选择已拥有角色 ›").Disabled(busy).Clicked() {
			a.openCharacters(code)
		}
	})
	if v.source != nil {
		source := v.source
		ui.Column(c).FillWidth().Padding(18).Gap(12).Radius(21).Background(c.Theme().Surface).Children(func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				a.profileArtwork(c, source.Icon, source.Name, 56)
				ui.Text(c, source.Name).FontSize(20).Bold()
				ui.Spacer(c)
				if featureButton(c, "更新官方等级").Disabled(busy).Clicked() {
					a.fetchCultivation(code, source.CharacterID, false)
				}
			})
			changed := a.cultivationLevelPicker(c, "角色等级", source.Level, &v.target.Level, busy)
			if source.Equipment != nil {
				changed = a.cultivationLevelPicker(c, source.Equipment.Name, *source.Equipment, &v.target.Equipment, busy) || changed
			}
			for _, n := range source.Skills {
				target := v.target.Skills[n.ID]
				if a.cultivationLevelPicker(c, n.Name, n, &target, busy) {
					v.target.Skills[n.ID] = target
					changed = true
				}
			}
			if changed {
				v.result = nil
			}
			ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
				if featureButton(c, "计算材料需求").Disabled(busy).Clicked() {
					a.fetchCultivation(code, source.CharacterID, true)
				}
				if featureButton(c, "保存计划").Disabled(busy || v.result == nil || v.book == nil).Clicked() {
					a.saveCultivation(code)
				}
			})
			ui.Text(c, "等级读取于 "+time.Unix(source.Queried, 0).Local().Format("01-02 15:04")+" · 官方同步可能延迟").FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
		})
	}
	if v.result != nil {
		ui.Column(c).FillWidth().Padding(18).Gap(12).Radius(21).Background(c.Theme().Surface).Children(func() {
			ui.Text(c, "本次计算 · "+v.result.Source.Name).FontSize(17).Bold()
			a.renderCultivationMaterials(c, v.result.Materials, code == "hkrpg")
			if code == "hkrpg" {
				ui.Text(c, "库存仅覆盖本次计算涉及材料，更新时间未知；缺失不当作 0。").FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
			} else {
				ui.Text(c, "仅显示需求；不从可合成量、缺口或需求反推背包库存。").FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
			}
		})
	}
	ui.Text(c, "已保存计划").FontSize(18).Bold()
	if v.book != nil && len(v.book.Plans) > 0 {
		for _, p := range v.book.Plans {
			ui.Row(c.Key("saved-plan/" + p.Source.CharacterID)).FillWidth().Gap(12).Padding(14).Radius(16).Background(c.Theme().Surface).AlignItems(ui.Center).Children(func() {
				a.profileArtwork(c, p.Source.Icon, p.Source.Name, 40)
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					ui.Text(c, p.Source.Name).FontSize(14).Bold()
					ui.Text(c, fmt.Sprintf("角色 Lv.%d → %d · 计算于 %s", p.Source.Level.Current, p.Target.Level, time.Unix(p.Calculated, 0).Local().Format("01-02 15:04"))).FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
				})
				if featureButton(c, "查看计划").Disabled(busy).Clicked() {
					copy := p
					v.source = &copy.Source
					v.target = cloneCultivationTarget(copy.Target)
					v.result = &copy
				}
			})
		}
		materials, err := account.AggregateCultivation(v.book.Plans)
		if err == nil {
			ui.Column(c).FillWidth().Padding(18).Gap(12).Radius(21).Background(c.Theme().Surface).Children(func() {
				ui.Text(c, "全部计划 · 材料需求汇总").FontSize(17).Bold()
				a.renderCultivationMaterials(c, materials, false)
				ui.Text(c, "汇总只累加需求，不重复累加同一背包库存；计划不会自动跟随游戏进度扣减。").FontSize(11).TextColor(c.Theme().TextMuted).Wrap()
			})
		}
		if featureButton(c, "清空本机计划…").Disabled(busy).Clicked() {
			v.confirmClear = true
		}
		if v.confirmClear {
			ui.Text(c, "确认清空该账号角色的全部养成计划？不会操作游戏。").Wrap()
			ui.Row(c).Gap(10).Children(func() {
				if featureButton(c, "取消").Clicked() {
					v.confirmClear = false
				}
				if featureButton(c, "确认清空").Disabled(busy).Clicked() {
					book := *v.book
					book.Plans = nil
					if err := a.cultivationStore().Save(&book); err != nil {
						v.message = "清空失败，原计划保留。"
					} else {
						v.book = &book
						v.confirmClear = false
					}
				}
			})
		}
	} else {
		ui.Text(c, "暂无计划。进入角色信息，点开角色后选择「制定养成计划」。").FontSize(13).TextColor(c.Theme().TextMuted).Wrap()
	}
	if v.message != "" {
		ui.Text(c, v.message).FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
		if featureButton(c, "打开官方养成工具").Clicked() {
			u := "https://act.mihoyo.com/ys/event/calculator/index.html"
			if code == "hkrpg" {
				u = "https://act.mihoyo.com/sr/event/cultivation-tool/index.html"
			}
			c.OpenURL(u)
		}
	}
}
