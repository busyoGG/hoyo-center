package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Both sources share one user action. Each successful source is preserved even
// if the other is unavailable; the result never claims full success on failure.
func syncZZZRecords(ctx context.Context, client accountClient, web *account.Credential, session *account.Session, role account.Role, store *account.SnapshotStore, progress func(int)) (*account.Snapshot, string) {
	var snap *account.Snapshot
	var notes []string
	if web == nil {
		notes = append(notes, "官方统计未同步：需要网页登录")
	} else {
		next, err := client.SyncZZZ(ctx, web, role, store)
		if err != nil {
			notes = append(notes, "官方统计未同步："+accountError(err))
		} else {
			snap = next
			notes = append(notes, "官方统计已同步")
		}
	}
	if ctx.Err() != nil {
		return snap, strings.Join(notes, "；") + "；逐抽同步已取消"
	}
	if session == nil {
		notes = append(notes, "逐抽未同步：需要 App 授权，授权后再点同步抽卡记录")
	} else {
		next, err := client.SyncZZZPulls(ctx, session, role, store, progress)
		if err != nil {
			notes = append(notes, "逐抽未同步："+accountError(err))
		} else {
			snap = next
			notes = append(notes, fmt.Sprintf("逐抽已同步，本机共 %d 抽", len(next.IndividualPulls())))
		}
	}
	return snap, strings.Join(notes, "；")
}

// Rarity colors describe item quality, never UP status or pity.
func zzzRarityTone(rank string, _ bool) style.Color {
	light, dark := style.Hex("#44839F"), style.Hex("#80B8D3")
	switch rank {
	case "4":
		light, dark = style.Hex("#A97026"), style.Hex("#EABD73")
	case "3":
		light, dark = style.Hex("#8063BC"), style.Hex("#B6A0F6")
	}
	return style.LightDark(light, dark)
}

func (a *App) renderZZZPulls(g *accountGameUI) {
	c := ui.Current()
	s := a.accountState()
	revision := g.revisionSignal()
	accountRevision := s.revisionSignal()
	accent := style.LightDark(style.Hex("#208E7C"), style.Hex("#79E2CF"))
	ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		ui.Spacer()
		if len(g.roles) > 0 {
			ui.Select(g.roleSelection(), func() []string {
				labels := make([]string, 0, len(g.roles))
				for _, role := range g.roles {
					labels = append(labels, accountRoleLabel(role))
				}
				return labels
			}).Key("account-role-nap-pulls").Disabled(func() bool { _ = revision.Get(); return g.action.busy }).OnChange(func() {
				g.acceptRoleSelection()
				a.loadAccountSnapshot("nap")
			})
		}
		ui.Button("刷新角色").Style(style.Padding(8, 12), style.Radius(12)).Disabled(func() bool {
			_ = revision.Get()
			_ = accountRevision.Get()
			return g.action.busy || s.authBlocked()
		}).OnClick(func() {
			a.loadAccountRoles("nap")
		})
	})
	rowsSignal := func() []account.Object { _ = revision.Get(); return g.snapshot.IndividualPulls() }
	// One visual header groups title, primary action, and interchange actions.
	ui.Column().Style(style.Width(style.Fill), style.Gap(16), style.Padding(22), style.Radius(24), style.Background(accent.Alpha(.07)), style.BorderWidth(1), style.BorderColor(accent.Alpha(.15))).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Gap(6)).Children(func() {
				ui.Text("调频档案").Style(style.FontSize(11), style.TextColor(accent))
				ui.Text("逐抽记录").Style(style.FontSize(26), style.FontWeight(style.Bold))
				subtitle := "逐抽历史 · 已保存到本机"
				if g.snapshot != nil && g.snapshot.PullsUpdated != 0 {
					subtitle = "更新于 " + time.Unix(g.snapshot.PullsUpdated, 0).Local().Format("2006.01.02 15:04")
				}
				ui.Text(subtitle).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			gachaBadge("本地档案", accent)
		})
		ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			ui.Button("导入 UIGF…").Style(style.Padding(8, 14), style.Radius(12)).Disabled(func() bool {
				_ = revision.Get()
				_ = accountRevision.Get()
				_, hasRole := g.role()
				return g.action.busy || !hasRole
			}).OnClick(func() {
				a.chooseUIGF("nap")
			})
			ui.Button("导出 UIGF…").Style(style.Padding(8, 14), style.Radius(12)).Disabled(func() bool {
				_ = revision.Get()
				return g.action.busy || len(rowsSignal()) == 0
			}).OnClick(func() {
				a.exportUIGF("nap")
			})
			ui.Spacer()
			ui.Button("格式说明 ↗").Style(style.FontSize(11), style.Padding(6, 8), style.TextColor(style.Palette.TextMuted)).OnClick(func() {
				c.OpenURL("https://uigf.org/zh/standards/uigf.html")
			})
		})
		ui.Text("更早的记录可从旧 UIGF 文件导入；同步仅获取官方可查询的历史。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	})
	ui.Show(func() bool { _ = revision.Get(); return g.message != "" }, func() {
		ui.Text(func() string { _ = revision.Get(); return g.message }).Style(style.FontSize(12), style.TextColor(accent))
	})
	ui.Show(func() bool { _ = accountRevision.Get(); return s.session == nil }, func() {
		ui.Row().Style(style.Gap(8)).Children(func() {
			ui.Text("同步需要 App 授权；已有文件仍可导入／导出。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			ui.Button("授权逐抽访问…").Disabled(func() bool { _ = accountRevision.Get(); return s.authBlocked() }).OnClick(func() {
				s.appUI.consent = true
				s.appUI.consentSignal.Set(true)
			})
		})
	})
	a.renderUIGFPending("nap", g)
	labels := []string{"全部频道", "独家频道", "音擎频道", "常驻频道", "邦布频道"}
	if g.pullPool == "" {
		g.pullPool = labels[0]
	}
	pool := ui.NewSignal(g.pullPool)
	page := ui.NewSignal(g.pullPage)
	ui.Dynamic(func() {
		_ = revision.Get()
		_ = pool.Get()
		_ = page.Get()
		kinds := map[string]string{"独家频道": "2", "音擎频道": "3", "常驻频道": "1", "邦布频道": "5"}
		rows := rowsSignal()
		filtered := make([]account.Object, 0, len(rows))
		ranks := map[string]int{}
		for _, row := range rows {
			if kind := kinds[g.pullPool]; kind != "" && kind != accountText(row["gacha_type"]) {
				continue
			}
			filtered = append(filtered, row)
			ranks[accountText(row["rank_type"])]++
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
			zzzPullMetric("已保存记录", fmt.Sprint(len(filtered)), "全部记录", accent)
			zzzPullMetric("S 级信号", fmt.Sprint(ranks["4"]), "S 级记录", zzzRarityTone("4", false))
			zzzPullMetric("A 级信号", fmt.Sprint(ranks["3"]), "A 级记录", zzzRarityTone("3", false))
			zzzPullMetric("B 级信号", fmt.Sprint(ranks["2"]), "B 级记录", zzzRarityTone("2", false))
		})
		const perPage = 50
		pages := (len(filtered) + perPage - 1) / perPage
		if pages == 0 {
			pages = 1
		}
		if g.pullPage >= pages {
			g.pullPage = pages - 1
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(0), style.Padding(18), style.Radius(24), style.Background(style.Palette.Surface)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Margin(0, 0, 14, 0)).Children(func() {
				ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
					ui.Text("信号明细").Style(style.FontSize(18), style.FontWeight(style.Bold))
					ui.Text("由新到旧 · 每页 50 条").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				})
				ui.Select(pool, labels).Key("zzz-individual-pool").OnChange(func() { g.pullPool = pool.Peek(); g.pullPage = 0; page.Set(0) })
			})
			if len(filtered) == 0 {
				ui.Column().Style(style.Width(style.Fill), style.Padding(32), style.Gap(8), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Text("还没有记录").Style(style.FontSize(18), style.FontWeight(style.Bold))
					ui.Text("返回官方统计同步抽卡记录，或导入已有 UIGF").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
			}
			prevDay := ""
			for i := g.pullPage * perPage; i < len(filtered) && i < (g.pullPage+1)*perPage; i++ {
				row := filtered[len(filtered)-1-i]
				date := accountText(row["time"])
				day := date
				if len(date) >= 10 {
					day = date[:10]
				}
				if day != prevDay {
					ui.Row().Style(style.Width(style.Fill), style.Margin(8, 0)).Children(func() {
						ui.Text(day).Style(style.FontSize(11), style.FontWeight(style.Bold), style.TextColor(style.Palette.TextMuted))
					})
					prevDay = day
				}
				a.zzzPullRow(g.snapshot, row)
			}
			ui.Divider().Style(style.Margin(14, 0, 0, 0))
			ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Margin(12, 0, 0, 0)).Children(func() {
				ui.Textf("共 %d 条记录", len(filtered)).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.Spacer()
				ui.Button("上一页").Style(style.Padding(7, 12), style.Radius(10)).Disabled(func() bool { _ = page.Get(); return page.Peek() == 0 }).OnClick(func() {
					g.pullPage--
					page.Set(g.pullPage)
				})
				ui.Textf("%02d / %02d", g.pullPage+1, pages).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.Button("下一页").Style(style.Padding(7, 12), style.Radius(10)).Disabled(func() bool { _ = page.Get(); return page.Peek()+1 >= pages }).OnClick(func() {
					g.pullPage++
					page.Set(g.pullPage)
				})
			})
		})
	})
}

func zzzPullMetric(label, value, hint string, tone style.Color) {
	ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(16, 18), style.Gap(8), style.Radius(20), style.Background(style.Palette.Surface)).Children(func() {
		ui.Row().Style(style.Gap(6)).Children(func() {
			ui.Box().Style(style.Width(5), style.Height(5), style.Radius(3), style.Background(tone))
			ui.Text(label).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
		})
		ui.Text(value).Style(style.FontSize(30), style.FontWeight(style.Bold), style.TextColor(tone))
		ui.Text(hint).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
	})
}

// Only use official item metadata for portraits; absent art gets a rarity tile.
func (a *App) zzzPullRow(snap *account.Snapshot, row account.Object) {
	rank := accountText(row["rank_type"])
	tone := zzzRarityTone(rank, false)
	badge := map[string]string{"4": "S", "3": "A", "2": "B"}[rank]
	if badge == "" {
		badge = "?"
	}
	item := row
	if snap != nil {
		for _, pool := range snap.Pools {
			for _, candidate := range accountObjects(pool["cur_item_list"]) {
				if accountText(candidate["item_id"]) == accountText(row["item_id"]) {
					item = candidate
					break
				}
			}
		}
	}
	icon := gachaIconURL(item)
	ui.Row().Key("draw-"+accountText(row["id"])).Style(style.Width(style.Fill), style.Gap(14), style.Padding(10, 12), style.Margin(0, 0, 6, 0), style.Radius(16), style.Background(tone.Alpha(.045))).Children(func() {
		ui.Box().Style(style.Width(46), style.Height(46), style.NoShrink(true), style.Radius(13), style.Overflow(style.Clip), style.Background(tone.Alpha(.12))).Children(func() {
			if img := a.gachaIcon(icon); img != nil {
				ui.Image(img).Fit(ui.Cover).Style(style.Width(style.Fill), style.Height(style.Fill))
			} else {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					ui.Text(badge).Style(style.FontSize(24), style.FontWeight(style.Bold), style.TextColor(tone))
				})
			}
		})
		ui.Column().Style(style.Grow(1), style.Gap(6)).Children(func() {
			name := accountText(row["name"])
			if name == "—" {
				name = "物品 " + accountText(row["item_id"])
			}
			ui.Row().Style(style.Gap(8)).Children(func() {
				ui.Text(name).Style(style.FontSize(14), style.FontWeight(style.Bold))
				gachaBadge(badge+" 级", tone)
			})
			channel := map[string]string{"2": "独家频道", "3": "音擎频道", "1": "常驻频道", "5": "邦布频道"}[accountText(row["gacha_type"])]
			ui.Text(channel+" · "+accountText(row["item_type"])).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		})
		date := accountText(row["time"])
		if len(date) > 10 {
			date = date[11:]
		}
		ui.Text(date).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	})
}
