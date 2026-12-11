package desktop

import (
	"context"
	"errors"
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strconv"
	"time"
)

type cultivationUI struct {
	action            accountAction
	revision          *ui.Signal[int]
	sourceRevision    *ui.Signal[int]
	identity, message string
	book              *account.CultivationBook
	source            *account.CultivationSource
	target            account.CultivationTarget
	result            *account.CultivationPlan
	confirmClear      bool
}

func (v *cultivationUI) changed() {
	if v.revision != nil {
		v.revision.Set(v.revision.Peek() + 1)
	}
}

func (v *cultivationUI) revisionSignal() *ui.Signal[int] {
	if v.revision == nil {
		v.revision = ui.NewSignal(0)
	}
	return v.revision
}

func (v *cultivationUI) sourceChanged() {
	v.changed()
	if v.sourceRevision != nil {
		v.sourceRevision.Set(v.sourceRevision.Peek() + 1)
	}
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
	*v = cultivationUI{action: v.action, revision: v.revision, sourceRevision: v.sourceRevision}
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
		v.sourceChanged()
		return
	}
	b, e := a.cultivationStore().Load(aid, r)
	if errors.Is(e, account.ErrNotFound) {
		b = &account.CultivationBook{Version: 1, AccountID: aid, Role: r}
	} else if e != nil {
		v.message = "本机养成计划无法读取；为避免覆盖，请先检查备份。"
	}
	v.book = b
	v.sourceChanged()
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
	v.changed()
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
	defer v.changed()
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
		v.sourceChanged()
	} else if source != nil {
		a.rememberGameArtwork(code, source)
		v.source = source
		v.target = account.CultivationDefaults(*source)
		v.result = nil
		v.message = "已取得官方等级与可升级项目，请选择目标。"
		v.sourceChanged()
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
	defer v.changed()
	v.changed()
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
func (a *App) cultivationLevelPicker(label string, n account.CultivationNode, value int, disabled func() bool, onChange func(int)) {
	options := []string{}
	for i := n.Current; i <= n.Max; i++ {
		options = append(options, strconv.Itoa(i))
	}
	selected := ui.NewSignal(strconv.Itoa(value))
	ui.Row().Key("target/"+n.ID+"/"+label).Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
		a.profileArtwork(n.Icon, label, 32)
		ui.Column().Style(style.Grow(1), style.MinWidth(100), style.Gap(3)).Children(func() {
			ui.Text(label).Style(style.FontSize(13))
			ui.Textf("官方等级 %d → 目标", n.Current).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		})
		ui.Select(selected, options).Disabled(disabled).OnChange(func() {
			value, err := strconv.Atoi(selected.Peek())
			if err == nil {
				onChange(value)
			}
		})
	})
}
func (a *App) renderCultivationMaterials(materials []account.CultivationMaterial, showInventory bool) {
	if len(materials) == 0 {
		ui.Text("官方返回无材料需求。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		return
	}
	for _, m := range materials {
		ui.Row().Key("cultivation-material/"+m.ID).Style(style.Width(style.Fill), style.Gap(12), style.Padding(10, 12), style.Radius(14), style.Background(style.Palette.Background), style.Align(style.Center)).Children(func() {
			a.profileArtwork(m.Icon, m.Name, 34)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				ui.Text(m.Name).Style(style.FontSize(13))
				featureButton("材料 Wiki ›").Style(style.FontSize(11)).OnClick(func() {
					a.openWiki(a.SelectedCode, m.Name)
				})
			})
			ui.Spacer()
			ui.Column().Style(style.Gap(3), style.Align(style.End)).Children(func() {
				ui.Textf("需求 %d", m.Required).Style(style.FontSize(14), style.FontWeight(style.Bold))
				if showInventory {
					label := "库存未返回"
					if m.Owned != nil {
						label = fmt.Sprintf("官方库存 %d", *m.Owned)
					}
					ui.Text(label).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				}
			})
		})
	}
}
func (a *App) renderCultivation(code string) {
	a.selectCultivationRole(code)
	s := a.accountState()
	g := s.game(code)
	v := &g.cultivation
	if v.revision == nil {
		v.revision = ui.NewSignal(0)
	}
	if v.sourceRevision == nil {
		v.sourceRevision = ui.NewSignal(0)
	}
	accountRevision := s.revisionSignal()
	rolesAvailable := g.rolesAvailable()
	busy := func() bool {
		_ = accountRevision.Get()
		_ = v.revision.Get()
		return v.action.busy || s.authBlocked()
	}
	featureHeading("角色养成计划", "官方需求计算 · 计划仅保存在本机，不执行游戏养成")
	ui.Show(func() bool {
		_ = accountRevision.Get()
		return chronicleAccountID(s, code) == ""
	}, func() {
		ui.Text("请先登录米游社并选择角色。")
	})
	ui.Show(func() bool {
		_ = accountRevision.Get()
		return chronicleAccountID(s, code) != "" && !rolesAvailable.Get()
	}, func() {
		featureButton("加载账号角色").Disabled(func() bool {
			_ = g.revisionSignal().Get()
			return busy() || g.action.busy
		}).OnClick(func() { a.loadAccountRoles(code) })
	})
	ui.Show(func() bool {
		_ = accountRevision.Get()
		return chronicleAccountID(s, code) != "" && rolesAvailable.Get()
	}, func() { a.renderCultivationReady(code, s, g, busy) })
}

func (a *App) renderCultivationReady(code string, s *accountUIState, g *accountGameUI, busy func() bool) {
	c := ui.Current()
	a.selectCultivationRole(code)
	v := &g.cultivation
	ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Wrap(true)).Children(func() {
		ui.Select(g.roleSelection(), func() []string {
			labels := make([]string, 0, len(g.roles))
			for _, role := range g.roles {
				labels = append(labels, accountRoleLabel(role))
			}
			return labels
		}).Key("cultivation-role/" + code).Disabled(busy).OnChange(func() {
			g.acceptRoleSelection()
			a.selectCultivationRole(code)
		})
		ui.Spacer()
		featureButton("选择已拥有角色 ›").Disabled(busy).OnClick(func() {
			a.openCharacters(code)
		})
	})
	ui.Dynamic(func() {
		_ = v.sourceRevision.Get()
		if v.source != nil {
			source := v.source
			ui.Column().Style(style.Width(style.Fill), style.Padding(18), style.Gap(12), style.Radius(21), style.Background(style.Palette.Surface)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
					a.profileArtwork(source.Icon, source.Name, 56)
					ui.Text(source.Name).Style(style.FontSize(20), style.FontWeight(style.Bold))
					ui.Spacer()
					featureButton("更新官方等级").Disabled(busy).OnClick(func() {
						a.fetchCultivation(code, source.CharacterID, false)
					})
				})
				resultValid := ui.NewSignal(v.result != nil && v.book != nil)
				invalidate := func() { v.result = nil; resultValid.Set(false); v.changed() }
				a.cultivationLevelPicker("角色等级", source.Level, v.target.Level, busy, func(value int) {
					v.target.Level = value
					invalidate()
				})
				if source.Equipment != nil {
					a.cultivationLevelPicker(source.Equipment.Name, *source.Equipment, v.target.Equipment, busy, func(value int) {
						v.target.Equipment = value
						invalidate()
					})
				}
				for _, n := range source.Skills {
					a.cultivationLevelPicker(n.Name, n, v.target.Skills[n.ID], busy, func(value int) {
						v.target.Skills[n.ID] = value
						invalidate()
					})
				}
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10)).Children(func() {
					featureButton("计算材料需求").Disabled(busy).OnClick(func() {
						a.fetchCultivation(code, source.CharacterID, true)
					})
					featureButton("保存计划").Disabled(func() bool { return busy() || !resultValid.Get() }).OnClick(func() {
						a.saveCultivation(code)
					})
				})
				ui.Text("等级读取于 "+time.Unix(source.Queried, 0).Local().Format("01-02 15:04")+" · 官方同步可能延迟").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			})
		}
	})
	ui.Dynamic(func() {
		_ = v.revision.Get()
		if v.result != nil {
			ui.Column().Style(style.Width(style.Fill), style.Padding(18), style.Gap(12), style.Radius(21), style.Background(style.Palette.Surface)).Children(func() {
				ui.Text("本次计算 · "+v.result.Source.Name).Style(style.FontSize(17), style.FontWeight(style.Bold))
				a.renderCultivationMaterials(v.result.Materials, code == "hkrpg")
				if code == "hkrpg" {
					ui.Text("库存仅覆盖本次计算涉及材料，更新时间未知；缺失不当作 0。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				} else {
					ui.Text("仅显示需求；不从可合成量、缺口或需求反推背包库存。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				}
			})
		}
		ui.Text("已保存计划").Style(style.FontSize(18), style.FontWeight(style.Bold))
		if v.book != nil && len(v.book.Plans) > 0 {
			for _, p := range v.book.Plans {
				ui.Row().Key("saved-plan/"+p.Source.CharacterID).Style(style.Width(style.Fill), style.Gap(12), style.Padding(14), style.Radius(16), style.Background(style.Palette.Surface), style.Align(style.Center)).Children(func() {
					a.profileArtwork(p.Source.Icon, p.Source.Name, 40)
					ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
						ui.Text(p.Source.Name).Style(style.FontSize(14), style.FontWeight(style.Bold))
						ui.Textf("角色 Lv.%d → %d · 计算于 %s", p.Source.Level.Current, p.Target.Level, time.Unix(p.Calculated, 0).Local().Format("01-02 15:04")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					})
					featureButton("查看计划").Disabled(busy).OnClick(func() {
						copy := p
						v.source = &copy.Source
						v.target = cloneCultivationTarget(copy.Target)
						v.result = &copy
						v.sourceChanged()
					})
				})
			}
			materials, err := account.AggregateCultivation(v.book.Plans)
			if err == nil {
				ui.Column().Style(style.Width(style.Fill), style.Padding(18), style.Gap(12), style.Radius(21), style.Background(style.Palette.Surface)).Children(func() {
					ui.Text("全部计划 · 材料需求汇总").Style(style.FontSize(17), style.FontWeight(style.Bold))
					a.renderCultivationMaterials(materials, false)
					ui.Text("汇总只累加需求，不重复累加同一背包库存；计划不会自动跟随游戏进度扣减。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})
			}
			featureButton("清空本机计划…").Disabled(busy).OnClick(func() {
				v.confirmClear = true
				v.changed()
			})
			if v.confirmClear {
				ui.Text("确认清空该账号角色的全部养成计划？不会操作游戏。")
				ui.Row().Style(style.Gap(10)).Children(func() {
					featureButton("取消").OnClick(func() {
						v.confirmClear = false
						v.changed()
					})
					featureButton("确认清空").Disabled(busy).OnClick(func() {
						book := *v.book
						book.Plans = nil
						if err := a.cultivationStore().Save(&book); err != nil {
							v.message = "清空失败，原计划保留。"
						} else {
							v.book = &book
							v.confirmClear = false
						}
						v.changed()
					})
				})
			}
		} else {
			ui.Text("暂无计划。进入角色信息，点开角色后选择「制定养成计划」。").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
		}
		if v.message != "" {
			ui.Text(v.message).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			featureButton("打开官方养成工具").OnClick(func() {
				u := "https://act.mihoyo.com/ys/event/calculator/index.html"
				if code == "hkrpg" {
					u = "https://act.mihoyo.com/sr/event/cultivation-tool/index.html"
				}
				c.OpenURL(u)
			})
		}
	})
}
