package launch

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Control coordinates the frozen session. It must run in its own user service,
// not in a GUI goroutine: its lifetime is independent of the main window.
func Control(dir string) error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	return controlWith(dir, exe, systemd{}, sleepEvents(ctx))
}
func controlWith(dir, exe string, bus serviceManager, events <-chan sleepEvent) (err error) {
	var snap Snapshot
	var s Session
	if e := readJSON(filepath.Join(dir, "snapshot.json"), &snap); e != nil {
		return e
	}
	if e := readJSON(filepath.Join(dir, "session.json"), &s); e != nil {
		return e
	}
	if s.NotifyLaunch {
		Notify(s.Game, "正在启动游戏")
	}
	r := newRecording(s, snap, dir)
	defer func() {
		r.finish(dir, "incomplete", true)
		if err != nil {
			s.State = Unknown
			s.Message = "会话协调异常，请检查日志并确认游戏状态：" + err.Error()
			if e := privateJSON(filepath.Join(dir, "session.json"), s); e != nil {
				err = fmt.Errorf("%w; 保存状态：%v", err, e)
			}
		}
		if s.NotifyLaunch && !exists(filepath.Join(dir, "stop")) && (err != nil || s.State == Failed) {
			Notify(s.Game, "启动失败："+s.Message)
		}
	}()
	save := func() error { return privateJSON(filepath.Join(dir, "session.json"), s) }
	stopped := func() bool { return exists(filepath.Join(dir, "stop")) }
	cleanupStopped := func() bool { return exists(filepath.Join(dir, "cleanup-stopped")) }
	start := func(unit, part string) error { return bus.start(unit, []string{exe, "--launch-exec", dir, part}, true) }
	waitDead := func(unit string, delay time.Duration) error {
		for {
			alive, e := bus.alive(unit)
			if e != nil {
				return e
			}
			if !alive {
				return nil
			}
			time.Sleep(delay)
		}
	}
	stopPre := func() error {
		if e := bus.kill(s.PreUnit); e != nil {
			return e
		}
		if e := waitDead(s.PreUnit, 50*time.Millisecond); e != nil {
			return e
		}
		bus.release(s.PreUnit)
		return nil
	}
	drain := func(record bool) {
		for events != nil {
			select {
			case event, ok := <-events:
				if !ok {
					events = nil
					return
				}
				if record {
					r.suspend(dir, event.sleeping, event.stamp)
				}
			default:
				return
			}
		}
	}
	if snap.Pre != nil {
		s.State = Preparing
		s.Message = "正在运行启动前脚本"
		if e := save(); e != nil {
			return e
		}
		if e := start(s.PreUnit, "pre"); e != nil {
			return e
		}
		if snap.WaitForPre {
			for !exists(filepath.Join(dir, "pre-exit.json")) {
				alive, e := bus.alive(s.PreUnit)
				if e != nil {
					return e
				}
				if !alive {
					break
				}
				if stopped() {
					if e = bus.kill(s.PreUnit); e != nil {
						return e
					}
				}
				time.Sleep(100 * time.Millisecond)
			}
			var code int
			var e error
			if exists(filepath.Join(dir, "pre-exit.json")) {
				e = readJSON(filepath.Join(dir, "pre-exit.json"), &code)
			} else {
				code, e = bus.status(s.PreUnit)
			}
			if e != nil {
				return e
			}
			if code != 0 || stopped() {
				if e = stopPre(); e != nil {
					return e
				}
				s.State = Failed
				if stopped() {
					s.Message = "启动已取消"
				} else {
					s.Message = fmt.Sprintf("启动前脚本失败（%d），未启动游戏", code)
				}
				return save()
			}
		}
	}
	if stopped() {
		if e := stopPre(); e != nil {
			return e
		}
		s.State = Exited
		s.Message = "启动已取消"
		return save()
	}
	s.State = Starting
	s.Message = "正在启动游戏入口"
	if e := save(); e != nil {
		return e
	}
	drain(false)
	if e := start(s.GameUnit, "game"); e != nil {
		if e2 := stopPre(); e2 != nil {
			return e2
		}
		s.State = Failed
		s.Message = "游戏入口启动失败：" + e.Error()
		return save()
	}
	s.State = Running
	s.Message = "受管游戏进程运行中；外部委托进程不在追踪范围"
	if e := save(); e != nil {
		return e
	}
	preWarned := false
	for {
		alive, e := bus.alive(s.GameUnit)
		if e != nil {
			return e
		}
		if !alive {
			break
		}
		drain(true)
		r.tick(dir, false, clockStamp())
		if stopped() {
			s.State = Stopping
			s.Message = "正在强制停止受管进程"
			if e = save(); e != nil {
				return e
			}
			if e = bus.kill(s.GameUnit); e != nil {
				return e
			}
			if e = bus.kill(s.PreUnit); e != nil {
				return e
			}
		}
		if snap.Pre != nil && !snap.WaitForPre && !stopped() && !preWarned {
			alive, e := bus.alive(s.PreUnit)
			if e != nil {
				return e
			}
			if !alive {
				code, e := bus.status(s.PreUnit)
				if e != nil {
					return e
				}
				if code != 0 {
					preWarned = true
					if s.NotifyLaunch {
						Notify(s.Game, "启动前辅助脚本执行失败；游戏继续运行")
					}
					s.Message = "游戏运行中；启动前辅助脚本执行失败"
					if e = save(); e != nil {
						return e
					}
				}
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	drain(true)
	forced := stopped()
	code, e := bus.status(s.GameUnit)
	if e != nil {
		return e
	}
	reason := "normal"
	if forced {
		reason = "forced"
	} else if code != 0 {
		reason = "failed"
	}
	r.finish(dir, reason, false)
	if s.NotifyLaunch && code != 0 && !forced {
		Notify(s.Game, fmt.Sprintf("游戏异常退出（退出码 %d），详情见启动日志", code))
	}
	s.ExitCode = &code
	s.ExitReason = &reason
	s.State = Cleaning
	s.Message = "受管游戏进程已结束，正在清理辅助进程"
	if e = save(); e != nil {
		return e
	}
	if e = stopPre(); e != nil {
		return e
	}
	bus.release(s.GameUnit)
	cleanupFailed := false
	if snap.Post != nil && !cleanupStopped() {
		s.Message = "游戏进程已结束，正在运行结束后脚本"
		if e = save(); e != nil {
			return e
		}
		if e = start(s.PostUnit, "post"); e != nil {
			return e
		}
		for {
			alive, e := bus.alive(s.PostUnit)
			if e != nil {
				return e
			}
			if !alive {
				break
			}
			if cleanupStopped() {
				if e = bus.kill(s.PostUnit); e != nil {
					return e
				}
			}
			time.Sleep(150 * time.Millisecond)
		}
		postCode, e := bus.status(s.PostUnit)
		if e != nil {
			return e
		}
		cleanupFailed = postCode != 0 || cleanupStopped()
		bus.release(s.PostUnit)
	}
	cleanupFailed = cleanupFailed || cleanupStopped()
	if s.NotifyLaunch && cleanupFailed && !cleanupStopped() {
		Notify(s.Game, "结束清理失败，详情见启动日志")
	}
	g, known := games[s.Game]
	external := snap.Profile.Method.Kind == "script" || !known || filepath.Base(snap.Profile.Method.Executable) != g[1]
	s.State = Exited
	if external {
		s.State = Unknown
	}
	if forced {
		s.Message = "受管进程已强制停止"
	} else {
		s.Message = fmt.Sprintf("游戏已退出（退出码 %d）", code)
	}
	if cleanupFailed {
		s.Message += "；清理未完成"
	}
	if external {
		s.Message += "；外部游戏状态未知，请确认已退出"
	}
	return save()
}
