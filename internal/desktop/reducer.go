package desktop

import "github.com/busyoGG/hoyo-center/internal/updater"

func (a *App) acceptAvailability(p *page, e event) {
	p.Release = e.Release
	p.Predownload = e.Predownload
	if !p.Busy && p.Completion == "" && p.RepairSummary == "" {
		p.Status = "版本信息已更新，请选择需要的操作。"
		if e.CachePending {
			p.Status = "版本已查到，正在后台核对缓存；可切换游戏。"
		}
	}
}
func (a *App) completed(p *page, text string) { p.Completion = text; p.Status = text }
func (a *App) finish(code, op string, plan *installPlan, epoch uint64, targetVersion string, events []event, err error) {
	p := a.page(code)
	switch op {
	case "availability":
		p.Querying = false
	case "install-preview", "install-status":
		p.Reading = false
	default:
		p.Busy = false
		p.Active = ""
		if p.Progress != nil {
			p.Progress.Speed = 0
		}
	}
	if op == "availability" && p.Epoch != epoch {
		p.Refresh = false
		a.start(code, op, "")
		return
	}
	follow := ""
	failed := err != nil
	if err != nil {
		// Engine errors are diagnostic, never UI strings. Cache/recovery remains intact.
		if op != "availability" || (!p.Busy && p.Completion == "" && p.RepairSummary == "") {
			p.Status = "暂时无法完成操作，请检查安装位置和网络后重试；已下载资源和恢复记录已保留。"
		}
	} else if op == "install-preview" || op == "install-status" || op == "install-apply" || op == "install-retry" {
		e, valid := installTerminal(op, code, plan, events)
		if !valid {
			failed = true
			p.Status = "安装结果不完整，尚未确认成功。请检查安装恢复状态后重试。"
		} else {
			p.Status = e.UserMessage
			if p.Status == "" {
				p.Status = "安装状态已读取。"
			}
			if e.Kind == "install_unavailable" {
				p.Plan = nil
				p.Retry = ""
			} else {
				p.InstallState = e.State
				p.Retry = e.RetryAction
				if op == "install-preview" || op == "install-status" {
					p.Plan = planFrom(e)
				}
				if e.State == "published_unregistered" {
					p.Status = "已发布，尚未登记（不是安装成功）。" + p.Status
				}
				writing := op == "install-apply" || op == "install-retry"
				if writing && yes(e.OK) && e.State == "registered" && plan.matches(e) {
					if g := a.game(code); g != nil {
						g.Version = plan.Version
						g.Dir = plan.Target
						g.Error = ""
					}
					p.Plan = nil
					p.Retry = ""
					p.RepairReady = false
					p.RepairSummary = ""
					p.Epoch++
					p.Release = nil
					p.Predownload = nil
					a.completed(p, "安装完成 · 可以启动游戏（首次启动可能需要游戏内更新）")
					follow = "availability"
				} else if writing {
					failed = true
				}
			}
		}
	} else {
		complete := op == "availability" && p.Release != nil
		for _, e := range events {
			switch e.Kind {
			case "completion":
				owner := e.Code
				if owner == "" {
					owner = code
				}
				if e.UserMessage != "" {
					a.completed(a.page(owner), e.UserMessage)
				}
			case "configured":
				complete = true
				found := false
				for _, g := range e.Games {
					if g.Code == code {
						if existing := a.game(code); existing != nil {
							*existing = g
							found = true
						}
					}
				}
				if found {
					p.Epoch++
					p.Release = nil
					p.Predownload = nil
					p.RepairReady = false
					p.RepairSummary = ""
					p.Plan = nil
					p.Retry = ""
					p.InstallState = ""
					p.Confirm = ""
					p.Progress = nil
					p.Completion = ""
					p.Status = "安装路径已保存。"
					follow = "availability"
				} else {
					failed = true
					p.Status = "未能确认安装路径，请重新选择。"
				}
			case "install_target":
				complete = true
				p.Epoch++
				p.Plan = nil
				p.Retry = ""
				p.InstallState = ""
				p.Completion = ""
				if e.Target != "" {
					a.start(code, "install-preview", e.Target)
				} else {
					failed = true
					p.Status = "无法识别安装位置，请重新选择。"
				}
			case "result":
				complete = true
				p.Status = e.UserMessage
				if p.Status == "" {
					p.Status = "操作未完成，请稍后重试。"
				}
				if !yes(e.OK) {
					failed = true
					continue
				}
				switch op {
				case "check":
					p.Confirm = "apply"
				case "precheck":
					p.Confirm = "predownload"
				case "repair-check":
					p.RepairReady = e.RepairNeeded
					p.RepairSummary = p.Status
					if !p.RepairReady {
						a.completed(p, p.Status)
					}
				case "repair-apply":
					p.RepairReady = false
					p.RepairSummary = ""
					a.completed(p, "游戏修复完成 · 文件校验通过，可以启动游戏")
				case "apply":
					if g := a.game(code); g != nil && targetVersion != "" {
						g.Version = targetVersion
					}
					p.Release = &updater.Availability{Title: "已下载 · 已是最新", Version: targetVersion, Reason: "更新已下载并安装完成，可以直接游玩。"}
					p.Epoch++
					follow = "availability"
					a.completed(p, "更新完成 · 可以启动游戏")
				case "predownload":
					if p.Predownload != nil {
						p.Predownload.Available = false
						p.Predownload.Title = "已下载"
						p.Predownload.Reason = "资源已下载并校验；仅缓存，未安装、未修改游戏版本。"
					}
					p.Epoch++
					a.completed(p, "预下载完成 · 资源已缓存，尚未安装")
				}
			}
		}
		if !complete {
			failed = true
			if op != "availability" || (!p.Busy && p.Completion == "" && p.RepairSummary == "") {
				p.Status = "未能获取完整结果，请重试。"
			}
		}
	}
	if op == "availability" {
		if p.Release == nil {
			p.Release = &updater.Availability{Title: "暂时无法检查", Reason: "未能获取版本信息，请检查网络后重新检查。"}
		}
		if p.Predownload == nil {
			p.Predownload = &updater.Availability{Title: "暂时无法检查", Reason: "未能获取预下载信息，请重新检查。"}
		}
		if p.Refresh {
			p.Refresh = false
			follow = "availability"
		}
	}
	if mutating(op) && op != "set-path" {
		message := p.Status
		if failed {
			message = "任务未完成，请打开应用查看并重试；已下载资源已保留。"
		}
		a.Notify(code, message)
	}
	if a.tray != nil {
		a.tray.SetToolTip("Hoyo Center · " + p.Status)
	}
	if follow != "" {
		a.start(code, follow, "")
	}
	if a.pageRevision != nil {
		a.pageRevision.Set(a.pageRevision.Peek() + 1)
	}
}
