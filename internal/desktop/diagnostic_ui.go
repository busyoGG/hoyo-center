package desktop

import (
	"github.com/busyoGG/hoyo-center/internal/launch"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"math"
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
	scroll                             *ui.ScrollState
	launchLogSignal                    *ui.Signal[string]
	launchLogFollow                    *ui.Signal[bool]
	launchLogScroll                    *ui.ScrollState
	revision                           *ui.Signal[int]
	sessionRevision                    *ui.Signal[int]
	reportRevision                     *ui.Signal[int]
	logRevision                        *ui.Signal[int]
	busySignal                         *ui.Signal[bool]
}

func (a *App) openDiagnostic(code string) {
	a.wikiGame = ""
	a.diagnostic = &diagnosticUI{game: code, stage: "game", launchLogSignal: ui.NewSignal(""), launchLogFollow: ui.NewSignal(true), launchLogScroll: ui.NewScrollState(), revision: ui.NewSignal(0), sessionRevision: ui.NewSignal(0), reportRevision: ui.NewSignal(0), logRevision: ui.NewSignal(0), busySignal: ui.NewSignal(false)}
	a.routeChanged()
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
		v.changed()
		return
	}
	v.busy = true
	v.busySignal.Set(true)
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
		launchLog, logErr := s.manager.Logs(game)
		if logErr != nil {
			launchLog = "暂时无法读取启动日志，正在重试。\n" + logErr.Error()
		} else if launchLog == "" {
			launchLog = "尚无启动日志"
		}
		launchLog = launchLogTail(launchLog)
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
			v.busySignal.Set(false)
			v.loaded = true
			if !reflect.DeepEqual(v.sessions, filtered) {
				v.sessions = filtered
				v.sessionRevision.Set(v.sessionRevision.Peek() + 1)
			}
			if v.launchLogSignal.Peek() != launchLog {
				v.launchLogSignal.Set(launchLog)
				if v.launchLogFollow.Peek() {
					v.launchLogScroll.ScrollTo(0, math.MaxFloat32)
				}
			}
			if err != nil {
				if v.err != err.Error() {
					v.err = err.Error()
					v.changed()
				}
				return
			}
			if v.err != "" {
				v.err = ""
				v.changed()
			}
			if !reflect.DeepEqual(v.report, d) {
				v.report = d
				v.reportRevision.Set(v.reportRevision.Peek() + 1)
			}
			if v.log != log {
				v.log = log
				v.logRevision.Set(v.logRevision.Peek() + 1)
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
			v.changed()
		})
	}()
}
func (a *App) renderDiagnostic(code string) bool {
	v := a.diagnostic
	if v == nil || v.game != code {
		return false
	}
	if v.launchLogSignal == nil {
		v.launchLogSignal = ui.NewSignal("")
		v.launchLogFollow = ui.NewSignal(true)
		v.launchLogScroll = ui.NewScrollState()
	}
	if v.revision == nil {
		v.revision = ui.NewSignal(0)
		v.busySignal = ui.NewSignal(v.busy)
		v.sessionRevision = ui.NewSignal(0)
		v.reportRevision = ui.NewSignal(0)
		v.logRevision = ui.NewSignal(0)
	}
	desktopScroll(&v.scroll).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(24), style.Gap(14)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
				ui.Button("‹ 返回详情").OnClick(func() {
					a.diagnostic = nil
					a.routeChanged()
				})
				ui.Text("启动诊断").Style(style.FontSize(24), style.FontWeight(style.Bold))
				ui.Spacer()
				ui.Button("刷新").Disabled(v.busySignal.Get).OnClick(func() {
					a.refreshDiagnostic()
				})
			})
			ui.Text("只读检查本地会话 · 不会重跑脚本或启动游戏").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			ui.Show(func() bool { _ = v.revision.Get(); return v.err != "" }, func() { ui.Text(func() string { _ = v.revision.Get(); return v.err }) })
			ui.Show(func() bool { _ = v.revision.Get(); return v.message != "" }, func() { ui.Text(func() string { _ = v.revision.Get(); return v.message }) })
			ui.Dynamic(func() {
				_ = v.sessionRevision.Get()
				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true)).Children(func() {
					ui.Button("最近一次").OnClick(func() {
						v.id = ""
						v.report = nil
						v.log = ""
						v.reportRevision.Set(v.reportRevision.Peek() + 1)
						v.logRevision.Set(v.logRevision.Peek() + 1)
						a.refreshDiagnostic()
					})
					for i := len(v.sessions) - 1; i >= 0; i-- {
						row := v.sessions[i]
						label := time.UnixMilli(row.Created).Format("01-02 15:04") + " · " + row.State.Label()
						ui.Button(label).OnClick(func() {
							v.id = row.ID
							v.report = nil
							v.log = ""
							v.reportRevision.Set(v.reportRevision.Peek() + 1)
							v.logRevision.Set(v.logRevision.Peek() + 1)
							a.refreshDiagnostic()
						})
					}
				})
			})
			ui.Dynamic(func() {
				_ = v.reportRevision.Get()
				d := v.report
				if d == nil {
					ui.Text("暂无可读取的启动会话").Style(style.Padding(20))
					return
				}
				gachaPanel(func() {
					ui.Text(d.Session.State.Label()).Style(style.FontSize(20), style.FontWeight(style.Bold))
					ui.Text("方案：" + d.Session.ProfileName)
					for _, line := range []string{"运行器：" + d.Runner, "工具：" + d.Tool, "Wine：" + d.Wine, "Prefix：" + d.Prefix, "游戏入口：" + d.Executable, "图形 API：" + d.RequestedAPI, "着色器库：" + d.LibraryStatus} {
						ui.Text(line).Style(style.FontSize(13))
					}
					ui.Text("参数和环境值默认隐藏；此页不推断实际图形 API 或缓存命中").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
				gachaPanel(func() {
					ui.Text("阶段时间线").Style(style.FontSize(18), style.FontWeight(style.Bold))
					for _, stage := range d.Stages {
						ui.Row().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
							ui.Text(stage.Name).Style(style.FontWeight(style.Bold))
							ui.Text(stage.Status)
							if stage.Code != nil {
								ui.Textf("退出码 %d", *stage.Code)
							}
							if stage.Started > 0 && stage.Ended >= stage.Started {
								ui.Textf("%.2f 秒", float64(stage.Ended-stage.Started)/1000)
							}
							ui.Spacer()
							if stage.Key != "prepare" {
								ui.Button("查看日志").OnClick(func() {
									v.stage = stage.Key
									v.log = ""
									v.logRevision.Set(v.logRevision.Peek() + 1)
									a.refreshDiagnostic()
								})
							}
						})
						if stage.Advice != "" {
							ui.Text(stage.Advice).Style(style.FontSize(12))
						}
					}
				})
			})
			gachaPanel(func() {
				ctx := ui.Current()
				ui.Text("启动日志 · 实时").Style(style.FontWeight(style.Bold))
				ui.Text("仅在诊断页显示最近一次启动的本地日志，不会写入脱敏导出。").Style(style.FontSize(12))
				ui.Button("复制原始日志（可能包含敏感信息）").OnClick(func() { ctx.WriteClipboard(v.launchLogSignal.Peek()) })
				ui.Checkbox(v.launchLogFollow, "实时更新 · 跟随最新输出").OnChange(func() {
					if v.launchLogFollow.Peek() {
						v.launchLogScroll.ScrollTo(0, math.MaxFloat32)
					}
				})
				ui.ScrollView().TrackScroll(v.launchLogScroll).Style(style.Width(style.Fill), style.Height(260), style.MinHeight(0)).Children(func() {
					ui.Text(v.launchLogSignal.Get).Selectable().Style(style.FontSize(12))
				})
			})
			ui.Dynamic(func() {
				_ = v.logRevision.Get()
				gachaPanel(func() {
					ui.Text("阶段日志 · " + v.stage).Style(style.FontWeight(style.Bold))
					ui.Text("仅本机查看，每份日志最多读取末尾 64 KiB；可能包含个人信息，不随诊断包导出。").Style(style.FontSize(12))
					body := v.log
					if body == "" {
						body = "暂无本阶段日志"
					}
					ui.Text(body).Style(style.FontSize(12))
				})
			})
			gachaPanel(func() {
				ui.Button("预览脱敏导出内容").OnClick(func() {
					v.exportPreview = !v.exportPreview
					v.changed()
				})
				ui.Show(func() bool { _ = v.revision.Get(); return v.exportPreview && v.report != nil }, func() {
					summary := v.report.ExportSummary()
					ui.Textf("游戏：%s · 状态：%s · 运行器：%s", summary.Game, summary.State, summary.Runner)
					ui.Text("包含阶段状态/时间/退出码、图形 API 请求类型、只读库配置与否；不含原始日志、账号、环境、路径或脚本。").Style(style.FontSize(12))
					ui.PrimaryButton("选择位置并导出 ZIP…").OnClick(func() {
						a.exportDiagnostic()
					})
				})
			})
		})
	})
	return true
}

func (v *diagnosticUI) changed() {
	v.revision.Set(v.revision.Peek() + 1)
}
