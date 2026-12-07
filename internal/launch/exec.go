package launch

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
)

// ExecPart runs only the requested frozen snapshot stage. Main must os.Exit with
// the returned code; errors should be printed and dispatched as a nonzero exit.
func ExecPart(dir, part string) (result int, resultErr error) {
	stageEvent(dir, part, "started", nil)
	defer func() {
		code := result
		if resultErr != nil && code == 0 {
			code = 1
		}
		stageEvent(dir, part, "finished", &code)
	}()
	var snap Snapshot
	if e := readJSON(filepath.Join(dir, "snapshot.json"), &snap); e != nil {
		return 1, e
	}
	if part == "game" && snap.DPISetup != nil {
		code, e := ExecPart(dir, "dpi")
		if e != nil || code != 0 {
			if code == 0 {
				code = 1
			}
			_ = privateJSON(filepath.Join(dir, "game-exit.json"), code)
			return code, fmt.Errorf("DPI 设置失败（退出码 %d）：%v", code, e)
		}
	}
	var c *Command
	switch part {
	case "game":
		c = &snap.Command
	case "pre":
		c = snap.Pre
	case "post":
		c = snap.Post
	case "dpi":
		c = snap.DPISetup
	default:
		return 1, fmt.Errorf("未知会话阶段")
	}
	if c == nil || len(c.Argv) == 0 {
		return 1, fmt.Errorf("没有会话阶段：%s", part)
	}
	cmd := exec.Command(c.Argv[0], c.Argv[1:]...)
	cmd.Dir = c.Cwd
	env := map[string]string{}
	for k, v := range c.Environment {
		env[k] = v
	}
	if part == "post" {
		var s Session
		if e := readJSON(filepath.Join(dir, "session.json"), &s); e != nil {
			return 1, e
		}
		env["HOYO_CENTER_EXIT_REASON"] = ""
		env["HOYO_CENTER_EXIT_CODE"] = ""
		if s.ExitReason != nil {
			env["HOYO_CENTER_EXIT_REASON"] = *s.ExitReason
		}
		if s.ExitCode != nil {
			env["HOYO_CENTER_EXIT_CODE"] = fmt.Sprint(*s.ExitCode)
		}
	}
	cmd.Env = []string{}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	// Use explicit pipes: persist the direct child's exit before draining inherited
	// descendant output, just as the original session executor does.
	log := &rotatingLog{path: filepath.Join(dir, part+".log"), limit: 5 * 1024 * 1024}
	stdout, outWrite, e := os.Pipe()
	if e != nil {
		return 1, e
	}
	defer stdout.Close()
	defer outWrite.Close()
	stderr, errWrite, e := os.Pipe()
	if e != nil {
		return 1, e
	}
	defer stderr.Close()
	defer errWrite.Close()
	cmd.Stdout = outWrite
	cmd.Stderr = errWrite
	if e := cmd.Start(); e != nil {
		return 1, fmt.Errorf("无法启动入口程序：%w", e)
	}
	outWrite.Close()
	errWrite.Close()
	var drains sync.WaitGroup
	for _, reader := range []*os.File{stdout, stderr} {
		drains.Go(func() {
			buffer := make([]byte, 8192)
			for {
				n, readErr := reader.Read(buffer)
				if n > 0 {
					_, _ = log.Write(buffer[:n])
				}
				if readErr != nil {
					return
				}
			}
		})
	}
	if part == "game" {
		if e := privateJSON(filepath.Join(dir, "game-started.json"), clockStamp()); e != nil {
			fmt.Fprintln(os.Stderr, "无法记录游玩开始时间：", e)
		}
	}
	e = cmd.Wait()
	code := 0
	if e != nil {
		if x, ok := e.(*exec.ExitError); ok {
			code = x.ExitCode()
			if code < 0 {
				code = 128
			}
		} else {
			return 1, e
		}
	}
	if e = privateJSON(filepath.Join(dir, part+"-exit.json"), code); e != nil {
		return code, e
	}
	drains.Wait()
	return code, nil
}

type rotatingLog struct {
	mu    sync.Mutex
	path  string
	limit int64
}

func (l *rotatingLog) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if s, e := os.Stat(l.path); e == nil && s.Size()+int64(len(b)) > l.limit {
		if e = os.Rename(l.path, l.path+".1"); e != nil {
			return 0, e
		}
	}
	f, e := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		return 0, e
	}
	defer f.Close()
	return f.Write(b)
}

var _ io.Writer = (*rotatingLog)(nil)
