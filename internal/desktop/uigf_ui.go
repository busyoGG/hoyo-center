package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/busyoGG/hoyo-center/internal/account"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type uigfPending struct {
	data  []byte
	count int
	role  account.Role
}

func (a *App) renderUIGF(c *ui.Context, code string, g *accountGameUI) {
	_, hasRole := g.role()
	ui.Row(c).Gap(8).Wrap().Children(func() {
		if ui.Button(c, "导入 UIGF…").Disabled(g.action.busy || !hasRole).Clicked() {
			a.chooseUIGF(code)
		}
		if ui.Button(c, "导出 UIGF…").Disabled(g.action.busy || g.snapshot == nil || len(g.snapshot.IndividualPulls()) == 0).Clicked() {
			a.exportUIGF(code)
		}
		if ui.Button(c, "UIGF 格式").FontSize(11).TextColor(c.Theme().TextMuted).Clicked() {
			go mygo.Shell.OpenExternal("https://uigf.org/zh/standards/uigf.html")
		}
	})
	a.renderUIGFPending(c, code, g)
}

func (a *App) renderUIGFPending(c *ui.Context, code string, g *accountGameUI) {
	if pending := g.uigf; pending != nil {
		ui.Column(c).Gap(8).Padding(12).Radius(14).Background(c.Theme().Surface).Children(func() {
			ui.Text(c, fmt.Sprintf("将合并 UID %s 的 %d 条逐抽记录；重复 ID 不叠加，其他账号不导入。", pending.role.GameUID, pending.count)).FontSize(13)
			ui.Row(c).Gap(8).Children(func() {
				if ui.Button(c, "确认合并记录").Disabled(g.action.busy).Clicked() {
					a.importUIGF(code)
				}
				if ui.Button(c, "取消导入").Disabled(g.action.busy).Clicked() {
					g.uigf = nil
				}
			})
		})
	}
}

func uigfError(err error) string {
	switch {
	case errors.Is(err, account.ErrRoleMismatch):
		return "文件中没有当前角色的记录，或记录 UID 不一致；未导入。"
	case errors.Is(err, account.ErrUIGF):
		return "UIGF 文件格式不支持或记录字段无效；当前支持简体中文 v4.0～v4.2，以及原神 v2.2～v3.0。"
	case errors.Is(err, account.ErrNoPulls):
		return "没有可导出的逐抽记录；官方汇总与五星节点不能转换为 UIGF。"
	default:
		return "无法读写记录文件，请检查文件和目录权限；原记录保留。"
	}
}

func (a *App) chooseUIGF(code string) {
	s := a.accountState()
	g := s.game(code)
	r, ok := g.role()
	if !ok || g.action.busy {
		return
	}
	aid := s.accountID()
	ctx, generation := g.action.begin(a.accountContext())
	parent := a.Window
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: "导入 UIGF 记录", Filters: []mygo.FileFilter{{Name: "UIGF JSON", Extensions: []string{"json"}}}})
		var data []byte
		var parsed *account.Snapshot
		if err == nil && len(paths) > 0 {
			data, err = os.ReadFile(paths[0])
			if err == nil {
				parsed, err = account.ParseUIGF(data, aid, r)
			}
		}
		a.Update(func() {
			if !g.action.accepts(generation) || ctx.Err() != nil {
				return
			}
			g.action.stop()
			if err != nil {
				g.message = uigfError(err)
				return
			}
			if parsed != nil {
				g.uigf = &uigfPending{data: data, count: len(parsed.IndividualPulls()), role: r}
				g.message = "已读取文件 · 确认后合并到本机"
			}
		})
	}()
}
func (a *App) importUIGF(code string) {
	s := a.accountState()
	g := s.game(code)
	pending := g.uigf
	if pending == nil || g.action.busy {
		return
	}
	aid, store := s.accountID(), s.store
	_, generation := g.action.begin(a.accountContext())
	go func() {
		snap, _, err := store.ImportUIGF(pending.data, aid, pending.role)
		a.Update(func() {
			if !g.action.accepts(generation) {
				return
			}
			g.action.stop()
			if err != nil {
				g.message = uigfError(err)
				return
			}
			g.uigf = nil
			g.snapshot = snap
			g.message = "导入完成 · 已合并保存，重复记录不叠加"
		})
	}()
}

func (a *App) exportUIGF(code string) {
	s := a.accountState()
	g := s.game(code)
	if g.snapshot == nil || g.action.busy {
		return
	}
	snap := g.snapshot
	ctx, generation := g.action.begin(a.accountContext())
	parent := a.Window
	go func() {
		data, err := snap.ExportUIGF()
		path := ""
		if err == nil {
			path, err = mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: parent, Title: "导出 UIGF v4.2", DefaultPath: fmt.Sprintf("hoyo-center-%s-%s-%s.json", code, snap.Role.GameUID, time.Now().Format("20060102")), Filters: []mygo.FileFilter{{Name: "UIGF JSON", Extensions: []string{"json"}}}})
		}
		if err == nil && path != "" {
			if !strings.HasSuffix(strings.ToLower(path), ".json") {
				path += ".json"
			}
			err = writeUIGF(path, data)
		}
		a.Update(func() {
			if !g.action.accepts(generation) || ctx.Err() != nil {
				return
			}
			g.action.stop()
			if err != nil {
				g.message = uigfError(err)
				return
			}
			if path != "" {
				g.message = fmt.Sprintf("已导出 %d 条逐抽记录 · 不含账号凭据", len(snap.IndividualPulls()))
			}
		})
	}()
}
func writeUIGF(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".uigf-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Imported full draws remain distinct from official aggregate/5-star records.
func (a *App) renderImportedPulls(c *ui.Context, g *accountGameUI, code string) {
	rows := g.snapshot.IndividualPulls()
	if len(rows) == 0 {
		return
	}
	ui.Divider(c)
	ui.Text(c, fmt.Sprintf("导入的逐抽记录 · %d 抽", len(rows))).FontSize(18).Bold()
	labels := map[string]map[string]string{
		"hkrpg": {"11": "限定角色", "12": "限定光锥", "1": "常驻", "2": "新手", "21": "联动角色", "22": "联动光锥"},
		"nap":   {"2": "独家频道", "3": "音擎频道", "1": "常驻频道", "5": "邦布频道"},
	}
	for _, p := range g.snapshot.ImportedPools {
		label := labels[code][p.Type]
		if label == "" {
			label = "卡池 " + p.Type
		}
		records := p.Records
		if code == "nap" {
			records = make([]account.Object, len(p.Records))
			for i, row := range p.Records {
				copy := account.Object{}
				for k, v := range row {
					copy[k] = v
				}
				if accountText(row["rank_type"]) == "4" {
					copy["rank_type"] = "5"
				} else {
					copy["rank_type"] = "3"
				}
				records[i] = copy
			}
		}
		stat := summarizeGenshin(records)
		ui.Text(c, fmt.Sprintf("%s · %d 抽 · 高稀有 %d", label, stat.total, stat.five)).Bold().MarginTop(8)
		max := 90
		if code == "nap" || p.Type == "12" || p.Type == "22" {
			max = 80
		}
		for i := len(stat.fiveRows) - 1; i >= 0; i-- {
			row := stat.fiveRows[i]
			a.gachaRecord(c, row, row, "count", max, code)
			if row["interval_complete"] == false {
				ui.Text(c, "起始记录 · 至少 "+accountText(row["count"])+" 抽").FontSize(11).TextColor(c.Theme().TextMuted)
			}
		}
	}
}
