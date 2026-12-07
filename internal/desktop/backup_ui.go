package desktop

import (
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/backup"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"sort"
)

type backupUI struct {
	show, busy, exportWarning, confirm bool
	message                            string
	preview                            *backup.Preview
	selected                           map[string]bool
	scroll                             ui.ScrollState
}

var backupLabels = map[string]string{"settings": "应用设置与目录登记", "launch": "启动方案（含脚本）", "reminders": "提醒偏好", "gacha": "抽卡历史", "playtime": "游玩记录", "cultivation": "养成计划"}

func (a *App) renderBackupEntry(c *ui.Context) {
	if ui.Button(c, "备份与恢复 ›").FillWidth().Clicked() {
		if a.backupPage == nil {
			a.backupPage = &backupUI{selected: map[string]bool{}}
		}
		a.wikiGame = ""
		a.backupPage.show = true
	}
}
func (a *App) backupBusyReason() string {
	for _, v := range a.wikiPages {
		if v.busy {
			return "Wiki 正在读取，请等待完成后再恢复"
		}
	}
	if a.broadcasts != nil && a.broadcasts.busy {
		return "前瞻公告正在更新，请等待完成后再恢复"
	}
	if a.hasTasks() {
		return "仍有下载、预热、文件操作或备份任务，请等待完成"
	}
	if a.verificationActive {
		return "请先关闭官方验证窗口"
	}
	if s := launchUIs[a]; s != nil {
		if s.polling {
			return "正在读取启动状态，请 1 秒后重试"
		}
		for _, v := range s.sessions {
			if v != nil && (v.State.Active() || v.State == "unknown") {
				return "有游戏会话运行或状态未知，请先正常退出游戏并确认状态"
			}
		}
		for _, busy := range s.pending {
			if busy {
				return "启动操作尚未完成"
			}
		}
	}
	if s := accountUIs[a]; s != nil {
		if s.loading || s.webUI.action.busy || s.appUI.action.busy {
			return "账号授权操作尚未完成"
		}
		for _, g := range s.games {
			if g.cultivation.action.busy || g.income.action.busy || g.income.verificationBusy || g.action.busy || g.profile.action.busy || g.profile.verificationBusy || g.notes.action.busy || g.notes.verificationBusy || g.chronicle.action.busy || g.chronicle.verificationBusy || g.resources.action.busy {
				return "账号同步尚未完成"
			}
		}
	}
	for _, v := range a.screenshots {
		if v != nil && (v.busy || (v.viewer != nil && v.viewer.busy)) {
			return "截图文件操作尚未完成"
		}
	}
	return ""
}
func (a *App) exportBackup() {
	v := a.backupPage
	if v.busy {
		return
	}
	v.busy = true
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		target, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.Window, Title: "导出配置与个人记录", DefaultPath: "hoyo-center-backup.zip", Filters: []mygo.FileFilter{{Name: "备份 ZIP", Extensions: []string{"zip"}}}})
		if err == nil && target != "" {
			if s := accountUIs[a]; s != nil && s.store != nil {
				err = s.store.WithSnapshotLock(func() error { return backup.Collect(a.Root, target) })
			} else {
				err = backup.Collect(a.Root, target)
			}
		}
		a.Update(func() {
			v.busy = false
			if err != nil {
				v.message = "导出失败：" + err.Error()
			} else if target != "" {
				v.message = "已导出普通本地备份。文件未加密，请勿公开分享。"
				v.exportWarning = false
			}
		})
	}()
}
func (a *App) pickBackup() {
	v := a.backupPage
	if v.busy {
		return
	}
	v.busy = true
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.Window, Title: "预览备份", Filters: []mygo.FileFilter{{Name: "备份 ZIP", Extensions: []string{"zip"}}}})
		var p *backup.Preview
		if err == nil && len(paths) > 0 {
			p, err = backup.Inspect(a.Root, paths[0])
		}
		a.Update(func() {
			v.busy = false
			if err != nil {
				v.message = "预览失败：" + err.Error()
				return
			}
			if p == nil {
				return
			}
			if v.preview != nil {
				v.preview.Close()
			}
			v.preview = p
			v.selected = map[string]bool{}
			for _, entry := range p.Manifest.Entries {
				v.selected[entry.Category] = p.Conflicts[entry.Category] == 0
			}
			v.message = "已校验备份，正式数据尚未改变"
			v.confirm = false
		})
	}()
}
func (a *App) restoreBackup() {
	v := a.backupPage
	if v == nil || v.preview == nil || v.busy {
		return
	}
	if reason := a.backupBusyReason(); reason != "" {
		v.message = reason
		return
	}
	if err := a.MaintenanceLease.Exclusive(); err != nil {
		v.message = err.Error()
		return
	}
	a.maintenance = true
	v.busy = true
	selected := map[string]bool{}
	for k, b := range v.selected {
		selected[k] = b
	}
	p := v.preview
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		err := backup.Apply(a.Root, p, selected)
		a.Update(func() {
			a.MaintenanceLease.Shared()
			a.maintenance = false
			v.busy = false
			if err != nil {
				v.message = "恢复失败：" + err.Error()
				return
			}
			p.Close()
			v.preview = nil
			a.restartRequired = true
		})
	}()
}
func (a *App) renderBackup(c *ui.Context) bool {
	v := a.backupPage
	if v == nil || !v.show {
		return false
	}
	ui.Column(c).Fill().Padding(24).Gap(14).Children(func() {
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			if ui.Button(c, "‹ 返回详情").Disabled(v.busy).Clicked() {
				v.show = false
			}
			ui.Text(c, "备份与恢复").FontSize(24).Bold()
		})
		desktopScroll(c, &v.scroll).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(14).Children(func() {
				ui.Text(c, "配置与个人记录 · 本地 ZIP · 不包含登录凭据和游戏文件").FontSize(12).Wrap()
				if v.message != "" {
					ui.Text(c, v.message).Wrap()
				}
				gachaPanel(c, func() {
					ui.Text(c, "创建备份").FontSize(20).Bold()
					ui.Text(c, "包含启动方案、设置、抽卡和游玩历史、截图目录、养成计划。不包含截图原图、大型着色器库、Prefix 或账号凭据。").Wrap()
					if ui.Button(c, "导出备份…").Disabled(v.busy).Clicked() {
						v.exportWarning = true
					}
					if v.exportWarning {
						ui.Text(c, "注意：备份未加密，可能含自定义环境变量、脚本和个人记录；不要公开分享。").Wrap()
						if ui.PrimaryButton(c, "我已知晓，选择导出位置…").Disabled(v.busy).Clicked() {
							a.exportBackup()
						}
					}
				})
				gachaPanel(c, func() {
					ui.Text(c, "从备份恢复").FontSize(20).Bold()
					ui.Text(c, "先检查文件和差异，再选择分类。恢复前需退出游戏并等待所有任务完成；不会自动结束进程。").Wrap()
					if ui.Button(c, "选择备份并预览…").Disabled(v.busy).Clicked() {
						a.pickBackup()
					}
					if v.preview != nil {
						p := v.preview
						counts := map[string]int{}
						for _, e := range p.Manifest.Entries {
							counts[e.Category]++
						}
						keys := []string{}
						for k := range counts {
							keys = append(keys, k)
						}
						sort.Strings(keys)
						for _, k := range keys {
							selected := v.selected[k]
							ui.Checkbox(c, &selected, fmt.Sprintf("%s · %d 文件 · %d 个冲突", backupLabels[k], counts[k], p.Conflicts[k]))
							v.selected[k] = selected
						}
						ui.Text(c, "已有冲突的分类默认不选；勾选表示替换该备份包含的同名文件，未选分类不变。").FontSize(12).Wrap()
						for _, missing := range p.MissingPaths {
							ui.Text(c, "路径待重新定位："+missing).FontSize(12).Wrap()
						}
						if ui.Button(c, "继续恢复…").Disabled(v.busy).Clicked() {
							v.confirm = true
						}
						if v.confirm {
							ui.Text(c, "确认替换所选类别？启动脚本可能变化，但此操作不执行脚本。失败将回滚；成功后必须重启应用。").Wrap()
							ui.Row(c).Gap(10).Children(func() {
								if ui.Button(c, "取消").Clicked() {
									v.confirm = false
								}
								if ui.PrimaryButton(c, "确认恢复").Disabled(v.busy).Clicked() {
									a.restoreBackup()
								}
							})
						}
					}
				})
			})
		})
	})
	return true
}
