package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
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
func zzzRarityTone(rank string, dark bool) ui.Color {
	if dark {
		switch rank {
		case "4":
			return ui.Hex("#EABD73")
		case "3":
			return ui.Hex("#B6A0F6")
		default:
			return ui.Hex("#80B8D3")
		}
	}
	switch rank {
	case "4":
		return ui.Hex("#A97026")
	case "3":
		return ui.Hex("#8063BC")
	default:
		return ui.Hex("#44839F")
	}
}

func (a *App) renderZZZPulls(c *ui.Context, g *accountGameUI) {
	s := a.accountState()
	theme := c.Theme()
	_, hasRole := g.role()
	accent := ui.Hex("#208E7C")
	if theme.Dark {
		accent = ui.Hex("#79E2CF")
	}
	ui.Row(c).FillWidth().Gap(8).Children(func() {
		ui.Spacer(c)
		labels := []string{}
		for _, r := range g.roles {
			labels = append(labels, accountRoleLabel(r))
		}
		if len(labels) > 0 && ui.Select(c.Key("account-role-nap-pulls"), &g.selected, labels).Disabled(g.action.busy).Changed() {
			a.loadAccountSnapshot("nap")
		}
		if ui.Button(c, "刷新角色").Padding(8, 12).Radius(12).Disabled(g.action.busy || s.authBlocked()).Clicked() {
			a.loadAccountRoles("nap")
		}
	})
	rows := g.snapshot.IndividualPulls()
	// One visual header groups title, primary action, and interchange actions.
	ui.Column(c).FillWidth().Gap(16).Padding(22).Radius(24).Background(accent.Alpha(.07)).Border(1, accent.Alpha(.15)).Children(func() {
		ui.Row(c).FillWidth().Gap(16).Children(func() {
			ui.Column(c).Grow(1).Gap(6).Children(func() {
				ui.Text(c, "调频档案").FontSize(11).TextColor(accent)
				ui.Text(c, "逐抽记录").FontSize(26).Bold()
				subtitle := "逐抽历史 · 已保存到本机"
				if g.snapshot != nil && g.snapshot.PullsUpdated != 0 {
					subtitle = "更新于 " + time.Unix(g.snapshot.PullsUpdated, 0).Local().Format("2006.01.02 15:04")
				}
				ui.Text(c, subtitle).FontSize(12).TextColor(theme.TextMuted)
			})
			gachaBadge(c, "本地档案", accent)
		})
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			if ui.Button(c, "导入 UIGF…").Padding(8, 14).Radius(12).Disabled(g.action.busy || !hasRole).Clicked() {
				a.chooseUIGF("nap")
			}
			if ui.Button(c, "导出 UIGF…").Padding(8, 14).Radius(12).Disabled(g.action.busy || len(rows) == 0).Clicked() {
				a.exportUIGF("nap")
			}
			ui.Spacer(c)
			if ui.Button(c, "格式说明 ↗").FontSize(11).Padding(6, 8).TextColor(theme.TextMuted).Clicked() {
				c.OpenURL("https://uigf.org/zh/standards/uigf.html")
			}
		})
		ui.Text(c, "更早的记录可从旧 UIGF 文件导入；同步仅获取官方可查询的历史。").FontSize(12).TextColor(theme.TextMuted)
	})
	if g.message != "" {
		ui.Text(c, g.message).FontSize(12).TextColor(accent)
	}
	if s.session == nil {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, "同步需要 App 授权；已有文件仍可导入／导出。").FontSize(12).TextColor(theme.TextMuted)
			if ui.Button(c, "授权逐抽访问…").Disabled(s.authBlocked()).Clicked() {
				s.appUI.consent = true
			}
		})
	}
	a.renderUIGFPending(c, "nap", g)
	labels := []string{"全部频道", "独家频道", "音擎频道", "常驻频道", "邦布频道"}
	if g.pullPool == "" {
		g.pullPool = labels[0]
	}
	kinds := map[string]string{"独家频道": "2", "音擎频道": "3", "常驻频道": "1", "邦布频道": "5"}
	filtered := make([]account.Object, 0, len(rows))
	ranks := map[string]int{}
	for _, row := range rows {
		if kind := kinds[g.pullPool]; kind != "" && kind != accountText(row["gacha_type"]) {
			continue
		}
		filtered = append(filtered, row)
		ranks[accountText(row["rank_type"])]++
	}
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		zzzPullMetric(c, "已保存记录", fmt.Sprint(len(filtered)), "全部记录", accent)
		zzzPullMetric(c, "S 级信号", fmt.Sprint(ranks["4"]), "S 级记录", zzzRarityTone("4", theme.Dark))
		zzzPullMetric(c, "A 级信号", fmt.Sprint(ranks["3"]), "A 级记录", zzzRarityTone("3", theme.Dark))
		zzzPullMetric(c, "B 级信号", fmt.Sprint(ranks["2"]), "B 级记录", zzzRarityTone("2", theme.Dark))
	})
	const perPage = 50
	pages := (len(filtered) + perPage - 1) / perPage
	if pages == 0 {
		pages = 1
	}
	if g.pullPage >= pages {
		g.pullPage = pages - 1
	}
	ui.Column(c).FillWidth().Gap(0).Padding(18).Radius(24).Background(theme.Surface).Children(func() {
		ui.Row(c).FillWidth().Gap(12).MarginBottom(14).Children(func() {
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				ui.Text(c, "信号明细").FontSize(18).Bold()
				ui.Text(c, "由新到旧 · 每页 50 条").FontSize(11).TextColor(theme.TextMuted)
			})
			if ui.Select(c.Key("zzz-individual-pool"), &g.pullPool, labels).Changed() {
				g.pullPage = 0
			}
		})
		if len(filtered) == 0 {
			ui.Column(c).FillWidth().Padding(32).Gap(8).Center().Children(func() {
				ui.Text(c, "还没有记录").FontSize(18).Bold()
				ui.Text(c, "返回官方统计同步抽卡记录，或导入已有 UIGF").FontSize(12).TextColor(theme.TextMuted)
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
				ui.Row(c).FillWidth().Margin(8, 0).Children(func() { ui.Text(c, day).FontSize(11).Bold().TextColor(theme.TextMuted) })
				prevDay = day
			}
			a.zzzPullRow(c, g.snapshot, row)
		}
		ui.Divider(c).MarginTop(14)
		ui.Row(c).FillWidth().Gap(8).MarginTop(12).Children(func() {
			ui.Text(c, fmt.Sprintf("共 %d 条记录", len(filtered))).FontSize(12).TextColor(theme.TextMuted)
			ui.Spacer(c)
			if ui.Button(c, "上一页").Padding(7, 12).Radius(10).Disabled(g.pullPage == 0).Clicked() {
				g.pullPage--
			}
			ui.Text(c, fmt.Sprintf("%02d / %02d", g.pullPage+1, pages)).FontSize(12).TextColor(theme.TextMuted)
			if ui.Button(c, "下一页").Padding(7, 12).Radius(10).Disabled(g.pullPage+1 >= pages).Clicked() {
				g.pullPage++
			}
		})
	})
}

func zzzPullMetric(c *ui.Context, label, value, hint string, tone ui.Color) {
	ui.Column(c).Grow(1).Basis(0).MinWidth(0).Padding(16, 18).Gap(8).Radius(20).Background(c.Theme().Surface).Children(func() {
		ui.Row(c).Gap(6).Children(func() {
			ui.Box(c).Size(5, 5).Radius(3).Background(tone)
			ui.Text(c, label).FontSize(12).TextColor(c.Theme().TextMuted)
		})
		ui.Text(c, value).FontSize(30).Bold().TextColor(tone)
		ui.Text(c, hint).FontSize(10).TextColor(c.Theme().TextMuted)
	})
}

// Only use official item metadata for portraits; absent art gets a rarity tile.
func (a *App) zzzPullRow(c *ui.Context, snap *account.Snapshot, row account.Object) {
	rank := accountText(row["rank_type"])
	tone := zzzRarityTone(rank, c.Theme().Dark)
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
	ui.Row(c).Key("draw-"+accountText(row["id"])).FillWidth().Gap(14).Padding(10, 12).MarginBottom(6).Radius(16).Background(tone.Alpha(.045)).Children(func() {
		ui.Box(c).Size(46, 46).Shrink(0).Radius(13).Clip().Background(tone.Alpha(.12)).Children(func() {
			if img := a.gachaIcon(icon); img != nil {
				ui.Image(c, img).Fill().Fit(ui.Cover)
			} else {
				ui.Box(c).Fill().Center().Children(func() { ui.Text(c, badge).FontSize(24).Bold().TextColor(tone) })
			}
		})
		ui.Column(c).Grow(1).Gap(6).Children(func() {
			name := accountText(row["name"])
			if name == "—" {
				name = "物品 " + accountText(row["item_id"])
			}
			ui.Row(c).Gap(8).Children(func() { ui.Text(c, name).FontSize(14).Bold(); gachaBadge(c, badge+" 级", tone) })
			channel := map[string]string{"2": "独家频道", "3": "音擎频道", "1": "常驻频道", "5": "邦布频道"}[accountText(row["gacha_type"])]
			ui.Text(c, channel+" · "+accountText(row["item_type"])).FontSize(11).TextColor(c.Theme().TextMuted)
		})
		date := accountText(row["time"])
		if len(date) > 10 {
			date = date[11:]
		}
		ui.Text(c, date).FontSize(12).TextColor(c.Theme().TextMuted)
	})
}
