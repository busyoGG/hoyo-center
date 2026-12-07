package desktop

import (
	"fmt"
	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"reflect"
	"time"
)

type diagnosticUI struct {
	game, id, stage, err, message, log string
	loaded, busy, exportPreview        bool
	report                             *launch.Diagnostic
	sessions                           []launch.Session
	scroll                             ui.ScrollState
}

func (a *App) openDiagnostic(code string) {
	a.wikiGame = ""
	a.diagnostic = &diagnosticUI{game: code, stage: "game"}
	a.refreshDiagnostic()
	// One page-scoped worker; no timer-triggered view rebuild if data is unchanged.
	if !a.running {
		return
	}
	v := a.diagnostic
	go func() {
		for {
			time.Sleep(time.Second)
			alive := make(chan bool, 1)
			mygo.RunOnMain(func() {
				ok := a.diagnostic == v
				if ok {
					a.refreshDiagnostic()
				}
				alive <- ok
			})
			if !<-alive {
				return
			}
		}
	}()
}
func (a *App) refreshDiagnostic() {
	v := a.diagnostic
	if v == nil || v.busy {
		return
	}
	s := launchUIs[a]
	if s == nil || s.manager == nil {
		v.err = "启动管理器尚未就绪"
		return
	}
	v.busy = true
	game, id, stage := v.game, v.id, v.stage
	go func() {
		sessions, err := s.manager.Sessions()
		var filtered []launch.Session
		for _, row := range sessions {
			if row.Game == game {
				filtered = append(filtered, row)
			}
		}
		d, e := s.manager.Diagnostics(game, id)
		if err == nil {
			err = e
		}
		log := ""
		if d != nil && err == nil {
			log, e = s.manager.DiagnosticLog(v.game, d.Session.ID, stage)
			if e != nil {
				err = e
			}
		}
		mygo.RunOnMain(func() {
			if a.diagnostic != v {
				return
			}
			v.busy = false
			v.loaded = true
			changed := !reflect.DeepEqual(v.sessions, filtered) || !reflect.DeepEqual(v.report, d) || v.log != log || (err != nil && v.err != err.Error()) || (err == nil && v.err != "")
			if changed && a.Window != nil {
				a.Window.Invalidate()
			}
			v.sessions = filtered
			if err != nil {
				v.err = err.Error()
				return
			}
			v.err = ""
			if !reflect.DeepEqual(v.report, d) || v.log != log {
				v.report = d
				v.log = log
			}
		})
	}()
}
func (a *App) exportDiagnostic() {
	v := a.diagnostic
	if v == nil || v.report == nil {
		return
	}
	d := v.report
	go func() {
		target, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.Window, Title: "导出脱敏诊断包", DefaultPath: "hoyo-diagnostic.zip", Filters: []mygo.FileFilter{{Name: "诊断 ZIP", Extensions: []string{"zip"}}}})
		if err == nil && target != "" {
			var f *os.File
			f, err = os.CreateTemp(filepath.Dir(target), ".hoyo-diagnostic-*")
			if err == nil {
				temp := f.Name()
				err = f.Chmod(0600)
				if err == nil {
					err = d.Export(f)
				}
				ce := f.Close()
				if err == nil {
					err = ce
				}
				if err == nil {
					err = os.Rename(temp, target)
				}
				os.Remove(temp)
			}
		}
		a.Update(func() {
			if a.diagnostic != v {
				return
			}
			if err != nil {
				v.err = "导出失败：" + err.Error()
			} else if target != "" {
				v.message = "已导出脱敏诊断包"
				v.exportPreview = false
			}
		})
	}()
}
func (a *App) renderDiagnostic(c *ui.Context, code string) bool {
	v := a.diagnostic
	if v == nil || v.game != code {
		return false
	}
	desktopScroll(c, &v.scroll).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(24).Gap(14).Children(func() {
			ui.Row(c).FillWidth().Gap(10).Children(func() {
				if ui.Button(c, "‹ 返回详情").Clicked() {
					a.diagnostic = nil
				}
				ui.Text(c, "启动诊断").FontSize(24).Bold()
				ui.Spacer(c)
				if ui.Button(c, "刷新").Disabled(v.busy).Clicked() {
					a.refreshDiagnostic()
				}
			})
			ui.Text(c, "只读检查本地会话 · 不会重跑脚本或启动游戏").FontSize(12).TextColor(c.Theme().TextMuted)
			if v.err != "" {
				ui.Text(c, v.err).Wrap()
			}
			if v.message != "" {
				ui.Text(c, v.message).Wrap()
			}
			ui.Row(c).FillWidth().Gap(8).Wrap().Children(func() {
				if ui.Button(c, "最近一次").Clicked() {
					v.id = ""
					a.refreshDiagnostic()
				}
				for i := len(v.sessions) - 1; i >= 0; i-- {
					row := v.sessions[i]
					label := time.UnixMilli(row.Created).Format("01-02 15:04") + " · " + row.State.Label()
					if ui.Button(c, label).Clicked() {
						v.id = row.ID
						a.refreshDiagnostic()
					}
				}
			})
			d := v.report
			if d == nil {
				ui.Text(c, "暂无可读取的启动会话").Padding(20)
				return
			}
			gachaPanel(c, func() {
				ui.Text(c, d.Session.State.Label()).FontSize(20).Bold()
				ui.Text(c, "方案："+d.Session.ProfileName).Wrap()
				for _, line := range []string{"运行器：" + d.Runner, "工具：" + d.Tool, "Wine：" + d.Wine, "Prefix：" + d.Prefix, "游戏入口：" + d.Executable, "图形 API：" + d.RequestedAPI, "着色器库：" + d.LibraryStatus} {
					ui.Text(c, line).FontSize(13).Wrap()
				}
				ui.Text(c, "参数和环境值默认隐藏；此页不推断实际图形 API 或缓存命中").FontSize(12).TextColor(c.Theme().TextMuted).Wrap()
			})
			gachaPanel(c, func() {
				ui.Text(c, "阶段时间线").FontSize(18).Bold()
				for _, stage := range d.Stages {
					ui.Row(c).FillWidth().Gap(10).Children(func() {
						ui.Text(c, stage.Name).Bold()
						ui.Text(c, stage.Status)
						if stage.Code != nil {
							ui.Text(c, fmt.Sprintf("退出码 %d", *stage.Code))
						}
						if stage.Started > 0 && stage.Ended >= stage.Started {
							ui.Text(c, fmt.Sprintf("%.2f 秒", float64(stage.Ended-stage.Started)/1000))
						}
						ui.Spacer(c)
						if stage.Key != "prepare" && ui.Button(c, "查看日志").Clicked() {
							v.stage = stage.Key
							a.refreshDiagnostic()
						}
					})
					if stage.Advice != "" {
						ui.Text(c, stage.Advice).FontSize(12).Wrap()
					}
				}
			})
			gachaPanel(c, func() {
				ui.Text(c, "阶段日志 · "+v.stage).Bold()
				ui.Text(c, "仅本机查看，每份日志最多读取末尾 64 KiB；可能包含个人信息，不随诊断包导出。").FontSize(12).Wrap()
				body := v.log
				if body == "" {
					body = "暂无本阶段日志"
				}
				ui.Text(c, body).FontSize(12).Wrap()
			})
			gachaPanel(c, func() {
				if ui.Button(c, "预览脱敏导出内容").Clicked() {
					v.exportPreview = !v.exportPreview
				}
				if v.exportPreview {
					summary := d.ExportSummary()
					ui.Text(c, fmt.Sprintf("游戏：%s · 状态：%s · 运行器：%s", summary.Game, summary.State, summary.Runner)).Wrap()
					ui.Text(c, "包含阶段状态/时间/退出码、图形 API 请求类型、只读库配置与否；不含原始日志、账号、环境、路径或脚本。").FontSize(12).Wrap()
					if ui.PrimaryButton(c, "选择位置并导出 ZIP…").Clicked() {
						a.exportDiagnostic()
					}
				}
			})
		})
	})
	return true
}
