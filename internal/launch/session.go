package launch

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func (m *Manager) Sessions() ([]Session, error) {
	entries, e := os.ReadDir(m.sessionRoot())
	if os.IsNotExist(e) {
		return []Session{}, nil
	}
	if e != nil {
		return nil, e
	}
	out := []Session{}
	for _, ent := range entries {
		p := filepath.Join(m.sessionRoot(), ent.Name(), "session.json")
		if exists(p) {
			var s Session
			if e = readJSON(p, &s); e != nil {
				return nil, e
			}
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created < out[j].Created })
	return out, nil
}
func (m *Manager) latest(code string) (*Session, error) {
	all, e := m.Sessions()
	if e != nil {
		return nil, e
	}
	for i := len(all) - 1; i >= 0; i-- {
		if all[i].Game == code {
			return &all[i], nil
		}
	}
	return nil, nil
}
func (m *Manager) Status(code string) (*Session, error) {
	if e := validGame(code); e != nil {
		return nil, e
	}
	s, e := m.latest(code)
	if e != nil || s == nil {
		return s, e
	}
	if s.State.Active() && now()-s.Created > 10000 {
		alive, e := m.system.alive(s.ControlUnit)
		if e != nil {
			return nil, e
		}
		if !alive {
			p := filepath.Join(m.sessionRoot(), s.ID, "session.json")
			if e = readJSON(p, s); e != nil {
				return nil, e
			}
			if s.State.Active() {
				s.State = Unknown
				s.Message = "会话控制服务已结束；请确认游戏和清理状态"
				if e = privateJSON(p, s); e != nil {
					return nil, e
				}
			}
		}
	}
	return s, nil
}
func (m *Manager) Start(code, profileID string) (*Session, error) {
	return m.StartWithNotifications(code, profileID, false)
}
func (m *Manager) StartWithNotifications(code, profileID string, notify bool) (*Session, error) {
	unlock, e := m.reserve(code)
	if e != nil {
		return nil, e
	}
	defer unlock()
	if e = m.system.available(); e != nil {
		return nil, e
	}
	old, e := m.Status(code)
	if e != nil {
		return nil, e
	}
	if old != nil && (old.State.Active() || old.State == Unknown) {
		return nil, fmt.Errorf("该游戏仍在运行或状态未知，请先停止或确认游戏已退出")
	}
	store, e := LoadProfiles(m.paths.Profiles)
	if e != nil {
		return nil, e
	}
	p := store.DefaultFor(code)
	if profileID != "" {
		p = nil
		for _, v := range store.Profiles {
			if v.Game == code && v.ID == profileID {
				v := v
				p = &v
				break
			}
		}
	}
	if p == nil {
		return nil, fmt.Errorf("找不到启动方案，请先保存方案")
	}
	snap, e := BuildSnapshot(*p)
	if e != nil {
		return nil, e
	}
	if m.PrepareSnapshot != nil {
		snap, e = m.PrepareSnapshot(snap)
		if e != nil {
			return nil, fmt.Errorf("启动前校验失败：%w", e)
		}
	}
	id := newID()
	dir := filepath.Join(m.sessionRoot(), id)
	unit := func(part string) string { return "hoyo-center-" + id + "-" + part + ".service" }
	s := &Session{ID: id, Game: code, ProfileName: p.Name, State: Starting, Message: "正在启动后台会话", ControlUnit: unit("control"), GameUnit: unit("game"), PreUnit: unit("pre"), PostUnit: unit("post"), Created: now(), NotifyLaunch: notify, Warnings: snap.Warnings}
	if e = privateJSON(filepath.Join(dir, "snapshot.json"), snap); e != nil {
		return nil, e
	}
	if e = privateJSON(filepath.Join(dir, "session.json"), s); e != nil {
		return nil, e
	}
	stageEvent(dir, "prepare", "started", nil)
	exe, e := canonical(m.paths.Executable)
	if e == nil {
		e = m.system.start(s.ControlUnit, []string{exe, "--launch-control", dir}, false)
	}
	if e != nil {
		failure := 1
		stageEvent(dir, "prepare", "finished", &failure)
		s.State = Failed
		s.Message = "后台会话启动失败：" + e.Error()
		_ = privateJSON(filepath.Join(dir, "session.json"), s)
		return nil, e
	}
	success := 0
	stageEvent(dir, "prepare", "finished", &success)
	if e = m.prune(code); e != nil {
		return s, e
	}
	return s, nil
}
func marker(dir, name, value string) error {
	return os.WriteFile(filepath.Join(dir, name), []byte(value), 0600)
}
func (m *Manager) Stop(code string) error {
	unlock, e := m.reserve(code)
	if e != nil {
		return e
	}
	defer unlock()
	s, e := m.latest(code)
	if e != nil || s == nil {
		return e
	}
	dir := filepath.Join(m.sessionRoot(), s.ID)
	if e = marker(dir, "stop", "forced"); e != nil {
		return e
	}
	for _, u := range []string{s.GameUnit, s.PreUnit} {
		if e = m.system.kill(u); e != nil {
			return e
		}
	}
	if s.State == Unknown {
		if e = marker(dir, "cleanup-stopped", "1"); e != nil {
			return e
		}
		return m.system.kill(s.PostUnit)
	}
	return nil
}
func (m *Manager) StopCleanup(code string) error {
	unlock, e := m.reserve(code)
	if e != nil {
		return e
	}
	defer unlock()
	s, e := m.latest(code)
	if e != nil || s == nil {
		return e
	}
	if e = marker(filepath.Join(m.sessionRoot(), s.ID), "cleanup-stopped", "1"); e != nil {
		return e
	}
	return m.system.kill(s.PostUnit)
}
func (m *Manager) AcknowledgeUnknown(code string) error {
	unlock, e := m.reserve(code)
	if e != nil {
		return e
	}
	defer unlock()
	s, e := m.latest(code)
	if e != nil || s == nil {
		return e
	}
	if s.State != Unknown {
		return fmt.Errorf("该会话无需确认")
	}
	for _, u := range []string{s.GameUnit, s.PreUnit, s.PostUnit} {
		alive, e := m.system.alive(u)
		if e != nil {
			return e
		}
		if alive {
			return fmt.Errorf("仍有受管进程，请先强制停止")
		}
	}
	s.State = Exited
	s.Message = "用户已确认游戏退出"
	return privateJSON(filepath.Join(m.sessionRoot(), s.ID, "session.json"), s)
}
func (m *Manager) Logs(code string) (string, error) {
	if e := validGame(code); e != nil {
		return "", e
	}
	s, e := m.latest(code)
	if e != nil || s == nil {
		return "", e
	}
	reason := "尚未结束"
	if s.ExitReason != nil {
		reason = *s.ExitReason
	}
	exit := "无"
	if s.ExitCode != nil {
		exit = fmt.Sprint(*s.ExitCode)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "方案：%s\n状态：%s\n结果：%s\n退出原因：%s\n退出码：%s\n", s.ProfileName, s.State.Label(), s.Message, reason, exit)
	for _, part := range []string{"pre", "dpi", "game", "post"} {
		for _, suffix := range []string{".log.1", ".log"} {
			f, e := os.Open(filepath.Join(m.sessionRoot(), s.ID, part+suffix))
			if os.IsNotExist(e) {
				continue
			}
			if e != nil {
				return "", e
			}
			info, e := f.Stat()
			if e != nil {
				f.Close()
				return "", e
			}
			_, e = f.Seek(max(0, info.Size()-128*1024), io.SeekStart)
			if e != nil {
				f.Close()
				return "", e
			}
			data, e := io.ReadAll(f)
			f.Close()
			if e != nil {
				return "", e
			}
			fmt.Fprintf(&b, "\n=== %s ===\n%s", part, strings.ToValidUTF8(string(data), "�"))
		}
	}
	return b.String(), nil
}
func (m *Manager) prune(code string) error {
	all, e := m.Sessions()
	if e != nil {
		return e
	}
	done := []Session{}
	for _, s := range all {
		if s.Game == code && !s.State.Active() && s.State != Unknown {
			done = append(done, s)
		}
	}
	for _, s := range done[:max(0, len(done)-9)] {
		if e = os.RemoveAll(filepath.Join(m.sessionRoot(), s.ID)); e != nil {
			return e
		}
	}
	return nil
}
