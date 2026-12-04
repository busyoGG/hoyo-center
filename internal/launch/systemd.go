package launch

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type serviceManager interface {
	available() error
	start(string, []string, bool) error
	alive(string) (bool, error)
	status(string) (int, error)
	kill(string) error
	release(string)
}
type systemd struct{}

func commandOutput(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	b, e := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if e != nil {
		return string(b), fmt.Errorf("%s: %w: %s", name, e, strings.TrimSpace(string(b)))
	}
	return string(b), nil
}
func (systemd) show(unit string) (map[string]string, error) {
	out, e := commandOutput("systemctl", "--user", "show", unit, "--no-pager", "--property=LoadState,ActiveState,SubState,ExecMainStatus,Result,ExecMainStartTimestampMonotonic")
	p := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(l, "=")
		if ok {
			p[k] = v
		}
	}
	// show may fail for a missing unit; distinguish it from a lost user bus.
	if p["LoadState"] == "not-found" {
		return p, nil
	}
	if e != nil {
		return nil, e
	}
	return p, nil
}
func (systemd) available() error {
	out, e := commandOutput("systemctl", "--user", "show", "--property=Version", "--value")
	if e != nil {
		return fmt.Errorf("无法连接用户 systemd：%w", e)
	}
	fields := strings.FieldsFunc(out, func(r rune) bool { return r < '0' || r > '9' })
	version := 0
	if len(fields) > 0 {
		version, _ = strconv.Atoi(fields[0])
	}
	if version < 250 {
		return fmt.Errorf("启动功能需要 systemd 250 或更新版本")
	}
	if !exists("/sys/fs/cgroup/cgroup.controllers") {
		return fmt.Errorf("启动功能需要 cgroup v2")
	}
	return nil
}
func (s systemd) start(name string, argv []string, group bool) error {
	if len(argv) == 0 {
		return fmt.Errorf("空服务命令")
	}
	args := []string{"--user", "--unit=" + name, "--service-type=exec", "--property=Description=Hoyo Center game session", "--property=KillMode=control-group", "--property=StandardOutput=journal", "--property=StandardError=journal", "--property=TimeoutStopSec=5s", "--quiet"}
	if group {
		args = append(args, "--property=ExitType=cgroup", "--property=RemainAfterExit=yes")
	}
	args = append(args, "--")
	// systemd's ExecStart expands $VAR/${VAR} even without a shell. Double
	// dollars are the literal-dollar escape on all supported systemd versions
	// (the --expand-environment=no CLI flag is newer than our v250 floor).
	for _, arg := range argv {
		args = append(args, strings.ReplaceAll(arg, "$", "$$"))
	}
	if _, e := commandOutput("systemd-run", args...); e != nil {
		return e
	}
	for i := 0; i < 200; i++ {
		p, e := s.show(name)
		if e != nil {
			return e
		}
		if p["ActiveState"] == "active" {
			return nil
		}
		if p["ActiveState"] == "failed" {
			if n, _ := strconv.ParseInt(p["ExecMainStartTimestampMonotonic"], 10, 64); n > 0 {
				return nil
			}
			return fmt.Errorf("后台运行单元启动失败：%s", name)
		}
		time.Sleep(25 * time.Millisecond)
	}
	return fmt.Errorf("后台运行单元未能启动：%s", name)
}
func (s systemd) alive(name string) (bool, error) {
	p, e := s.show(name)
	if e != nil {
		return false, e
	}
	a := p["ActiveState"]
	return (a == "active" || a == "activating" || a == "deactivating") && p["SubState"] != "exited", nil
}
func (s systemd) status(name string) (int, error) {
	p, e := s.show(name)
	if e != nil {
		return 0, e
	}
	if p["LoadState"] == "not-found" || p["ExecMainStatus"] == "" {
		return 0, fmt.Errorf("运行单元丢失，退出状态未知")
	}
	n, e := strconv.Atoi(p["ExecMainStatus"])
	if e != nil {
		return 0, e
	}
	if p["Result"] != "success" && n < 1 {
		n = 1
	}
	return n, nil
}
func (s systemd) kill(name string) error {
	alive, e := s.alive(name)
	if e != nil {
		return e
	}
	if !alive {
		return nil
	}
	_, e = commandOutput("systemctl", "--user", "kill", "--kill-who=all", "--signal=KILL", name)
	return e
}
func (systemd) release(name string) {
	commandOutput("systemctl", "--user", "stop", name)
	commandOutput("systemctl", "--user", "reset-failed", name)
}
func Available() error { return (systemd{}).available() }

// Notify is bounded and best effort; unlike GUI notifications it has no action listener.
func Notify(game, message string) {
	name := "Hoyo Center"
	if g, ok := games[game]; ok {
		name = g[0]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, "notify-send", "--app-name=Hoyo Center", "--icon=hoyo-center", "--", name, message).Run()
}

// SleepEvents uses the system logind bus. A missing monitor never prevents launching.
// CLOCK_MONOTONIC still excludes suspend if logind or this optional tool is unavailable.
func sleepEvents(ctx context.Context) <-chan sleepEvent {
	ch := make(chan sleepEvent, 32)
	go func() {
		defer close(ch)
		cmd := exec.CommandContext(ctx, "dbus-monitor", "--system", "type='signal',interface='org.freedesktop.login1.Manager',member='PrepareForSleep',path='/org/freedesktop/login1'")
		out, e := cmd.StdoutPipe()
		if e != nil {
			return
		}
		cmd.Stderr = os.Stderr
		if cmd.Start() != nil {
			return
		}
		defer cmd.Wait()
		scanSleep(ctx, out, ch)
	}()
	return ch
}
